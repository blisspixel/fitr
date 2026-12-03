// Package diskspace answers one question: how many bytes are free on the
// volume holding a path.
//
// It exists because fitr could fill a disk. `fitr run <model> --pull` streams
// a multi-gigabyte download with no idea how much room is left, and a pasted
// Hugging Face reference pulls without even asking for --pull. Neither had a
// floor. A measurement tool that bricks the machine it was measuring has not
// made an honest trade.
//
// No cgo, no dependencies: syscall on unix, kernel32 on Windows.
package diskspace

// FreeBytes reports free space on the volume containing path, and whether the
// figure could be obtained at all.
//
// The second return is not decoration. fitr's rule is that it does not invent
// numbers, and a probe that failed must not be reported as "0 bytes free" --
// that would abort every download on a platform whose syscall we misread. An
// unreadable figure means the caller has no floor to enforce, and says so.
func FreeBytes(path string) (uint64, bool) { return freeBytes(path) }

// Headroom is the space a download must leave behind on the target volume.
//
// min(10% of the volume, 10 GB), which is BuildKit's reserve policy and the
// closest well-tested analogue: same problem shape, same artifact sizes.
//
// The MIN is the whole point and it is easy to get backwards. A reserve of
// 10 GB is right on a large disk and absurd on a 20 GB volume where it would
// forbid everything; the percentage relaxes it there. Taking the max instead
// reserves 200 GB on a 2 TB drive and refuses a one-byte write, which a test
// against a real volume caught immediately.
const (
	headroomFraction = 0.10
	headroomCap      = 10 << 30
)

// Headroom returns the bytes that must remain free on a volume of totalBytes.
func Headroom(totalBytes uint64) uint64 {
	if h := uint64(float64(totalBytes) * headroomFraction); h < headroomCap {
		return h
	}
	return headroomCap
}

// Budget records the free bytes and reserve used by the same admission check.
// When Known is false, both byte counts are unmeasured.
type Budget struct {
	Free, Reserve uint64
	Known         bool
}

// ReadBudget reads the target volume and calculates its required reserve.
func ReadBudget(path string) Budget {
	free, known := FreeBytes(path)
	if !known {
		return Budget{}
	}
	total, totalKnown := totalBytes(path)
	room := uint64(headroomCap)
	if totalKnown {
		room = Headroom(total)
	}
	return Budget{Free: free, Reserve: room, Known: true}
}

// Fits allows an unmeasured volume without treating it as a measured pass.
// Subtract only after checking the reserve so the arithmetic cannot wrap.
func (budget Budget) Fits(want uint64) bool {
	return !budget.Known || (budget.Free >= budget.Reserve && budget.Free-budget.Reserve >= want)
}
