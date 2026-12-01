// Package scanner walks a directory tree with a pool of worker goroutines
// and computes each folder's total size (own files plus all descendants).
//
// The core invariant is a bottom-up completion chain: a folder is final
// only when its own scan is done AND its pending children counter reached
// zero, at which point its totals are propagated to the parent and the
// parent is checked in turn. A child that completes before its parent is
// scanned still aggregates correctly, because parent totals are additive.
//
// Reparse points (junctions, symlinks) are never entered — following them
// would double-count sizes and can loop forever. See package pathx.
package scanner

import (
	"context"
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
}

// Options controls a scan. Zero values select defaults.
type Options struct {
	MinSize     int64 // include folders with total size >= MinSize
	Workers     int   // >= 1; see DefaultWorkers
	IncludeRoot bool  // emit the root itself when it meets MinSize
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
	path string // name of nodes[idx]; carried so workers never touch shared state for it
}

type scan struct {
	opts Options
	mu   sync.Mutex

	nodes   []node
	index   map[string]int32
	results []Result
	access  []AccessError
	stats   Stats

	jobs        chan job
	pendingWork int64
	finished    chan struct{}
	finishOnce  sync.Once
}

// Run scans root and returns the outcome. Errors from Run itself are fatal
// (bad options, root unreadable, cancellation); per-entry access failures
// are collected in Outcome.AccessErrors instead.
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
		return nil, fmt.Errorf("scanner: root %q: %w", pathx.Display(root), err)
	}
	if !fi.IsDir() {
		return nil, fmt.Errorf("scanner: root %q is not a directory", pathx.Display(root))
	}

	s := &scan{
		opts:     opts,
		index:    map[string]int32{normalized: 0},
		nodes:    []node{{name: normalized, parent: -1}},
		jobs:     make(chan job, opts.Workers*4+8),
		finished: make(chan struct{}),
		stats:    Stats{DirsSeen: 1}, // the root itself counts as seen
	}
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

	s.pendingWork = 1
	s.jobs <- job{idx: 0, path: normalized}

	wg.Wait()
	// The reporter retires on s.finished (normal end) or ctx (cancel);
	// waiting here guarantees OnProgress never runs after Run returns.
	pwg.Wait()

	outcome := &Outcome{
		Root:         pathx.Display(normalized),
		Results:      s.results,
		AccessErrors: s.access,
		Stats:        s.stats,
		Elapsed:      time.Since(started),
	}
	sortResults(outcome.Results)

	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return outcome, nil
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
		select {
		case <-ctx.Done():
			return
		case j, ok := <-s.jobs:
			if !ok {
				return
			}
			s.process(ctx, j)
		}
	}
}

// process reads one directory (outside the lock — this is the slow I/O)
// and then merges its outcome into the shared tree (inside the lock).
func (s *scan) process(ctx context.Context, j job) {
	path := j.path

	var own, files, denied int64
	var children []string
	var errs []AccessError

	entries, readErr := readDir(path)
	for _, e := range entries {
		kind, fi, kerr := pathx.Kind(e)
		switch kind {
		case pathx.KindDir:
			children = append(children, pathx.Join(path, e.Name()))
		case pathx.KindFile:
			own += fi.Size()
			files++
		case pathx.KindSkip:
			if kerr != nil {
				denied++
				errs = append(errs, AccessError{
					Path: pathx.Display(pathx.Join(path, e.Name())),
					Err:  describeErr(kerr),
				})
			}
		}
	}
	if readErr != nil {
		// readdir failed (access denied / vanished): keep partial
		// entries, record one access error for the folder itself.
		denied++
		errs = append(errs, AccessError{Path: pathx.Display(path), Err: describeErr(readErr)})
	}

	if ctx.Err() != nil {
		children = nil // cancelled: fold in what we have, enqueue nothing
	}

	s.mu.Lock()
	// Register children FIRST: appending may reallocate s.nodes, and a
	// pointer into the old backing array would silently swallow the
	// pending/totals writes below (this exact bug is why the order is
	// pinned down here and covered by TestWorkersParity).
	var queue []job
	for _, child := range children {
		if _, seen := s.index[child]; seen {
			continue // already discovered through another spelling
		}
		id := int32(len(s.nodes))
		s.nodes = append(s.nodes, node{name: child, parent: j.idx})
		s.index[child] = id
		s.stats.DirsSeen++
		queue = append(queue, job{idx: id, path: child})
	}

	n := &s.nodes[j.idx]
	n.own = own
	n.total += own
	n.scanned = true
	n.files += files
	n.denied += denied
	n.pending += int32(len(queue))
	s.stats.DirsScanned++
	s.stats.FilesSeen += files
	s.stats.Inaccessible += denied
	s.access = append(s.access, errs...)

	// Count children before releasing the lock, then decrement self:
	// pendingWork can only hit zero when every child has also been merged,
	// so the closing worker knows the queue is genuinely drained.
	s.pendingWork += int64(len(queue))
	if n.pending == 0 {
		s.completeChain(j.idx)
	}
	s.pendingWork--
	done := s.pendingWork == 0
	s.mu.Unlock()

	// Send outside the lock: a lock-held blocking send could deadlock
	// against workers waiting for the lock. The pendingWork accounting
	// guarantees no live work is still queued to send when done==true.
	for _, q := range queue {
		select {
		case s.jobs <- q:
		case <-ctx.Done():
			return
		}
	}
	if done {
		s.finishOnce.Do(func() {
			close(s.jobs)
			close(s.finished)
		})
	}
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
		case <-s.finished:
			return
		case <-tick.C:
			s.mu.Lock()
			stats := s.stats
			s.mu.Unlock()
			s.opts.OnProgress(stats)
		}
	}
}

func readDir(path string) ([]fs.DirEntry, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return f.ReadDir(-1) // unsorted, partial results kept on error
}
