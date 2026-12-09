// Package scanner walks a directory tree with a pool of worker goroutines
// and computes each folder's total size (own files plus all descendants).
//
// The core invariant is a bottom-up completion chain: a folder is final
// only when its own scan is done AND its pending children counter reached
// zero, at which point its totals are propagated to the parent and the
// parent is checked in turn. A child that completes before its parent is
// scanned still aggregates correctly, because parent totals are additive.
//
// Work is distributed through an UNBOUNDED stack guarded by one mutex and
// a sync.Cond — not a bounded channel: a bounded channel deadlocks when
// every worker is simultaneously blocked sending its children while the
// only possible receivers are those same workers (found on C:\Users with
// real fan-out; the tmp-tree unit tests are too small to trigger it).
//
// Reparse points (junctions, symlinks) are never entered — following them
// would double-count sizes and can loop forever. See package pathx.
package scanner

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/a742987/disk-scanner/internal/pathx"
)

// Result is one folder whose total size met the threshold.
type Result struct {
	Path   string // display form; the extended-length prefix is stripped
	Bytes  int64
	Files  int64
	Denied int64 // inaccessible entries inside this subtree
}

// AccessError records one entry that could not be read even elevated.
type AccessError struct {
	Path string
	Err  string
}

// Stats is a snapshot of scan progress.
type Stats struct {
	DirsSeen     int64
	DirsScanned  int64
	FilesSeen    int64
	Inaccessible int64
	// CloudPlaceholders counts skipped reparse entries that turned out to
	// belong to a cloud sync provider (OneDrive et al.). They are still not
	// followed; the count only feeds the cloud_root_present agent note.
	CloudPlaceholders int64
}

// Options controls a scan. Zero values select defaults.
type Options struct {
	MinSize     int64 // include folders with total size >= MinSize
	Workers     int   // >= 1; see DefaultWorkers
	IncludeRoot bool  // emit the root itself when it meets MinSize
	// FilesTop, when > 0, additionally tracks the N largest regular files
	// in the SAME traversal (bounded heap, O(N) memory; never a second walk).
	FilesTop int
	// OnProgress, when set, is called from a background goroutine every
	// ProgressEvery (default 1s) with a stats snapshot. Callbacks are
	// serialized and stop once Run returns.
	OnProgress    func(Stats)
	ProgressEvery time.Duration
}

// Outcome is the complete result of one scan.
type Outcome struct {
	Root         string // display form of the scanned root
	Results      []Result
	AccessErrors []AccessError
	LargestFiles []FileEntry // only when Options.FilesTop > 0
	Stats        Stats
	Elapsed      time.Duration
}

// DefaultWorkers mirrors the legacy default: min(32, NumCPU*4).
func DefaultWorkers() int {
	w := runtime.NumCPU() * 4
	if w > 32 {
		w = 32
	}
	if w < 1 {
		w = 1
	}
	return w
}

type node struct {
	name      string // normalized path; unique via the index map
	parent    int32  // -1 for the root
	own       int64
	total     int64
	files     int64
	denied    int64
	pending   int32 // child dirs not yet completed
	scanned   bool
	completed bool
}

type job struct {
	idx  int32
	path string // name of nodes[idx]; carried so workers never need a second lock for it
}

type scan struct {
	opts Options
	mu   sync.Mutex
	wait *sync.Cond // signalled whenever stack gains work or scan ends

	nodes   []node
	index   map[string]int32
	stack   []job // unbounded; traversal order does not affect the completion chain
	pending int64 // queued + in-flight; reaches 0 exactly once, on completion
	done    bool

	results []Result
	access  []AccessError
	largest fileHeap // only used when opts.FilesTop > 0
	stats   Stats

	stopReport chan struct{}
}

