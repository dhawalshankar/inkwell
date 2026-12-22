package api

import (
	"strings"

	"inkwell/internal/league"
	"inkwell/internal/store"
)

// matchDachResult is the current published result of a dach2027 duel. Tables
// and games for a no-show are the league's no-show score: the duel has no
// tables, so no players either.
type matchDachResult struct {
	Revision int `json:"revision"`
	// "tables", "games", "draw", "no_show", "captain", "ruling" or
	// "pending_ruling" (a level relegation duel awaiting the league's ruling).
	DecidedBy   string  `json:"decidedBy"`
	NoShow      *string `json:"noShow"`
	TablesA     int     `json:"tablesA"`
	TablesB     int     `json:"tablesB"`
	TablesDrawn int     `json:"tablesDrawn"`
	GamesA      int     `json:"gamesA"`
	GamesB      int     `json:"gamesB"`
	// Only a league duel awards points.
	Points  bool `json:"points"`
	PointsA int  `json:"pointsA"`
	PointsB int  `json:"pointsB"`
}

func upperSide(s string) *string {
	if s == "" {
		return nil
	}
	u := strings.ToUpper(s)
	return &u
}

// applyDach replaces the legacy result of a dach2027 match with its current
// published revision. Without one (never published, or reopened) no score,
// winner or table is shown, whatever the match row still says.
func applyDach(resp *matchDetailResponse, m *store.MatchDetail, policy league.DACH2027Policy) {
	resp.ScoreA, resp.ScoreB, resp.Winner, resp.Awarded, resp.Deciders = nil, nil, nil, false, 0
	resp.Tables = []matchTable{}
	d := m.Dach
	switch {
	case m.IsLive:
		resp.Mode, resp.Status = "live", "live"
	case m.InReview:
		resp.Mode, resp.Status = "live", "review"
	case d != nil:
		resp.Mode, resp.Status = "recap", "finished"
	default:
		resp.Mode, resp.Status = "preview", "scheduled"
	}
	if d == nil {
		return
	}
	r := &matchDachResult{
		Revision: d.Revision, DecidedBy: string(d.DecidedBy), NoShow: upperSide(d.NoShow),
		TablesA: d.TablesA, TablesB: d.TablesB, TablesDrawn: d.TablesDrawn, GamesA: d.GamesA, GamesB: d.GamesB,
		Points: m.Stage == "regular", PointsA: d.PointsA, PointsB: d.PointsB,
	}
	resp.Dach = r
	if d.NoShow != "" {
		resp.Awarded = true
		if n := policy.NoShow; n != nil {
			if d.NoShow == "b" {
				r.TablesA, r.GamesA = n.Tables, n.Games
			} else {
				r.TablesB, r.GamesB = n.Tables, n.Games
			}
		}
	}
	if d.NoShow == "" || policy.NoShow != nil {
		resp.ScoreA, resp.ScoreB = &r.TablesA, &r.TablesB
	}
	switch {
	case d.Winner != "":
		resp.Winner = upperSide(d.Winner)
	case d.DecidedBy == store.DachDraw:
		w := "D"
		resp.Winner = &w
	}
	for _, t := range d.Tables {
		if t.Kind == "captain_decider" {
			resp.Deciders++
		}
		resp.Tables = append(resp.Tables, newDachMatchTable(t))
	}
}

func newDachMatchTable(t store.DachTableDetail) matchTable {
	mt := matchTable{Tisch: t.No, IsDecider: t.Kind == "captain_decider", Games: []tableGame{}, HasResult: true,
		Outcome: "D", Forfeit: upperSide(t.Forfeit)}
	if t.Outcome != "draw" {
		mt.Outcome = strings.ToUpper(t.Outcome)
	}
	winsA, winsB := 0, 0
	for _, g := range t.Games {
		tg := tableGame{GameNumber: g.No, Winner: strings.ToUpper(g.Winner), OnPlay: upperSide(g.OnPlay)}
		if g.Winner == "a" {
			winsA++
		} else {
			winsB++
		}
		mt.Games = append(mt.Games, tg)
	}
	mt.A = newTableSide(t.PlayerA, t.InkA, winsA)
	mt.B = newTableSide(t.PlayerB, t.InkB, winsB)
	return mt
}
