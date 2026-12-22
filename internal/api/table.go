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

func formatName(f league.CompetitionFormat) string {
	if f == league.FormatLegacy {
		return "legacy"
	}
	return string(f)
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
	*DachColumns
}

// DachColumns are the extra columns of a dach2027 table, where wins, draws and
// losses count duels and a match is one of a duel's four tables.
type DachColumns struct {
	MatchWins   int  `json:"matchWins"`
	MatchDraws  int  `json:"matchDraws"`
	MatchLosses int  `json:"matchLosses"`
	MatchDiff   int  `json:"matchDiff"`
	GameDiff    int  `json:"gameDiff"`
	NoShows     int  `json:"noShows"`
	Unresolved  bool `json:"unresolved"`
}

// heldDuel is a published duel the table leaves out until the league decides
// how it counts.
type heldDuel struct {
	MatchID int64                `json:"matchId"`
	TeamA   string               `json:"teamA"`
	TeamB   string               `json:"teamB"`
	Reason  store.DachHeldReason `json:"reason"`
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
	Format        string         `json:"format"`
	Held          []heldDuel     `json:"held,omitempty"`
	Policy        *tablePolicy   `json:"policy,omitempty"`
	// nil before the division's first result.
	Progress *store.MatchdayProgress `json:"progress"`
}

// tablePolicy is how a dach2027 table counts what the official rules leave open.
type tablePolicy struct {
	// nil while the league has not decided.
	NoShow *noShowPolicy `json:"noShow"`
}

type noShowPolicy struct {
	Matches int `json:"matches"`
	Games   int `json:"games"`
	// A stakeholder decision the league council has not sanctioned yet (season-4.md).
	Provisional bool `json:"provisional"`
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
		Format:        formatName(league.FormatLegacy),
	}
	if sc.selected == nil {
		writeJSON(w, resp)
		return nil
	}
	if resp.Progress, err = a.store.MatchdayProgress(r.Context(), sc.selected.ID, division); err != nil {
		return err
	}
	format, err := a.store.SeasonCompetitionFormat(r.Context(), sc.selected.ID)
	if err != nil {
		return err
	}
	if format == league.FormatDACH2027 {
		return a.dachTable(w, r, resp, sc.selected.ID)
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

func (a *API) dachTable(w http.ResponseWriter, r *http.Request, resp tableResponse, seasonID int64) error {
	resp.Format = string(league.FormatDACH2027)
	policy := league.DefaultDACH2027Policy()
	resp.Policy = &tablePolicy{}
	if n := policy.NoShow; n != nil {
		resp.Policy.NoShow = &noShowPolicy{Matches: n.Tables, Games: n.Games, Provisional: true}
	}
	tables, held, err := a.store.DachStandings(r.Context(), seasonID, policy)
	if err != nil {
		return err
	}
	if len(tables) == 0 {
		writeJSON(w, resp)
		return nil
	}
	division := resp.DivisionNo
	lowest := tables[len(tables)-1].Division
	var rows []league.DuelRow
	for _, t := range tables {
		resp.Divisions = append(resp.Divisions, t.Division)
		if t.Division == division {
			rows = t.Rows
		}
	}
	if rows == nil {
		return NotFound("Diese Division gibt es in der Saison nicht")
	}
	zones := dachZones(rows, division, lowest)
	for i, row := range rows {
		resp.Rows = append(resp.Rows, tableRow{
			Team: row.Team.Name, Slug: row.Team.Slug,
			Played: row.Played, Wins: row.Wins, Draws: row.Draws, Losses: row.Losses,
			GameWins: row.GameWins, GameLosses: row.GameLosses, Points: row.Points,
			Rank: row.Rank, LogoSlug: logoSlug(row.Team), Form: row.Form,
			Playoffs: zones[i].Playoffs, Move: zones[i].Move, PointDeduction: row.PointDeduction,
			DachColumns: &DachColumns{
				MatchWins: row.TableWins, MatchDraws: row.TableDraws, MatchLosses: row.TableLosses,
				MatchDiff: row.MatchDiff(), GameDiff: row.GameDiff(), NoShows: row.NoShows,
				// Teams that have not played yet are level by default, not a case for the league.
				Unresolved: row.Unresolved && row.Played > 0,
			},
		})
	}
	resp.Held = []heldDuel{}
	for _, h := range held {
		if h.Division == division {
			resp.Held = append(resp.Held, heldDuel{MatchID: h.MatchID, TeamA: h.TeamA, TeamB: h.TeamB, Reason: h.Reason})
		}
	}
	writeJSON(w, resp)
	return nil
}

// dachZones labels each row's position, but a group sharing an unresolved rank
// gets no zone when its positions fall into different zones: their order inside
// the group is only by name.
func dachZones(rows []league.DuelRow, division, lowest int) []league.Zone {
	zones := make([]league.Zone, len(rows))
	for i := range rows {
		zones[i] = league.DACH2027Rules.Zone(division, lowest, i+1, len(rows))
	}
	for start := 0; start < len(rows); {
		end := start + 1
		for end < len(rows) && rows[start].Unresolved && rows[end].Unresolved && rows[end].Rank == rows[start].Rank {
			end++
		}
		if slices.ContainsFunc(zones[start:end], func(z league.Zone) bool { return z != zones[start] }) {
			clear(zones[start:end])
		}
		start = end
	}
	return zones
}
