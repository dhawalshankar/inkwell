package api

import (
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"time"

	"inkwell/internal/league"
	"inkwell/internal/store"
)

// The public league responses keep the original's field names and types (team and
// division as display strings, logoSlug) and only add fields such as slug.

type teamEntry struct {
	Rank     int     `json:"rank"`
	Team     string  `json:"team"`
	Slug     string  `json:"slug"`
	Points   int     `json:"points"`
	LogoSlug *string `json:"logoSlug"`
}

func logoSlug(t league.Team) *string {
	if !t.HasLogo {
		return nil
	}
	return &t.Slug
}

func entry(r league.StandingRow) teamEntry {
	return teamEntry{Rank: r.Rank, Team: r.Team.Name, Slug: r.Team.Slug, Points: r.Points, LogoSlug: logoSlug(r.Team)}
}

func entryPtr(r *league.StandingRow) *teamEntry {
	if r == nil {
		return nil
	}
	e := entry(*r)
	return &e
}

func entries(rows []league.StandingRow) []teamEntry {
	out := make([]teamEntry, 0, len(rows))
	for _, r := range rows {
		out = append(out, entry(r))
	}
	return out
}

func divisionLabel(n int) string { return fmt.Sprintf("Division %d", n) }

type seasonContext struct {
	all      []store.Season
	current  *store.Season
	selected *store.Season
}

func (sc seasonContext) ids() []int64 {
	ids := make([]int64, 0, len(sc.all))
	for _, se := range sc.all {
		ids = append(ids, se.ID)
	}
	return ids
}

func seasonID(se *store.Season) *int64 {
	if se == nil {
		return nil
	}
	return &se.ID
}

// seasons resolves ?season= (an id or "current"): the current season by default,
// else the newest one.
func (a *API) seasons(r *http.Request) (seasonContext, error) {
	all, err := a.store.Seasons(r.Context())
	if err != nil {
		return seasonContext{}, err
	}
	sc := seasonContext{all: all}
	for i := range all {
		if all[i].Current {
			sc.current = &all[i]
		}
	}
	param := r.URL.Query().Get("season")
	if param == "" || param == "current" {
		sc.selected = sc.current
		if sc.selected == nil && len(all) > 0 {
			sc.selected = &all[0]
		}
		return sc, nil
	}
	id, err := strconv.ParseInt(param, 10, 64)
	if err != nil {
		return sc, BadRequest("season muss eine Zahl sein")
	}
	i := slices.IndexFunc(all, func(se store.Season) bool { return se.ID == id })
	if i < 0 {
		return sc, NotFound("Unbekannte Saison")
	}
	sc.selected = &all[i]
	return sc, nil
}

type tableRow struct {
	Team       string          `json:"team"`
	Slug       string          `json:"slug"`
	Played     int             `json:"played"`
	Wins       int             `json:"wins"`
	Draws      int             `json:"draws"`
	Losses     int             `json:"losses"`
	GameWins   int             `json:"gameWins"`
	GameLosses int             `json:"gameLosses"`
	Points     int             `json:"points"`
	Rank       int             `json:"rank"`
	LogoSlug   *string         `json:"logoSlug"`
	Form       []league.Result `json:"form"`
	Playoffs   bool            `json:"playoffs"`
	Move       league.Move     `json:"move"`
	// Already taken off Points; 0 without a deduction.
	PointDeduction int `json:"pointDeduction"`
}

type tableResponse struct {
	Division      string         `json:"division"`
	DivisionNo    int            `json:"divisionNo"`
	Rows          []tableRow     `json:"rows"`
	Season        *int64         `json:"season"`
	CurrentSeason *int64         `json:"currentSeason"`
	Seasons       []int64        `json:"seasons"`
	SeasonOptions []store.Season `json:"seasonOptions"`
	Divisions     []int          `json:"divisions"`
	GeneratedAt   int64          `json:"generatedAt"`
}

func (a *API) table(w http.ResponseWriter, r *http.Request) error {
	division, err := strconv.Atoi(r.PathValue("division"))
	if err != nil || division < 1 {
		return BadRequest("Division muss eine positive Zahl sein")
	}
	sc, err := a.seasons(r)
	if err != nil {
		return err
	}
	resp := tableResponse{
		Division:      divisionLabel(division),
		DivisionNo:    division,
		Rows:          []tableRow{},
		Season:        seasonID(sc.selected),
		CurrentSeason: seasonID(sc.current),
		Seasons:       sc.ids(),
		SeasonOptions: sc.all,
		Divisions:     []int{},
		GeneratedAt:   time.Now().UnixMilli(),
	}
	if sc.selected == nil {
		writeJSON(w, resp)
		return nil
	}
	tables, err := a.store.Standings(r.Context(), sc.selected.ID)
	if err != nil {
		return err
	}
	if len(tables) == 0 {
		writeJSON(w, resp)
		return nil
	}
	lowest := tables[len(tables)-1].Division
	var rows []league.StandingRow
	for _, t := range tables {
		resp.Divisions = append(resp.Divisions, t.Division)
		if t.Division == division {
			rows = t.Rows
		}
	}
	if rows == nil {
		return NotFound("Diese Division gibt es in der Saison nicht")
	}
	for i, row := range rows {
		zone := sc.selected.Rules.Zone(division, lowest, i+1, len(rows))
		resp.Rows = append(resp.Rows, tableRow{
			Team: row.Team.Name, Slug: row.Team.Slug,
			Played: row.Played, Wins: row.Wins, Draws: row.Draws, Losses: row.Losses,
			GameWins: row.GameWins, GameLosses: row.GameLosses, Points: row.Points,
			Rank: row.Rank, LogoSlug: logoSlug(row.Team), Form: row.Form,
			Playoffs: zone.Playoffs, Move: zone.Move, PointDeduction: row.PointDeduction,
		})
	}
	writeJSON(w, resp)
	return nil
}