// Run scans root and returns the outcome. Errors from Run itself are fatal
// (bad options, root unreadable); per-entry access failures are collected
// in Outcome.AccessErrors instead.
//
// On cancellation (context.Canceled / DeadlineExceeded) Run returns a
// NON-NIL, PARTIAL Outcome together with the context error: results then
// contain only the folders whose completion chain had already finalized.
// Callers that can present partial data (the v2 report envelope) must mark
// it incomplete; callers that cannot must treat it as a failed scan.
func Run(ctx context.Context, root string, opts Options) (*Outcome, error) {
	if opts.Workers < 1 {
		return nil, fmt.Errorf("scanner: Workers must be >= 1, got %d", opts.Workers)
	}
	if opts.OnProgress != nil && opts.ProgressEvery <= 0 {
		opts.ProgressEvery = time.Second
	}

	normalized := pathx.Normalize(root)
	fi, err := os.Stat(normalized)
	if err != nil {
		scrubPathError(err) // invariant #1: no "\\?\" in emitted text
		return nil, fmt.Errorf("scanner: root %q: %w", pathx.Display(root), err)
	}
	if !fi.IsDir() {
		return nil, fmt.Errorf("scanner: root %q is not a directory", pathx.Display(root))
	}

	s := &scan{
		opts:       opts,
		index:      map[string]int32{normalized: 0},
		nodes:      []node{{name: normalized, parent: -1}},
		stack:      []job{{idx: 0, path: normalized}},
		pending:    1,
		stats:      Stats{DirsSeen: 1}, // the root itself counts as seen
		stopReport: make(chan struct{}),
	}
	s.wait = sync.NewCond(&s.mu)
	started := time.Now()

	var wg sync.WaitGroup
	for i := 0; i < opts.Workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.worker(ctx)
		}()
	}
	var pwg sync.WaitGroup
	if opts.OnProgress != nil {
		pwg.Add(1)
		go func() {
			defer pwg.Done()
			s.reportProgress(ctx)
		}()
	}

	wg.Wait()
	close(s.stopReport)
	pwg.Wait()

	outcome := &Outcome{
		Root:         pathx.Display(normalized),
		Results:      s.results,
		AccessErrors: s.access,
		LargestFiles: sortedFileEntries(s.largest),
		Stats:        s.stats,
		Elapsed:      time.Since(started),
	}
	sortResults(outcome.Results)

	// Cancellation keeps the partial outcome above; see the Run contract.
	return outcome, ctx.Err()
}

func sortResults(rs []Result) {
	sort.Slice(rs, func(i, j int) bool {
		if rs[i].Bytes != rs[j].Bytes {
			return rs[i].Bytes > rs[j].Bytes
		}
		a, b := strings.ToLower(rs[i].Path), strings.ToLower(rs[j].Path)
		if a != b {
			return a < b
		}
		return rs[i].Path < rs[j].Path
	})
}

func (s *scan) worker(ctx context.Context) {
	for {
		s.mu.Lock()
		for !s.done && len(s.stack) == 0 {
			s.wait.Wait()
		}
		if s.done {
			s.mu.Unlock()
			return
		}
		j := s.stack[len(s.stack)-1]
		s.stack = s.stack[:len(s.stack)-1]
		s.mu.Unlock()

		s.process(ctx, j)
	}
}

