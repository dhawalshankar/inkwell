package api

import (
	"net/http"
	"strings"
	"time"

	"inkwell/internal/league"
	"inkwell/internal/store"
)

type bracketMatch struct {
	ID        int64   `json:"id"`
	Stage     string  `json:"stage"`
	TeamA     string  `json:"teamA"`
	TeamB     string  `json:"teamB"`
	SlugA     string  `json:"slugA"`
	SlugB     string  `json:"slugB"`
	LogoA     *string `json:"logoA"`
	LogoB     *string `json:"logoB"`
	Winner    *string `json:"winner"`
	Published bool    `json:"published"`
	HasResult bool    `json:"hasResult"`
	MatchDate *string `json:"matchDate"`
	// RFC 3339; matchDate is the original's zoneless local time.
	ScheduledAt *string `json:"scheduledAt"`
	StreamURL   *string `json:"streamUrl"`
	IsLive      bool    `json:"isLive"`
	InReview    bool    `json:"inReview,omitempty"`
	ScoreA      *int    `json:"scoreA"`
	ScoreB      *int    `json:"scoreB"`
	Deciders    int     `json:"deciders"`
	// As in matchListItem.
	DecidedBy store.DachDecision `json:"decidedBy,omitempty"`
}

func newBracketMatch(k store.Knockout) *bracketMatch {
	m := &bracketMatch{
		ID: k.ID, Stage: k.Stage,
		TeamA: k.TeamA.Name, TeamB: k.TeamB.Name, SlugA: k.TeamA.Slug, SlugB: k.TeamB.Slug,
		LogoA: logoSlug(k.TeamA), LogoB: logoSlug(k.TeamB),
		Published: k.Published, HasResult: k.HasResult,
		MatchDate: localMatchDate(k.ScheduledAt), ScheduledAt: k.ScheduledAt, StreamURL: k.StreamURL, IsLive: k.IsLive, InReview: k.InReview,
	}
	if k.Final() {
		m.ScoreA, m.ScoreB, m.Deciders, m.DecidedBy = &k.GamesA, &k.GamesB, k.Deciders, k.DecidedBy
	}
	switch k.Winner() {
	case "a":
		m.Winner = &k.TeamA.Name
	case "b":
		m.Winner = &k.TeamB.Name
	}
	return m
}

type postseasonDivision struct {
	Division    string        `json:"division"`
	DivisionNo  int           `json:"divisionNo"`
	Top4        []teamEntry   `json:"top4"`
	Semi1       *bracketMatch `json:"semi1"`
	Semi2       *bracketMatch `json:"semi2"`
	Final       *bracketMatch `json:"final"`
	Third       *bracketMatch `json:"third"`
	HasPlayoffs bool          `json:"hasPlayoffs"`
}

type relegationMatch struct {
	ID          int64   `json:"id"`
	Type        string  `json:"type"`
	TeamA       string  `json:"teamA"`
	TeamB       string  `json:"teamB"`
	SlugA       string  `json:"slugA"`
	SlugB       string  `json:"slugB"`
	LogoA       *string `json:"logoA"`
	LogoB       *string `json:"logoB"`
	Winner      *string `json:"winner"`
	WinnerTeam  *string `json:"winnerTeam"`
	ScheduledAt *int64  `json:"scheduledAt"`
	ResolvedAt  *int64  `json:"resolvedAt"`
	Notes       *string `json:"notes"`
	ScoreA      *int    `json:"scoreA"`
	ScoreB      *int    `json:"scoreB"`
	IsLive      bool    `json:"isLive"`
	InReview    bool    `json:"inReview,omitempty"`
	// As in matchListItem.
	DecidedBy store.DachDecision `json:"decidedBy,omitempty"`
}

func newRelegationMatch(k store.Knockout) relegationMatch {
	m := relegationMatch{
		ID: k.ID, Type: k.Stage,
		TeamA: k.TeamA.Name, TeamB: k.TeamB.Name, SlugA: k.TeamA.Slug, SlugB: k.TeamB.Slug,
		LogoA: logoSlug(k.TeamA), LogoB: logoSlug(k.TeamB), IsLive: k.IsLive, InReview: k.InReview,
	}
	if k.ScheduledAt != nil {
		if t, err := time.Parse(time.RFC3339, *k.ScheduledAt); err == nil {
			ms := t.UnixMilli()
			m.ScheduledAt = &ms
		}
	}
	if k.Final() {
		m.ScoreA, m.ScoreB, m.DecidedBy = &k.GamesA, &k.GamesB, k.DecidedBy
	}
	if w := k.Winner(); w != "" {
		side := strings.ToUpper(w)
		m.Winner = &side
		if w == "a" {
			m.WinnerTeam = &k.TeamA.Name
		} else {
			m.WinnerTeam = &k.TeamB.Name
		}
	}
	return m
}

