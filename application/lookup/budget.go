package lookup

import (
	"sync"
	"time"
)

// kst is the clock GenRank counts its daily quota in.
var kst = time.FixedZone("KST", 9*60*60)

// Budget caps how many calls a visitor's search may cause per day, so that a
// crowd cannot use up the key's quota that the weekly collection needs. It
// also stops all spending after the source says its quota is gone.
type Budget struct {
	mu      sync.Mutex
	limit   int
	now     func() time.Time
	day     string
	used    int
	blocked time.Time
}

// NewBudget allows limit calls per KST day. A limit of zero or less allows none.
func NewBudget(limit int, now func() time.Time) *Budget {
	return &Budget{limit: limit, now: now}
}

// Allow reserves one call and reports whether it may be made.
func (b *Budget) Allow() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	t := b.now()
	if t.Before(b.blocked) {
		return false
	}
	if day := t.In(kst).Format("2006-01-02"); day != b.day {
		b.day, b.used = day, 0
	}
	if b.used >= b.limit {
		return false
	}
	b.used++
	return true
}

// BlockFor refuses every call for d, for example until the source's quota resets.
func (b *Budget) BlockFor(d time.Duration) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if until := b.now().Add(d); until.After(b.blocked) {
		b.blocked = until
	}
}
