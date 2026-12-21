package store

import (
	"testing"

	"inkwell/internal/roster"
)

func TestNextSlot(t *testing.T) {
	windows := []roster.Window{{No: 1, From: "2027-02-15", To: "2027-02-21"}, {No: 2, From: "2027-03-01", To: "2027-03-07"}, {No: 3}}
	for day, want := range map[string]int{
		"2027-01-10": 1,
		"2027-02-21": 1,
		"2027-02-25": 2,
		"2027-03-08": 3,
	} {
		if got := nextSlot(windows, day); got != want {
			t.Errorf("nextSlot(%s) = %d, want %d", day, got, want)
		}
	}
	if got := nextSlot(windows[:2], "2027-03-08"); got != 3 {
		t.Errorf("after the last matchday = %d, want the finals (3)", got)
	}
	if got := nextSlot(nil, "2027-03-08"); got != 1 {
		t.Errorf("without matchdays = %d, want 1", got)
	}
}