type relegationPlan struct {
	DirectMoves         int         `json:"directMoves"`
	Expansion           bool        `json:"expansion"` // nobody goes down or out directly
	Down                []teamEntry `json:"down"`
	Up                  []teamEntry `json:"up"`
	Out                 []teamEntry `json:"out"`
	RelegationUpper     *teamEntry  `json:"relegationUpper"`
	RelegationLower     *teamEntry  `json:"relegationLower"`
	QualifierRelegation *teamEntry  `json:"qualifierRelegation"`
}

// The original's keys are fixed table positions; plan is ours and follows the season's
// relegation model.
type relegationPreview struct {
	Div1Eighth *teamEntry     `json:"div1Eighth"`
	Div1Ninth  *teamEntry     `json:"div1Ninth"`
	Div1Tenth  *teamEntry     `json:"div1Tenth"`
	Div2First  *teamEntry     `json:"div2First"`
	Div2Second *teamEntry     `json:"div2Second"`
	Div2Third  *teamEntry     `json:"div2Third"`
	Div2Ninth  *teamEntry     `json:"div2Ninth"`
	Div2Tenth  *teamEntry     `json:"div2Tenth"`
	Plan       relegationPlan `json:"plan"`
}

type postseasonResponse struct {
	Season            *int64               `json:"season"`
	Divisions         []postseasonDivision `json:"divisions"`
	Relegation        []relegationMatch    `json:"relegation"`
	RelegationPreview *relegationPreview   `json:"relegationPreview"`
	GeneratedAt       int64                `json:"generatedAt"`
	Format            string               `json:"format"`
}

func (a *API) postseason(w http.ResponseWriter, r *http.Request) error {
	sc, err := a.seasons(r)
	if err != nil {
		return err
	}
	resp := postseasonResponse{
		Season:      seasonID(sc.selected),
		Divisions:   []postseasonDivision{},
		Relegation:  []relegationMatch{},
		GeneratedAt: time.Now().UnixMilli(),
		Format:      formatName(league.FormatLegacy),
	}
	if sc.selected == nil {
		writeJSON(w, resp)
		return nil
	}
	ctx := r.Context()
	format, err := a.store.SeasonCompetitionFormat(ctx, sc.selected.ID)
	if err != nil {
		return err
	}
	resp.Format = formatName(format)
	tables, err := a.store.Standings(ctx, sc.selected.ID)
	if err != nil {
		return err
	}
	knockouts, err := a.store.Knockouts(ctx, sc.selected.ID)
	if err != nil {
		return err
	}
	rules := sc.selected.Rules

	rows := map[int][]league.StandingRow{}
	for _, t := range tables {
		rows[t.Division] = t.Rows
		if t.Division > rules.PlayoffDivisions {
			continue
		}
		d := postseasonDivision{
			Division:   league.DivisionName(t.Division, sc.selected.DACH),
			DivisionNo: t.Division,
			Top4:       entries(t.Rows[:min(league.PlayoffTeams, len(t.Rows))]),
		}
		for _, k := range knockouts {
			if k.Division != t.Division {
				continue
			}
			switch k.Stage {
			case "semi1":
				d.Semi1 = newBracketMatch(k)
			case "semi2":
				d.Semi2 = newBracketMatch(k)
			case "final":
				d.Final = newBracketMatch(k)
			case "third":
				d.Third = newBracketMatch(k)
			default:
				continue
			}
			d.HasPlayoffs = true
		}
		resp.Divisions = append(resp.Divisions, d)
	}
	relegations, err := a.store.Relegations(ctx, sc.selected.ID)
	if err != nil {
		return err
	}
	for _, k := range relegations {
		resp.Relegation = append(resp.Relegation, newRelegationMatch(k))
	}

	if div1, div2 := rows[1], rows[2]; div1 != nil && div2 != nil {
		at := func(rows []league.StandingRow, position int) *teamEntry {
			if position > len(rows) {
				return nil
			}
			e := entry(rows[position-1])
			return &e
		}
		plan := rules.PlanRelegation(div1, div2)
		resp.RelegationPreview = &relegationPreview{
			Div1Eighth: at(div1, 8), Div1Ninth: at(div1, 9), Div1Tenth: at(div1, 10),
			Div2First: at(div2, 1), Div2Second: at(div2, 2), Div2Third: at(div2, 3),
			Div2Ninth: at(div2, 9), Div2Tenth: at(div2, 10),
			Plan: relegationPlan{
				DirectMoves:         plan.DirectMoves,
				Expansion:           rules.Expansion,
				Down:                entries(plan.Down),
				Up:                  entries(plan.Up),
				Out:                 entries(plan.Out),
				RelegationUpper:     entryPtr(plan.RelegationUpper),
				RelegationLower:     entryPtr(plan.RelegationLower),
				QualifierRelegation: entryPtr(plan.QualifierRelegation),
			},
		}
	}
	writeJSON(w, resp)
	return nil
}
