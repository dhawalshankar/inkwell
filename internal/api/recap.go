package api

import (
	"cmp"
	"net/http"
	"slices"
	"time"

	"inkwell/internal/league"
	"inkwell/internal/store"
)

// How many players and wins the recap lists.
const recapTop = 3

type recapStanding struct {
	teamEntry
	Wins       int `json:"wins"`
	Draws      int `json:"draws"`
	Losses     int `json:"losses"`
	GameWins   int `json:"gameWins"`
	GameLosses int `json:"gameLosses"`
}

type recapTeam struct {
	Team     string  `json:"team"`
	Slug     string  `json:"slug"`
	LogoSlug *string `json:"logoSlug"`
}

func newRecapTeam(t league.Team) *recapTeam {
	return &recapTeam{Team: t.Name, Slug: t.Slug, LogoSlug: logoSlug(t)}
}

type recapDivision struct {
	Division    string `json:"division"`
	DivisionNo  int    `json:"divisionNo"`
	HasPlayoffs bool   `json:"hasPlayoffs"`
	// First after the regular season (or so far, while it runs).
	Leader *recapStanding `json:"leader"`
	// From the final and the 3rd-place match, once their results are out.
	Champion   *recapTeam  `json:"champion"`
	RunnerUp   *recapTeam  `json:"runnerUp"`
	Third      *recapTeam  `json:"third"`
	TopPlayers []eloPlayer `json:"topPlayers"`
}

type recapTotals struct {
	// Finished, published matches of every stage, and all the season's matches.
	Matches         int     `json:"matches"`
	Scheduled       int     `json:"scheduled"`
	Games           int     `json:"games"`
	OvertimeGames   int     `json:"overtimeGames"`
	OvertimePercent float64 `json:"overtimePercent"`
	DrawnGames      int     `json:"drawnGames"`
	Deciders        int     `json:"deciders"`
	Players         int     `json:"players"`
	// Bo3s of dach2027 duels that time ended without a winner.
	TimedDraws int `json:"timedDraws"`
}

type recapInks struct {
	MostPlayed *inkStat `json:"mostPlayed"`
	// The best win rate among combos played at least MinDecks times.
	Best     *inkStat `json:"best"`
	MinDecks int      `json:"minDecks"`
}

type recapResponse struct {
	Season        *int64  `json:"season"`
	SeasonName    *string `json:"seasonName"`
	CurrentSeason *int64  `json:"currentSeason"`
	IsCurrent     bool    `json:"isCurrent"`
	// Every match of the season has its result out.
	Complete      bool            `json:"complete"`
	Divisions     []recapDivision `json:"divisions"`
	Totals        recapTotals     `json:"totals"`
	Inks          recapInks       `json:"inks"`
	BiggestWins   []matchListItem `json:"biggestWins"`
	SeasonOptions []store.Season  `json:"seasonOptions"`
	GeneratedAt   int64           `json:"generatedAt"`
	Format        string          `json:"format"`
}

