package importer

import (
	"context"
	"fmt"
	"testing"

	"inkwell/internal/store"
)

func TestFetchCalendar(t *testing.T) {
	src := NewDir("../../testdata/import/site")
	show := func(mds []store.MatchdaySettings) string {
		out := ""
		for _, md := range mds {
			set := "-"
			if md.SetNo != nil {
				set = fmt.Sprint(*md.SetNo)
			}
			out += fmt.Sprintf("%d %s..%s set %s; ", md.No, md.DateFrom, md.DateTo, set)
		}
		return out
	}

	// Without a season: the newest. Matchday 2 is split over two entries.
	c, err := FetchCalendar(context.Background(), src, 0)
	if err != nil {
		t.Fatal(err)
	}
	if c.Season != 2 || fmt.Sprint(c.Seasons) != "[1 2]" {
		t.Fatalf("season %d of %v", c.Season, c.Seasons)
	}
	if got, want := show(c.Matchdays), "1 2026-10-12..2026-10-25 set 6; 2 2026-10-26..2026-11-08 set 7; 3 2026-11-09..2026-11-22 set 7; "; got != want {
		t.Errorf("season 2 =\n%s\nwant\n%s", got, want)
	}

	// Season 1 lacks matchday 1 in the calendar; only league events are left out.
	c, err = FetchCalendar(context.Background(), src, 1)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := show(c.Matchdays), "2 2026-06-15..2026-06-28 set 5; 3 2026-06-29..2026-07-12 set 6; "; got != want {
		t.Errorf("season 1 =\n%s\nwant\n%s", got, want)
	}

	if c, err := FetchCalendar(context.Background(), src, 7); err != nil || c.Season != 7 || len(c.Matchdays) != 0 {
		t.Errorf("season 7: %+v, %v", c, err)
	}
}
