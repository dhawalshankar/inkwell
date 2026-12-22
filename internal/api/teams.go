package api

import (
	"cmp"
	"context"
	"math"
	"net/http"
	"slices"
	"time"

	"inkwell/internal/league"
	"inkwell/internal/store"
)

const archiveLabel = "Archiv"

// teamDivision is the original's division string ("Division N", "Liga N" under
// the 2027 concept) for a team in the season, "Archiv" for any other.
func teamDivision(div *int, dach bool) string {
	if div == nil {
		return archiveLabel
	}
	return league.DivisionName(*div, dach)
}

// The original's fields first (active is 0 or 1 there), then ours.
type teamListItem struct {
	ID        int64   `json:"id"`
	Name      string  `json:"name"`
	Short     *string `json:"short"`
	Division  string  `json:"division"`
	LogoSlug  *string `json:"logoSlug"`
	LogoScale float64 `json:"logoScale"`
	Active    int     `json:"active"`
	SortOrder int     `json:"sortOrder"`

	Slug        string  `json:"slug"`
	DivisionNo  *int    `json:"divisionNo"`
	IsQualifier bool    `json:"isQualifier"`
	Founded     *string `json:"founded"`
	Players     int     `json:"players"`
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// teams is a bare array like the original's; divisions are those of ?season=
// (the current season by default).
func (a *API) teams(w http.ResponseWriter, r *http.Request) error {
	sc, err := a.seasons(r)
	if err != nil {
		return err
	}
	list, err := a.store.Teams(r.Context(), seasonID(sc.selected))
	if err != nil {
		return err
	}
	dach := sc.selected != nil && sc.selected.DACH
	out := make([]teamListItem, 0, len(list))
	for _, t := range list {
		out = append(out, teamListItem{
			ID: t.ID, Name: t.Team.Name, Short: t.Short, Division: teamDivision(t.Division, dach), LogoSlug: logoSlug(t.Team),
			LogoScale: t.LogoScale, Active: boolInt(t.Active), SortOrder: t.SortOrder,
			Slug: t.Team.Slug, DivisionNo: t.Division, IsQualifier: t.IsQualifier, Founded: t.Founded, Players: t.Players,
		})
	}
	writeJSON(w, out)
	return nil
}

type teamRef struct {
	Name     string  `json:"name"`
	Short    *string `json:"short"`
	Division string  `json:"division"`
	LogoSlug *string `json:"logoSlug"`
	Slug     string  `json:"slug"`

	DivisionNo *int `json:"divisionNo"`
}

type teamRecord struct {
	Played     int `json:"played"`
	Wins       int `json:"wins"`
	Draws      int `json:"draws"`
	Losses     int `json:"losses"`
	Points     int `json:"points"`
	GameWins   int `json:"gameWins"`
	GameLosses int `json:"gameLosses"`
}

func newTeamRecord(r league.StandingRow) *teamRecord {
	return &teamRecord{Played: r.Played, Wins: r.Wins, Draws: r.Draws, Losses: r.Losses, Points: r.Points,
		GameWins: r.GameWins, GameLosses: r.GameLosses}
}

// The original's shape; empty until the team agreed to publish its links.
type teamSocials struct {
	Homepage  *string `json:"homepage"`
	Instagram *string `json:"instagram"`
	Twitch    *string `json:"twitch"`
	Youtube   *string `json:"youtube"`
	Twitter   *string `json:"twitter"`
}

type teamPerson struct {
	Name     string  `json:"name"`
	ImageURL *string `json:"imageUrl"`

	Slug string `json:"slug"`
}

type rosterPlayer struct {
	Slug     string  `json:"slug"`
	Name     string  `json:"name"`
	Role     *string `json:"role"`
	ImageURL *string `json:"imageUrl"`

	Nickname   *string `json:"nickname"`
	RosterRole string  `json:"rosterRole"`
	// Their games for this team in the roster's season, counted as in playerStats,
	// and their rating there; nil without a game.
	Stats *rosterStats `json:"stats"`
}

type rosterStats struct {
	Games   int     `json:"games"`
	WinRate float64 `json:"winRate"` // 0 to 1
	Elo     *int    `json:"elo"`
}

// teamMatch is a match from the team's side. The scores and result are only set
// on played matches, as on the original.
type teamMatch struct {
	ID           int64   `json:"id"`
	Opponent     string  `json:"opponent"`
	OpponentSlug string  `json:"opponentSlug"`
	OpponentLogo *string `json:"opponentLogo"`
	MatchDate    *string `json:"matchDate"`
	Spieltag     string  `json:"spieltag"`
	StreamURL    *string `json:"streamUrl"`
	OwnScore     *int    `json:"ownScore,omitempty"`
	OppScore     *int    `json:"oppScore,omitempty"`
	Result       *string `json:"result,omitempty"` // "W", "D" or "L"

	Season      int64   `json:"season"`
	Stage       string  `json:"stage"`
	StageLabel  *string `json:"stageLabel"`
	Status      string  `json:"status"`
	ScheduledAt *string `json:"scheduledAt"`
	IsLive      bool    `json:"isLive"`
	VodURL      *string `json:"vodUrl"`
	// The team is the match's team A.
	Home     bool `json:"home"`
	Awarded  bool `json:"awarded"`
	Deciders int  `json:"deciders"`
	Overtime int  `json:"overtime"`
	// As in matchListItem. A relegation duel awaiting its ruling has scores but no result.
	DecidedBy store.DachDecision `json:"decidedBy,omitempty"`
}

func newTeamMatch(m store.MatchSummary, slug string) teamMatch {
	home := m.TeamA.Slug == slug
	opp := m.TeamB
	own, other, side := m.GamesA, m.GamesB, "a"
	if !home {
		opp, own, other, side = m.TeamA, m.GamesB, m.GamesA, "b"
	}
	tm := teamMatch{
		ID: m.ID, Opponent: opp.Name, OpponentSlug: opp.Slug, OpponentLogo: logoSlug(opp),
		MatchDate: localMatchDate(m.ScheduledAt), Spieltag: spieltag(m), StreamURL: m.StreamURL,
		Season: m.SeasonID, Stage: m.Stage, StageLabel: stageLabel(m.Stage), Status: status(m),
		ScheduledAt: m.ScheduledAt, IsLive: m.IsLive, VodURL: m.VodURL, Home: home, Awarded: m.Awarded,
		Deciders: m.Deciders, Overtime: m.Overtime, DecidedBy: m.DecidedBy,
	}
	if m.Final() {
		tm.OwnScore, tm.OppScore, tm.Result = &own, &other, resultFor(m, side)
	}
	return tm
}

// inkStat is one ink combo's tables and games. Awarded games don't count, since
// they weren't played; drawn ones are games without a winner.
type inkStat struct {
	Combo   string  `json:"combo"`
	Label   string  `json:"label"`
	Decks   int     `json:"decks"`
	Games   int     `json:"games"`
	Wins    int     `json:"wins"`
	Winrate float64 `json:"winrate"` // percent, two decimals

	Losses int      `json:"losses"`
	Draws  int      `json:"draws"`
	Inks   []string `json:"inks"`
}

func percent(part, whole int) float64 {
	if whole == 0 {
		return 0
	}
	return math.Round(float64(part)/float64(whole)*10000) / 100
}

// inkStats groups appearances by ink combo, the most played first.
func inkStats(apps []store.Appearance) []inkStat {
	byCombo := map[string]*inkStat{}
	for _, ap := range apps {
		if ap.Ink == nil || *ap.Ink == "" {
			continue
		}
		combo := league.Combo(*ap.Ink)
		s := byCombo[combo]
		if s == nil {
			s = &inkStat{Combo: combo, Label: league.InkLabel(combo), Inks: league.Inks(combo)}
			byCombo[combo] = s
		}
		s.Decks++
		s.Games += ap.Games()
		s.Wins += ap.Won
		s.Losses += ap.Lost
		s.Draws += ap.Drawn
	}
	out := make([]inkStat, 0, len(byCombo))
	for _, s := range byCombo {
		s.Winrate = percent(s.Wins, s.Games)
		out = append(out, *s)
	}
	slices.SortFunc(out, func(a, b inkStat) int {
		return cmp.Or(b.Decks-a.Decks, b.Games-a.Games, cmp.Compare(a.Combo, b.Combo))
	})
	return out
}

// teamSeasonRow is one season of the team. Rank and record are nil for a team
// that was only there for the qualifier relegation.
type teamSeasonRow struct {
	Season      int64       `json:"season"`
	SeasonName  string      `json:"seasonName"`
	Current     bool        `json:"current"`
	Division    string      `json:"division"`
	DivisionNo  int         `json:"divisionNo"`
	IsQualifier bool        `json:"isQualifier"`
	Rank        *int        `json:"rank"`
	Teams       int         `json:"teams"`
	Record      *teamRecord `json:"record"`
}

type teamDetailResponse struct {
	Team           teamRef        `json:"team"`
	Season         *int64         `json:"season"`
	Rank           *int           `json:"rank"`
	Record         *teamRecord    `json:"record"`
	Socials        teamSocials    `json:"socials"`
	Manager        *teamPerson    `json:"manager"`
	Captain        *teamPerson    `json:"captain"`
	Players        []rosterPlayer `json:"players"`
	Played         []teamMatch    `json:"played"`
	Upcoming       []teamMatch    `json:"upcoming"`
	InkPreferences []inkStat      `json:"inkPreferences"`
	GeneratedAt    int64          `json:"generatedAt"`

	SeasonName *string `json:"seasonName"`
	// The season of players, which can differ from season's rank and record.
	RosterSeasonName *string         `json:"rosterSeasonName"`
	Active           bool            `json:"active"`
	Founded          *string         `json:"founded"`
	Discord          *string         `json:"discord"`
	History          []teamSeasonRow `json:"history"`
	// The rank after each matchday of season, oldest first.
	Positions []store.TablePosition `json:"positions"`
}

// team is a team's page: its roster, the rank and record of its main season, and
// its matches, inks and table placings in every season.
func (a *API) team(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	slug := r.PathValue("slug")
	p, err := a.store.TeamProfile(ctx, slug)
	if err != nil {
		return err
	}
	if p == nil {
		return NotFound("Dieses Team gibt es nicht")
	}
	resp := teamDetailResponse{
		Team: teamRef{Name: p.Team.Name, Short: p.Short, Division: teamDivision(p.Division, p.Main != nil && p.Main.Season.DACH), LogoSlug: logoSlug(p.Team),
			Slug: p.Team.Slug, DivisionNo: p.Division},
		Players: []rosterPlayer{}, Played: []teamMatch{}, Upcoming: []teamMatch{}, GeneratedAt: time.Now().UnixMilli(),
		Active: p.Active, Founded: p.Founded, Discord: p.Discord, History: []teamSeasonRow{}, Positions: []store.TablePosition{},
		Socials: teamSocials{p.Links.Homepage, p.Links.Instagram, p.Links.Twitch, p.Links.YouTube, p.Links.TwitterX},
	}
	for _, e := range p.Roster {
		resp.Players = append(resp.Players, rosterPlayer{Slug: e.Player.Slug, Name: e.Player.Name, Role: e.Role, ImageURL: photoURL(e.Player),
			Nickname: e.Player.Nickname, RosterRole: e.RosterRole})
		if e.RosterRole == "captain" && resp.Captain == nil {
			resp.Captain = &teamPerson{Name: e.Player.Name, Slug: e.Player.Slug, ImageURL: photoURL(e.Player)}
		}
	}

	if p.RosterSeason != nil {
		resp.RosterSeasonName = &p.RosterSeason.Season.Name
	}
	for i, ts := range p.Seasons {
		row := teamSeasonRow{Season: ts.Season.ID, SeasonName: ts.Season.Name, Current: ts.Season.Current,
			Division: league.DivisionName(ts.Division, ts.Season.DACH), DivisionNo: ts.Division, IsQualifier: ts.IsQualifier}
		if !ts.IsQualifier {
			tables, err := a.store.Standings(ctx, ts.Season.ID)
			if err != nil {
				return err
			}
			for _, dt := range tables {
				if dt.Division != ts.Division {
					continue
				}
				row.Teams = len(dt.Rows)
				for _, sr := range dt.Rows {
					if sr.Team.Slug == p.Team.Slug {
						row.Rank, row.Record = &sr.Rank, newTeamRecord(sr)
					}
				}
			}
		}
		if &p.Seasons[i] == p.Main {
			resp.Season, resp.SeasonName = &ts.Season.ID, &ts.Season.Name
			resp.Rank, resp.Record = row.Rank, row.Record
			if !ts.IsQualifier {
				if resp.Positions, err = a.store.TablePositions(ctx, ts.Season.ID, ts.Division, p.Team.Slug); err != nil {
					return err
				}
			}
		}
		resp.History = append(resp.History, row)
	}

	matches, err := a.store.TeamMatches(ctx, p.Team.Slug)
	if err != nil {
		return err
	}
	for _, m := range matches {
		if m.Final() {
			resp.Played = append(resp.Played, newTeamMatch(m, p.Team.Slug))
		} else {
			resp.Upcoming = append(resp.Upcoming, newTeamMatch(m, p.Team.Slug))
		}
	}
	slices.Reverse(resp.Played)

	apps, err := a.store.Appearances(ctx, store.AppearanceFilter{Team: &p.Team.Slug})
	if err != nil {
		return err
	}
	resp.InkPreferences = inkStats(apps)
	if p.RosterSeason != nil {
		if err := a.addRosterStats(ctx, resp.Players, apps, p.RosterSeason.Season.ID); err != nil {
			return err
		}
	}
	writeJSON(w, resp)
	return nil
}

func (a *API) addRosterStats(ctx context.Context, players []rosterPlayer, apps []store.Appearance, seasonID int64) error {
	type tally struct{ games, won int }
	played := map[string]tally{}
	for _, ap := range apps {
		if ap.SeasonID == seasonID && ap.Player != nil {
			n := played[ap.Player.Slug]
			played[ap.Player.Slug] = tally{n.games + ap.Games(), n.won + ap.Won}
		}
	}
	if len(played) == 0 {
		return nil
	}
	rating, err := a.eloSeason(ctx, seasonID)
	if err != nil {
		return err
	}
	ratings := map[string]int{}
	for _, d := range rating.divisions {
		for _, p := range d.Players {
			if p.Games > 0 {
				ratings[p.Slug] = p.Elo
			}
		}
	}
	for i := range players {
		n := played[players[i].Slug]
		if n.games == 0 {
			continue
		}
		players[i].Stats = &rosterStats{Games: n.games, WinRate: percent(n.won, n.games) / 100}
		if r, ok := ratings[players[i].Slug]; ok {
			players[i].Stats.Elo = &r
		}
	}
	return nil
}

// TeamTitle is a team page's title and description for the SPA's head, or ok
// false if there is no such team.
func (a *API) TeamTitle(r *http.Request, slug string) (title, description string, ok bool, err error) {
	p, err := a.store.TeamProfile(r.Context(), slug)
	if err != nil || p == nil {
		return "", "", false, err
	}
	description = p.Team.Name + " in der Lorcana-Teamliga: Kader, Ergebnisse und Bilanz"
	if ts := p.Main; ts != nil {
		description += " (" + ts.Season.Name + ", " + league.DivisionName(ts.Division, ts.Season.DACH) + ")"
	}
	return p.Team.Name, description + ".", true, nil
}