// recap is /api/public/recap?season=, ours (the original's /rueckblick is a
// placeholder): a season's champions, table leaders, top ELO players, totals,
// ink combos and clearest wins. Totals and wins count finished, published
// matches of every stage; the ink combos count regular matches only, as
// /api/public/stats does.
func (a *API) recap(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	sc, err := a.seasons(r)
	if err != nil {
		return err
	}
	resp := recapResponse{Season: seasonID(sc.selected), CurrentSeason: seasonID(sc.current),
		Divisions: []recapDivision{}, Inks: recapInks{MinDecks: highlightMinDecks}, BiggestWins: []matchListItem{},
		SeasonOptions: sc.all, GeneratedAt: time.Now().UnixMilli(), Format: formatName(league.FormatLegacy)}
	if sc.selected == nil {
		writeJSON(w, resp)
		return nil
	}
	season := sc.selected
	resp.SeasonName, resp.IsCurrent = &season.Name, season.Current
	format, err := a.store.SeasonCompetitionFormat(ctx, season.ID)
	if err != nil {
		return err
	}
	resp.Format = formatName(format)

	tables, err := a.store.Standings(ctx, season.ID)
	if err != nil {
		return err
	}
	knockouts, err := a.store.Knockouts(ctx, season.ID)
	if err != nil {
		return err
	}
	_, elo, err := a.eloDivisions(ctx, season.ID)
	if err != nil {
		return err
	}
	for _, t := range tables {
		d := recapDivision{Division: league.DivisionName(t.Division, season.DACH), DivisionNo: t.Division,
			HasPlayoffs: t.Division <= season.Rules.PlayoffDivisions, TopPlayers: []eloPlayer{}}
		if len(t.Rows) > 0 && t.Rows[0].Played > 0 {
			row := t.Rows[0]
			d.Leader = &recapStanding{teamEntry: entry(row), Wins: row.Wins, Draws: row.Draws, Losses: row.Losses,
				GameWins: row.GameWins, GameLosses: row.GameLosses}
		}
		for _, k := range knockouts {
			if k.Division != t.Division {
				continue
			}
			winner, loser := k.TeamA, k.TeamB
			switch k.Winner() {
			case "":
				continue
			case "b":
				winner, loser = loser, winner
			}
			switch k.Stage {
			case "final":
				d.Champion, d.RunnerUp = newRecapTeam(winner), newRecapTeam(loser)
			case "third":
				d.Third = newRecapTeam(winner)
			}
		}
		for _, e := range elo {
			if e.DivisionNo == t.Division {
				for _, p := range e.Players[:min(recapTop, len(e.Players))] {
					if p.Games > 0 {
						d.TopPlayers = append(d.TopPlayers, p)
					}
				}
			}
		}
		resp.Divisions = append(resp.Divisions, d)
	}

	matches, err := a.store.Matches(ctx, &season.ID)
	if err != nil {
		return err
	}
	resp.Complete = len(matches) > 0
	var final []store.MatchSummary
	for _, m := range matches {
		resp.Totals.Scheduled++
		if !m.Final() {
			resp.Complete = false
			continue
		}
		final = append(final, m)
		resp.Totals.Matches++
		resp.Totals.Deciders += m.Deciders
	}
	margin := func(m store.MatchSummary) int { return max(m.GamesA-m.GamesB, m.GamesB-m.GamesA) }
	// Clearest first; among those as clear, the earliest. Awarded results weren't
	// played, and a duel level on tables is no clear win.
	final = slices.DeleteFunc(final, func(m store.MatchSummary) bool { return m.Awarded || margin(m) == 0 })
	slices.SortStableFunc(final, func(x, y store.MatchSummary) int { return cmp.Compare(margin(y), margin(x)) })
	for _, m := range final[:min(recapTop, len(final))] {
		resp.BiggestWins = append(resp.BiggestWins, newMatchListItem(m))
	}

	apps, err := a.store.Appearances(ctx, store.AppearanceFilter{Season: &season.ID})
	if err != nil {
		return err
	}
	players := map[string]bool{}
	var regular []store.Appearance
	for _, ap := range apps {
		if ap.Player != nil && ap.Games() > 0 {
			players[ap.Player.Slug] = true
		}
		if ap.Stage == "regular" {
			regular = append(regular, ap)
		}
		if !ap.Home {
			continue // a game has two sides; count it once
		}
		resp.Totals.Games += ap.Games()
		resp.Totals.OvertimeGames += ap.Overtime
		resp.Totals.DrawnGames += ap.Drawn
		if ap.TimedDraw {
			resp.Totals.TimedDraws++
		}
	}
	resp.Totals.Players = len(players)
	resp.Totals.OvertimePercent = percent1(resp.Totals.OvertimeGames, resp.Totals.Games)

	combos := inkStats(regular)
	if len(combos) > 0 {
		resp.Inks.MostPlayed = &combos[0]
	}
	for i, s := range combos {
		if s.Decks < highlightMinDecks {
			continue
		}
		if b := resp.Inks.Best; b == nil || s.Winrate > b.Winrate || (s.Winrate == b.Winrate && s.Decks > b.Decks) {
			resp.Inks.Best = &combos[i]
		}
	}
	writeJSON(w, resp)
	return nil
}
