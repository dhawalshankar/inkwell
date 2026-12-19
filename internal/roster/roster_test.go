package roster

import (
	"errors"
	"strconv"
	"testing"
	"time"
)

var windows = []Window{
	{2, "2027-03-08", "2027-04-04"},
	{1, "2027-02-15", "2027-03-07"},
	{3, "2027-04-05", "2027-04-25"},
	{4, "2027-05-03", "2027-05-23"},
}

func eff(t Timing) string {
	if t.Effective == nil {
		return "pending"
	}
	return strconv.Itoa(*t.Effective)
}

func TestTimingOn(t *testing.T) {
	for _, tc := range []struct {
		day      string
		inSeason bool
		want     string
	}{
		{"2027-02-07", false, "0"},
		{"2027-02-14", false, "0"},
		{"2027-02-15", true, "2"},
		{"2027-03-07", true, "2"},
		{"2027-03-08", true, "3"},
		{"2027-04-25", true, "4"},
		{"2027-04-26", true, "4"},
		{"2027-04-28", true, "4"},
		{"2027-05-02", true, "4"},
		{"2027-05-03", true, "pending"},
		{"2027-05-10", true, "pending"},
		{"2027-05-23", true, "pending"},
		{"2027-05-24", true, "pending"},
		{"2027-06-01", true, "pending"},
	} {
		got := TimingOn(windows, tc.day)
		if got.InSeason != tc.inSeason || eff(got) != tc.want {
			t.Errorf("%s: %+v (%s); want in season %v, %s", tc.day, got, eff(got), tc.inSeason, tc.want)
		}
	}
	if got := TimingOn(nil, "2027-06-01"); got.InSeason || eff(got) != "0" {
		t.Errorf("no calendar yet: %+v", got)
	}
	partial := []Window{{1, "2027-02-15", "2027-03-07"}, {2, "", ""}, {3, "", ""}}
	if got := TimingOn(partial, "2027-02-01"); eff(got) != "0" {
		t.Errorf("preseason, later windows undated: %+v", got)
	}
	if got := TimingOn(partial, "2027-02-20"); eff(got) != "2" {
		t.Errorf("in window 1, window 2 undated: %+v", got)
	}
	if got := TimingOn(partial, "2027-03-20"); !got.InSeason || eff(got) != "pending" {
		t.Errorf("undated stretch: %+v", got)
	}
}

func TestCheck(t *testing.T) {
	two := 2
	pre := Timing{Effective: new(int)}
	in := Timing{InSeason: true, Effective: &two}
	base := Join{TeamID: 1, Division: 1, Timing: in, Attested: true, Size: 8}
	for _, tc := range []struct {
		name string
		edit func(*Join)
		kind Kind
		err  error
	}{
		{"addition", func(j *Join) {}, KindAddition, nil},
		{"pending effective is still an addition", func(j *Join) { j.Timing.Effective = nil }, KindAddition, nil},
		{"not attested", func(j *Join) { j.Attested = false }, "", ErrNotAttested},
		{"full", func(j *Join) { j.Size = 12 }, "", ErrRosterFull},
		{"full with departure", func(j *Join) { j.Size, j.WithDeparture = 12, true }, KindAddition, nil},
		{"additions used", func(j *Join) { j.AdditionsUsed = 2 }, "", ErrAdditionsExhausted},
		{"additions used before the season", func(j *Join) { j.Timing, j.AdditionsUsed = pre, 5 }, KindInitial, nil},
		{"full before the season", func(j *Join) { j.Timing, j.Size = pre, 12 }, "", ErrRosterFull},
		{"already here", func(j *Join) { j.From = &Origin{1, 1, true} }, "", ErrAlreadyOnTeam},
		{"rejoins after leaving", func(j *Join) { j.From = &Origin{1, 1, false} }, KindAddition, nil},
		{"team takes a player another team still lists", func(j *Join) { j.From = &Origin{2, 2, true} }, "", ErrTransferNeedsOfficial},
		{"official moves a listed player", func(j *Join) { j.From, j.Official = &Origin{2, 2, true}, true }, KindTransfer, nil},
		{"team re-registers a released player", func(j *Join) { j.From = &Origin{2, 2, false} }, "", ErrTransferNeedsOfficial},
		{"official transfers a released player", func(j *Join) { j.From, j.Official = &Origin{2, 2, false}, true }, KindTransfer, nil},
		{"official transfer into a full roster", func(j *Join) { j.From, j.Official, j.Size = &Origin{2, 2, false}, true, 12 }, "", ErrRosterFull},
		{"official adds within the team's own stint", func(j *Join) { j.From, j.Official = &Origin{1, 1, false}, true }, KindAddition, nil},
		{"transfer within the division", func(j *Join) { j.From = &Origin{2, 1, true} }, "", ErrSameDivision},
		{"left and rejoins the same division", func(j *Join) { j.From = &Origin{2, 1, false} }, "", ErrSameDivision},
		{"transfer counts as addition", func(j *Join) { j.From, j.Official, j.AdditionsUsed = &Origin{2, 2, false}, true, 2 }, "", ErrAdditionsExhausted},
		{"official transfer within the division", func(j *Join) { j.From, j.Official = &Origin{2, 1, false}, true }, "", ErrSameDivision},
		{"transfer from a qualifier entry", func(j *Join) { j.From = &Origin{2, 0, true} }, "", ErrPolicyUndefined},
		{"preseason, on another roster", func(j *Join) { j.Timing, j.From = pre, &Origin{2, 1, true} }, "", ErrOnOtherRoster},
		{"preseason, left another roster", func(j *Join) { j.Timing, j.From = pre, &Origin{2, 1, false} }, KindInitial, nil},
	} {
		j := base
		tc.edit(&j)
		kind, err := DACH2027.Check(j)
		if kind != tc.kind || !errors.Is(err, tc.err) || (tc.err == nil) != (err == nil) {
			t.Errorf("%s: %q, %v; want %q, %v", tc.name, kind, err, tc.kind, tc.err)
		}
	}
}

