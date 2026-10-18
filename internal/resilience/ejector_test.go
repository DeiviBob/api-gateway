package resilience

import (
	"testing"
	"time"
)

func TestCA_03_2_FifthErrorEjectsFor30s(t *testing.T) {
	c := newClock()
	e := NewEjector(c.now)
	const inst = "http://a:1"
	for range 4 {
		e.Report(inst, false)
	}
	if e.Ejected(inst) {
		t.Fatal("ejected after 4 errors")
	}
	e.Report(inst, false)
	if !e.Ejected(inst) {
		t.Fatal("not ejected at the 5th error")
	}
	c.advance(30*time.Second - time.Millisecond)
	if !e.Ejected(inst) {
		t.Fatal("back before 30 s")
	}
	c.advance(time.Millisecond)
	if e.Ejected(inst) {
		t.Fatal("still out at exactly 30 s")
	}
}

func TestCA_03_2_SuccessResetsConsecutiveErrors(t *testing.T) {
	e := NewEjector(newClock().now)
	for range 4 {
		e.Report("i", false)
	}
	e.Report("i", true)
	for range 4 {
		e.Report("i", false)
	}
	if e.Ejected("i") || e.Ejected("never-seen") {
		t.Fatal("ejected without 5 errors in a row")
	}
}

func TestCA_13_8_RetryBudgetIs20Percent(t *testing.T) {
	c := newClock()
	bu := NewBudgets(c.now)
	for range 100 {
		bu.Request("svc")
	}
	for i := range 20 {
		if !bu.TryRetry("svc") {
			t.Fatalf("retry %d refused", i+1)
		}
	}
	if bu.TryRetry("svc") {
		t.Fatal("21st retry allowed with 100 requests")
	}
	for range 5 {
		bu.Request("other")
	}
	if !bu.TryRetry("other") {
		t.Fatal("budgets are per service")
	}
}

func TestCA_13_8_BudgetWindowIs10s(t *testing.T) {
	c := newClock()
	bu := NewBudgets(c.now)
	for range 10 {
		bu.Request("svc")
	}
	if got := []bool{bu.TryRetry("svc"), bu.TryRetry("svc"), bu.TryRetry("svc")}; !got[0] || !got[1] || got[2] {
		t.Fatalf("10 requests should allow exactly 2 retries, got %v", got)
	}
	c.advance(9 * time.Second)
	if bu.TryRetry("svc") {
		t.Fatal("window forgot requests before 10 s")
	}
	c.advance(time.Second)
	for range 5 {
		bu.Request("svc")
	}
	if !bu.TryRetry("svc") { // the old 10 requests and 2 retries left; 5 new ones allow one
		t.Fatal("old retries still counted after 10 s")
	}
}
