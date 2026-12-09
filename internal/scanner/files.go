package scanner

import (
	"container/heap"
	"sort"
	"strings"
)

// FileEntry is one regular file in the largest-files ledger.
type FileEntry struct {
	Path  string // display form
	Bytes int64
}

// fileHeap is a bounded min-heap: the root is the WORST kept candidate
// (smallest bytes; on ties the lexicographically largest path), so a new
// better file replaces it. Limit = Options.FilesTop.
type fileHeap []FileEntry

func (h fileHeap) Len() int { return len(h) }

func (h fileHeap) Less(i, j int) bool {
	if h[i].Bytes != h[j].Bytes {
		return h[i].Bytes < h[j].Bytes
	}
	a, b := strings.ToLower(h[i].Path), strings.ToLower(h[j].Path)
	if a != b {
		return a > b
	}
	return h[i].Path > h[j].Path
}

func (h fileHeap) Swap(i, j int) { h[i], h[j] = h[j], h[i] }

func (h *fileHeap) Push(x any) { *h = append(*h, x.(FileEntry)) }

func (h *fileHeap) Pop() any {
	old := *h
	n := len(old)
	x := old[n-1]
	*h = old[:n-1]
	return x
}

// fileBetter reports whether a ranks above b in the final output
// (bytes desc, then case-insensitive path asc, then raw path asc).
func fileBetter(a, b FileEntry) bool {
	if a.Bytes != b.Bytes {
		return a.Bytes > b.Bytes
	}
	al, bl := strings.ToLower(a.Path), strings.ToLower(b.Path)
	if al != bl {
		return al < bl
	}
	return a.Path < b.Path
}

// addFile keeps at most limit entries. Caller holds the scan mutex for the
// global heap; per-directory heaps are goroutine-local.
func addFile(h *fileHeap, limit int, f FileEntry) {
	if limit <= 0 {
		return
	}
	if len(*h) < limit {
		heap.Push(h, f)
		return
	}
	if fileBetter(f, (*h)[0]) {
		heap.Pop(h)
		heap.Push(h, f)
	}
}

// sortedFileEntries drains the heap into deterministic output order.
func sortedFileEntries(h fileHeap) []FileEntry {
	if len(h) == 0 {
		return nil
	}
	out := make([]FileEntry, len(h))
	copy(out, h)
	sort.Slice(out, func(i, j int) bool { return fileBetter(out[i], out[j]) })
	return out
}
