package service

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func TestProjectCost(t *testing.T) {
	d := func(s string) time.Time {
		v, err := time.Parse(time.DateOnly, s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	spent := decimal.RequireFromString("10")
	tests := []struct {
		name, today, want string
	}{
		{"range not started", "2026-09-30", "0"},
		{"first day of thirty", "2026-10-01", "310"},
		{"day ten of thirty-one", "2026-10-10", "31"},
		{"last day", "2026-10-31", "10"},
		{"range over", "2026-11-05", "10"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := projectCost(spent, d("2026-10-01"), d("2026-10-31"), d(tt.today))
			if !got.Equal(decimal.RequireFromString(tt.want)) {
				t.Errorf("projected = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestActivityThrottle(t *testing.T) {
	var a activityThrottle
	zone := time.FixedZone("test", 3*60*60)
	id := uuid.New()
	start := time.Date(2026, 10, 2, 20, 50, 0, 0, zone)
	steps := []struct {
		at   time.Time
		want bool
	}{
		{start, true},
		{start.Add(time.Minute), false},
		{start.Add(activityInterval), true},
		{time.Date(2026, 10, 2, 23, 58, 0, 0, zone), true},
		{time.Date(2026, 10, 3, 0, 1, 0, 0, zone), true},
		{time.Date(2026, 10, 3, 0, 2, 0, 0, zone), false},
	}
	for i, s := range steps {
		if got := a.due(id, s.at, zone); got != s.want {
			t.Errorf("step %d at %s: due = %v, want %v", i, s.at.Format(time.Kitchen), got, s.want)
		}
	}
	a.forget(id)
	if !a.due(id, steps[len(steps)-1].at, zone) {
		t.Error("after a failed write the next request must try again")
	}
}