// process reads one directory (outside the lock — this is the slow I/O)
// and then merges its outcome into the shared tree (inside the lock).
func (s *scan) process(ctx context.Context, j job) {
	var own, files, denied, cloud int64
	var children []string
	var errs []AccessError
	var local fileHeap // per-directory top-N candidates, merged under the lock

	if ctx.Err() == nil {
		entries, readErr := readDir(j.path)
		for _, e := range entries {
			kind, fi, reparse, kerr := pathx.KindEx(e)
			switch kind {
			case pathx.KindDir:
				children = append(children, pathx.Join(j.path, e.Name()))
			case pathx.KindFile:
				size := fi.Size()
				own += size
				files++
				if s.opts.FilesTop > 0 {
					addFile(&local, s.opts.FilesTop, FileEntry{
						Path:  pathx.Display(pathx.Join(j.path, e.Name())),
						Bytes: size,
					})
				}
			case pathx.KindSkip:
				if kerr != nil {
					denied++
					errs = append(errs, AccessError{
						Path: pathx.Display(pathx.Join(j.path, e.Name())),
						Err:  describeErr(kerr),
					})
				} else if reparse && pathx.CloudPlaceholder(pathx.Join(j.path, e.Name())) {
					cloud++
				}
			}
		}
		if readErr != nil {
			// readdir failed (access denied / vanished): keep partial
			// entries, record one access error for the folder itself.
			denied++
			errs = append(errs, AccessError{Path: pathx.Display(j.path), Err: describeErr(readErr)})
		}
	}

	s.mu.Lock()
	// Register children FIRST: appending may reallocate s.nodes, and a
	// pointer into the old backing array would silently swallow the
	// pending writes below (this exact bug is pinned by TestWorkersParity).
	nAdded := 0
	for _, child := range children {
		if _, seen := s.index[child]; seen {
			continue // already discovered through another spelling
		}
		id := int32(len(s.nodes))
		s.nodes = append(s.nodes, node{name: child, parent: j.idx})
		s.index[child] = id
		s.stack = append(s.stack, job{idx: id, path: child})
		s.stats.DirsSeen++
		nAdded++
	}

	n := &s.nodes[j.idx]
	n.own = own
	n.total += own
	n.scanned = true
	n.files += files
	n.denied += denied
	n.pending += int32(nAdded)
	for _, f := range local {
		addFile(&s.largest, s.opts.FilesTop, f)
	}
	s.stats.DirsScanned++
	s.stats.FilesSeen += files
	s.stats.Inaccessible += denied
	s.stats.CloudPlaceholders += cloud
	s.access = append(s.access, errs...)

	if nAdded > 0 {
		s.wait.Broadcast() // wake idle workers for the fresh stack
	}
	s.pending += int64(nAdded) - 1 // children queued, self finished
	if n.pending == 0 {
		s.completeChain(j.idx)
	}
	if s.pending == 0 {
		s.done = true
		s.wait.Broadcast()
	}
	s.mu.Unlock()
}

// completeChain walks the pending-children chain upward, finalizing folders
// whose subtree totals are settled. Called with s.mu held.
func (s *scan) completeChain(idx int32) {
	for {
		n := &s.nodes[idx]
		if n.completed || !n.scanned || n.pending != 0 {
			return
		}
		n.completed = true
		if (s.opts.IncludeRoot || idx != 0) && n.total >= s.opts.MinSize {
			s.results = append(s.results, Result{
				Path:   pathx.Display(n.name),
				Bytes:  n.total,
				Files:  n.files,
				Denied: n.denied,
			})
		}
		if n.parent < 0 {
			return
		}
		p := &s.nodes[n.parent]
		p.total += n.total
		p.files += n.files
		p.denied += n.denied
		p.pending--
		if !p.scanned || p.pending != 0 {
			return
		}
		idx = n.parent
	}
}

func (s *scan) reportProgress(ctx context.Context) {
	tick := time.NewTicker(s.opts.ProgressEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.stopReport:
			return
		case <-tick.C:
			s.mu.Lock()
			stats := s.stats
			s.mu.Unlock()
			s.opts.OnProgress(stats)
		}
	}
}

// scrubPathError strips the extended-length prefix from the path embedded
// in a filesystem error. Access-error texts are already clean because
// describeErr renders only the errno; the fatal root error keeps its
// wrapping, so the PathError itself must be rewritten.
func scrubPathError(err error) {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		pe.Path = pathx.Display(pe.Path)
	}
}

func readDir(path string) ([]fs.DirEntry, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return f.ReadDir(-1) // unsorted; partial results kept on error
}
