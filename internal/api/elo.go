package api

import (
	"cmp"
	"context"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"

	"inkwell/internal/elo"
	"inkwell/internal/store"
)

type eloPlayer struct {
	PlayerID int64   `json:"playerId"`
	Name     string  `json:"name"`
	TeamName string  `json:"teamName"`
	Slug     string  `json:"slug"`
	Division string  `json:"division"`
	ImageURL *string `json:"imageUrl"`
	Elo      int     `json:"elo"`
	Games    int     `json:"games"`
	Wins     int     `json:"wins"`
	Losses   int     `json:"losses"`
	Peak     int     `json:"peak"`
	LogoSlug *string `json:"logoSlug"`
	Rank     int     `json:"rank"`

	Draws      int    `json:"draws"`
	TeamSlug   string `json:"teamSlug"`
	DivisionNo int    `json:"divisionNo"`
	// The prize for this rank, if the season has one.
	Prize *int `json:"prize"`
}

type eloDivision struct {
	Division string      `json:"division"`
	Players  []eloPlayer `json:"players"`

	DivisionNo int `json:"divisionNo"`
}

type eloResponse struct {
	Season           *int64        `json:"season"`
	CurrentSeason    *int64        `json:"currentSeason"`
	IsCurrent        bool          `json:"isCurrent"`
	AvailableSeasons []int64       `json:"availableSeasons"`
	StartElo         int           `json:"startElo"`
	KFactor          int           `json:"kFactor"`
	Prizes           []int         `json:"prizes"`
	IncludesPlayoffs bool          `json:"includesPlayoffs"`
	Divisions        []eloDivision `json:"divisions"`
	GeneratedAt      int64         `json:"generatedAt"`

	SeasonOptions []store.Season `json:"seasonOptions"`
}

var eloScore = map[string]float64{"a": 1, "b": 0, "draw": 0.5}

// eloRanking is /api/public/elo?season=: every player of the season by rating,
// per division, the original's shape (see eloDivisions).
func (a *API) eloRanking(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	sc, err := a.seasons(r)
	if err != nil {
		return err
	}
	resp := eloResponse{Season: seasonID(sc.selected), CurrentSeason: seasonID(sc.current), AvailableSeasons: sc.ids(),
		Divisions: []eloDivision{}, SeasonOptions: sc.all, GeneratedAt: time.Now().UnixMilli()}
	if sc.selected == nil {
		writeJSON(w, resp)
		return nil
	}
	resp.IsCurrent = sc.selected.Current
	cfg, divisions, err := a.eloDivisions(ctx, sc.selected.ID)
	if err != nil {
		return err
	}
	resp.StartElo, resp.KFactor, resp.Prizes, resp.IncludesPlayoffs = cfg.Start, cfg.K, cfg.Prizes, cfg.IncludesPlayoffs
	resp.Divisions = divisions
	writeJSON(w, resp)
	return nil
}

// eloDivisions replays a season's games and ranks its players per division.
// Ratings are replayed on every request (a season is a few hundred games), so
// result corrections apply at once. A rostered player without games has the
// start rating; one only on a qualifier team is left out until they play.
func (a *API) eloDivisions(ctx context.Context, seasonID int64) (store.EloSettings, []eloDivision, error) {
	cfg, err := a.store.EloSettings(ctx, seasonID)
	if err != nil {
		return cfg, nil, err
	}

	games, err := a.store.EloGames(ctx, seasonID, cfg.IncludesPlayoffs)
	if err != nil {
		return cfg, nil, err
	}
	replay := make([]elo.Game, len(games))
	for i, g := range games {
		replay[i] = elo.Game{A: g.PlayerA, B: g.PlayerB, Score: eloScore[g.Winner]}
	}
	ratings := elo.Replay(elo.Config{Start: float64(cfg.Start), K: float64(cfg.K)}, replay)

	players, err := a.store.SeasonPlayers(ctx, seasonID, cfg.IncludesPlayoffs)
	if err != nil {
		return cfg, nil, err
	}
	type rated struct {
		store.SeasonPlayer
		elo.Rating
	}
	byDivision := map[int][]rated{}
	for _, p := range players {
		rt := ratings[p.ID]
		if rt == nil {
			if p.Qualifier {
				continue
			}
			rt = &elo.Rating{Rating: float64(cfg.Start), Peak: float64(cfg.Start)}
		}
		byDivision[p.Division] = append(byDivision[p.Division], rated{p, *rt})
	}
	divs := make([]int, 0, len(byDivision))
	for d := range byDivision {
		divs = append(divs, d)
	}
	slices.Sort(divs)
	out := []eloDivision{}
	for _, d := range divs {
		list := byDivision[d]
		// The original's order: displayed (rounded) rating, then games played, then name.
		slices.SortStableFunc(list, func(x, y rated) int {
			return cmp.Or(cmp.Compare(math.Round(y.Rating.Rating), math.Round(x.Rating.Rating)), y.Games-x.Games,
				strings.Compare(strings.ToLower(x.Name), strings.ToLower(y.Name)), cmp.Compare(x.Slug, y.Slug))
		})
		div := eloDivision{Division: divisionLabel(d), DivisionNo: d, Players: make([]eloPlayer, 0, len(list))}
		for i, p := range list {
			ep := eloPlayer{
				PlayerID: p.ID, Name: p.Name, TeamName: p.Team.Name, Slug: p.Slug, Division: div.Division, ImageURL: photoURL(p.Player),
				Elo: int(math.Round(p.Rating.Rating)), Games: p.Games, Wins: p.Wins, Losses: p.Losses,
				Peak: int(math.Round(p.Peak)), LogoSlug: logoSlug(p.Team), Rank: i + 1,
				Draws: p.Draws, TeamSlug: p.Team.Slug, DivisionNo: d,
			}
			if i < len(cfg.Prizes) {
				ep.Prize = &cfg.Prizes[i]
			}
			div.Players = append(div.Players, ep)
		}
		out = append(out, div)
	}
	return cfg, out, nil
}