func TestEligible(t *testing.T) {
	joined := time.Date(2027, 3, 10, 18, 0, 0, 0, time.UTC)
	left := joined.Add(30 * 24 * time.Hour)
	three := 3
	s := Stint{TeamID: 1, JoinedAt: joined, Effective: &three}
	during := joined.Add(time.Hour)
	for _, tc := range []struct {
		name string
		s    Stint
		team int64
		slot int
		at   time.Time
		err  error
	}{
		{"next matchday", s, 1, 3, during, nil},
		{"finals", s, 1, AfterRegular(11), during, nil},
		{"running matchday", s, 1, 2, during, ErrNotYetEligible},
		{"postponed fixture of the running matchday, played later", s, 1, 2, joined.Add(25 * 24 * time.Hour), ErrNotYetEligible},
		{"other team", s, 2, 3, during, ErrNotMember},
		{"before joining", s, 1, 3, joined.Add(-time.Hour), ErrNotMember},
		{"after leaving", Stint{1, joined, &left, &three}, 1, 3, left, ErrNotMember},
		{"before leaving", Stint{1, joined, &left, &three}, 1, 3, left.Add(-time.Second), nil},
		{"pending ruling", Stint{1, joined, nil, nil}, 1, 9, during, ErrPolicyUndefined},
	} {
		if err := tc.s.Eligible(tc.team, tc.slot, tc.at); !errors.Is(err, tc.err) || (tc.err == nil) != (err == nil) {
			t.Errorf("%s: %v; want %v", tc.name, err, tc.err)
		}
	}
}

func TestReadiness(t *testing.T) {
	n := func(i int) *int { return &i }
	if got := DACH2027.Readiness(6, nil, 1, Austria); len(got) != 0 {
		t.Errorf("ready team: %v", got)
	}
	got := DACH2027.Readiness(5, nil, 2, "")
	if len(got) != 3 || got[0] != IssueBelowMinimum || got[1] != IssueSeveralManagers || got[2] != IssueNoCountry {
		t.Errorf("issues: %v", got)
	}
	if got := DACH2027.Readiness(13, n(13), 0, Switzerland); len(got) != 2 || got[0] != IssueAboveMaximum || got[1] != IssueNoManager {
		t.Errorf("issues: %v", got)
	}
	for _, tc := range []struct {
		size       int
		registered *int
		want       Issue
	}{
		{4, n(6), IssueBelowMinimumReview},
		{5, n(12), IssueBelowMinimumReview},
		{5, n(5), IssueBelowMinimum},
		{4, nil, IssueBelowMinimum},
		{6, n(8), ""},
	} {
		got := DACH2027.Readiness(tc.size, tc.registered, 1, Germany)
		if (tc.want == "" && len(got) != 0) || (tc.want != "" && (len(got) != 1 || got[0] != tc.want)) {
			t.Errorf("%d of %v registered: %v, want %q", tc.size, tc.registered, got, tc.want)
		}
	}
	for _, c := range []string{"DE", "AT", "CH"} {
		if _, err := ParseCountry(c); err != nil {
			t.Errorf("%s: %v", c, err)
		}
	}
	if _, err := ParseCountry("LI"); !errors.Is(err, ErrUnknownCountry) {
		t.Errorf("LI: %v", err)
	}
}

func TestAccess(t *testing.T) {
	perms, err := ParsePermissions([]string{"result", "lineup", "result"})
	if err != nil || len(perms) != 2 || perms[0] != PermLineup || perms[1] != PermResult {
		t.Fatalf("ParsePermissions = %v, %v", perms, err)
	}
	if _, err := ParsePermissions([]string{"captain"}); !errors.Is(err, ErrUnknownPermission) {
		t.Fatalf("unknown: %v", err)
	}
	deputy := Actor{Deputy: perms, DeputyActive: true}
	if !deputy.Can(PermResult) || deputy.Can(PermRoster) || deputy.CanAppointDeputies() {
		t.Errorf("deputy: %+v", deputy)
	}
	deputy.DeputyActive = false
	if deputy.Can(PermResult) {
		t.Error("a deputy off the roster keeps a permission")
	}
	if m := (Actor{Manager: true}); !m.Can(PermRoster) || !m.CanAppointDeputies() {
		t.Error("manager")
	}
	if (Actor{}).Can(PermSchedule) {
		t.Error("stranger")
	}
}
