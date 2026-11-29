package journal

import (
	"testing"
	"time"
)

func TestQuery(t *testing.T) {
	now := time.Date(2026, 11, 28, 22, 0, 0, 0, time.Local)
	day := func(d int) time.Time { return time.Date(2026, 11, d, 20, 0, 0, 0, time.Local) }
	entries := []*Entry{
		{Date: day(28), Happiness: 4, Energy: 2, Mood: "Calm", Happened: "Fixed the heater", OnMind: "The weekend", Tags: []string{"home", "Big Project"}},
		{Date: day(20), Happiness: 2, Energy: 4, Mood: "Tired but restless", Happened: "Long shift"},
		{Date: day(1), Mood: "Fine", Happened: "Heater broke, called the landlord"},
	}
	cases := []struct {
		q    string
		want []int
	}{
		{"", []int{0, 1, 2}},
		{"heater", []int{0, 2}},
		{"HEATER landlord", []int{2}},
		{`"long shift"`, []int{1}},
		{"mood:tired", []int{1}},
		{"h:>=3", []int{0}},
		{"happiness:2", []int{1}},
		{"energy:<4", []int{0}},
		{"since:2026-11-15", []int{0, 1}},
		{"until:2026-11-20", []int{1, 2}},
		{"on:2026-11-28", []int{0}},
		{"since:1w", []int{0}},
		{"since:yesterday heater", []int{0}},
		{"tag:home", []int{0}},
		{"#HOME", []int{0}},
		{`tag:"big project"`, []int{0}},
		{"tag:work", []int{}},
	}
	for _, c := range cases {
		q, err := ParseQuery(c.q, now)
		if err != nil {
			t.Fatalf("%q: %v", c.q, err)
		}
		got := q.Filter(entries)
		if len(got) != len(c.want) {
			t.Errorf("%q: got %d entries, want %d", c.q, len(got), len(c.want))
			continue
		}
		for i, idx := range c.want {
			if got[i] != entries[idx] {
				t.Errorf("%q: result %d is %q, want %q", c.q, i, got[i].Mood, entries[idx].Mood)
			}
		}
	}
	for _, bad := range []string{"h:9", "energy:x", "since:someday"} {
		if _, err := ParseQuery(bad, now); err == nil {
			t.Errorf("%q: expected an error", bad)
		}
	}
}
