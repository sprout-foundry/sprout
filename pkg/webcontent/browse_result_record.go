package webcontent

import "sync"

// The structured result of the most recent browser workflow run, kept for the
// browse_url handler that attaches the screenshots it wrote. The renderer is
// a process-wide singleton, so the slot is keyed by the caller's context: two
// concurrent browse_url calls (two agents in one process) each take their own
// record, and a run whose caller never collects it is dropped when the next
// run on the same caller records over it.
//
// The map is bounded: callers that never Take their record would otherwise
// leak an entry for the process lifetime, so a full map evicts its
// oldest entries (the least recently recorded, which is also what
// Run() writes last — ownership of the record is the caller's).
const lastBrowseResultCap = 64

var (
	lastBrowseMu    sync.Mutex
	lastBrowseMap   map[any]*BrowseResult
	lastBrowseOrder []any
)

func recordLastBrowseResult(ctx any, result *BrowseResult) {
	lastBrowseMu.Lock()
	defer lastBrowseMu.Unlock()
	if lastBrowseMap == nil {
		lastBrowseMap = make(map[any]*BrowseResult)
	}
	if ctx == nil {
		ctx = nilKey{}
	}
	if _, exists := lastBrowseMap[ctx]; !exists && len(lastBrowseMap) >= lastBrowseResultCap {
		// Evict the oldest entry. The order slice is append-only per key, so
		// keep it compact: at most cap+fresh entries, and the oldest key at
		// index 0.
		delete(lastBrowseMap, lastBrowseOrder[0])
		lastBrowseOrder = lastBrowseOrder[1:]
	}
	lastBrowseMap[ctx] = result
	isNew := true
	for _, key := range lastBrowseOrder {
		if key == ctx {
			isNew = false
			break
		}
	}
	if isNew {
		lastBrowseOrder = append(lastBrowseOrder, ctx)
	}
}

// TakeLastBrowseResult returns and forgets the recorded result for the given
// caller context, so a concurrent run cannot leave a stale screenshot list
// for a later call.
func TakeLastBrowseResult(ctx any) (*BrowseResult, bool) {
	lastBrowseMu.Lock()
	defer lastBrowseMu.Unlock()
	if ctx == nil {
		ctx = nilKey{}
	}
	result, ok := lastBrowseMap[ctx]
	if ok {
		delete(lastBrowseMap, ctx)
		lastBrowseOrder = removeKey(lastBrowseOrder, ctx)
	}
	return result, ok
}

// ClearLastBrowseResult forgets the recorded result for the given caller
// context before a new run.
func ClearLastBrowseResult(ctx any) {
	lastBrowseMu.Lock()
	defer lastBrowseMu.Unlock()
	if ctx == nil {
		ctx = nilKey{}
	}
	if _, ok := lastBrowseMap[ctx]; ok {
		delete(lastBrowseMap, ctx)
		lastBrowseOrder = removeKey(lastBrowseOrder, ctx)
	}
}

// removeKey drops key from the order slice (linear scan — the slice is
// capped at lastBrowseResultCap by the record path).
func removeKey(order []any, key any) []any {
	for i, k := range order {
		if k == key {
			return append(order[:i:i], order[i+1:]...)
		}
	}
	return order
}

// nilKey stands in for a nil caller context.
type nilKey struct{}
