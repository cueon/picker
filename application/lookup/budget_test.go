package lookup

import (
	"testing"
	"time"
)

func TestBudgetAllowsLimitCallsPerDay(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, kst)
	b := NewBudget(2, func() time.Time { return now })

	if !b.Allow() || !b.Allow() {
		t.Fatal("the first two calls must be allowed")
	}
	if b.Allow() {
		t.Fatal("the third call must be refused")
	}

	now = now.Add(14*time.Hour + time.Minute) // past midnight KST
	if !b.Allow() {
		t.Fatal("a new KST day must start with a fresh budget")
	}
}

func TestBudgetBlockedAfterTheSourceQuotaIsGone(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, kst)
	b := NewBudget(100, func() time.Time { return now })
	b.BlockFor(3 * time.Hour)

	if b.Allow() {
		t.Fatal("no call while blocked")
	}
	now = now.Add(3*time.Hour + time.Second)
	if !b.Allow() {
		t.Fatal("calls resume once the block is over")
	}
}

func TestBudgetWithoutAllowanceRefusesEverything(t *testing.T) {
	if NewBudget(0, time.Now).Allow() {
		t.Fatal("a zero budget must allow nothing")
	}
}
