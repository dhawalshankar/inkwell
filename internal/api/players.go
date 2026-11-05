package api

import (
	"net/http"
	"slices"
	"strconv"
	"time"

	"inkwell/internal/league"
	"inkwell/internal/store"
)

type playerTeam struct {
	Name     string  `json:"name"`
	Short    *string `json:"short"`
	LogoSlug *string `json:"logoSlug"`

	Slug       string `json:"slug"`
	Division   string `json:"division"`
	DivisionNo int    `json:"divisionNo"`
}

func newPlayerTeam(s store.RosterSpot) playerTeam {
	return playerTeam{Name: s.Team.Name, Short: s.TeamShort, LogoSlug: logoSlug(s.Team), Slug: s.Team.Slug,
		Division: divisionLabel(s.Division), DivisionNo: s.Division}
}

type playerListItem struct {
	Slug string  `json:"slug"`
	Name string  `json:"name"`
	Role *string `json:"role"`
	// Player photos are only served with consent, which nobody has given yet.
	ImageURL *string    `json:"imageUrl"`
	Team     playerTeam `json:"team"`

	Nickname   *string `json:"nickname"`
	RosterRole string  `json:"rosterRole"`
}

type playersResponse struct {
	Season  *int64           `json:"season"`
	Players []playerListItem `json:"players"`

	CurrentSeason *int64         `json:"currentSeason"`
	SeasonOptions []store.Season `json:"seasonOptions"`
	GeneratedAt   int64          `json:"generatedAt"`
}

// players lists the rostered players of ?season= (the current season by default).
func (a *API) players(w http.ResponseWriter, r *http.Request) error {
	sc, err := a.seasons(r)
	if err != nil {
		return err
	}
	resp := playersResponse{Season: seasonID(sc.selected), Players: []playerListItem{}, CurrentSeason: seasonID(sc.current),
		SeasonOptions: sc.all, GeneratedAt: time.Now().UnixMilli()}
	if sc.selected != nil {
		list, err := a.store.Players(r.Context(), sc.selected.ID)
		if err != nil {
			return err
		}
		for _, p := range list {
			resp.Players = append(resp.Players, playerListItem{Slug: p.Slug, Name: p.Name, Role: p.Role,
				Team: newPlayerTeam(p.RosterSpot), Nickname: p.Nickname, RosterRole: p.RosterRole})
		}
	}
	writeJSON(w, resp)
	return nil
}

// The original also sends the Discord handle; we leave it out, as contact data
// isn't needed on a public page.
type playerInfo struct {
	Name     string  `json:"name"`
	Nickname *string `json:"nickname"`
	Discord  *string `json:"discord"`
	ImageURL *string `json:"imageUrl"`
	Role     *string `json:"role"`
}

type teamHistoryEntry struct {
	Season    int64      `json:"season"`
	Team      playerTeam `json:"team"`
	Role      *string    `json:"role"`
	IsCurrent bool       `json:"isCurrent"`

	SeasonName string `json:"seasonName"`
	RosterRole string `json:"rosterRole"`
}

// playerStats counts tables and the games played at them; awarded games don't
// count. gamesPlayed includes drawn games, so winRate is wins per game played.
type playerStats struct {
	Appearances         int     `json:"appearances"`
	GamesPlayed         int     `json:"gamesPlayed"`
	GamesWon            int     `json:"gamesWon"`
	GamesLost           int     `json:"gamesLost"`
	WinRate             float64 `json:"winRate"` // 0 to 1
	OvertimeAppearances int     `json:"overtimeAppearances"`

	GamesDrawn int `json:"gamesDrawn"`
}

type inkPlay struct {
	Ink    string `json:"ink"`
	Count  int    `json:"count"`
	Wins   int    `json:"wins"`
	Losses int    `json:"losses"`

	Draws   int      `json:"draws"`
	Label   string   `json:"label"`
	Inks    []string `json:"inks"`
	Winrate float64  `json:"winrate"` // percent, two decimals
}

// recentTable is one table the player played. tableIndex counts from 0 as on the
// original; tableNo is the table's number.
type recentTable struct {
	MatchID     int64   `json:"matchId"`
	Date        *string `json:"date"`
	Opponent    string  `json:"opponent"`
	TableIndex  int     `json:"tableIndex"`
	Ink         *string `json:"ink"`
	GamesWon    int     `json:"gamesWon"`
	GamesLost   int     `json:"gamesLost"`
	HadOvertime bool    `json:"hadOvertime"`

	TableNo            int     `json:"tableNo"`
	IsDecider          bool    `json:"isDecider"`
	GamesDrawn         int     `json:"gamesDrawn"`
	OpponentSlug       string  `json:"opponentSlug"`
	OpponentPlayer     *string `json:"opponentPlayer"`
	OpponentPlayerSlug *string `json:"opponentPlayerSlug"`
	Team               string  `json:"team"`
	TeamSlug           string  `json:"teamSlug"`
	Season             int64   `json:"season"`
	Spieltag           string  `json:"spieltag"`
	StageLabel         *string `json:"stageLabel"`
	ScheduledAt        *string `json:"scheduledAt"`
}

type playedDeck struct {
	SubmissionID int64    `json:"submissionId"`
	MatchID      int64    `json:"matchId"`
	DeckName     *string  `json:"deckName"`
	Inks         []string `json:"inks"`
	MatchLabel   string   `json:"matchLabel"`
	MatchDate    *string  `json:"matchDate"`
	ImageURL     *string  `json:"imageUrl"`

	DeckID int64 `json:"deckId"`
}

type playerDetailResponse struct {
	Slug        string             `json:"slug"`
	PlayedDecks []playedDeck       `json:"playedDecks"`
	Player      playerInfo         `json:"player"`
	CurrentTeam *playerTeam        `json:"currentTeam"`
	TeamHistory []teamHistoryEntry `json:"teamHistory"`
	Stats       playerStats        `json:"stats"`
	InkPlay     []inkPlay          `json:"inkPlay"`
	Recent      []recentTable      `json:"recent"`
	GeneratedAt int64              `json:"generatedAt"`
}

func appearanceSpieltag(ap store.Appearance) string {
	if l := stageLabel(ap.Stage); l != nil {
		return *l
	}
	if ap.MatchdayNo != nil {
		return strconv.Itoa(*ap.MatchdayNo)
	}
	return ""
}

// matchLabel is the original's "Team A vs Team B · Spieltag 5".
func matchLabel(ap store.Appearance) string {
	a, b := ap.Team.Name, ap.Opponent.Name
	if !ap.Home {
		a, b = b, a
	}
	label := a + " vs " + b
	if l := stageLabel(ap.Stage); l != nil {
		label += " · " + *l
	} else if ap.MatchdayNo != nil {
		label += " · Spieltag " + strconv.Itoa(*ap.MatchdayNo)
	}
	return label
}

func newRecentTable(ap store.Appearance) recentTable {
	rt := recentTable{
		MatchID: ap.MatchID, Date: localMatchDate(ap.ScheduledAt), Opponent: ap.Opponent.Name, TableIndex: ap.TableNo - 1,
		Ink: ap.Ink, GamesWon: ap.Won, GamesLost: ap.Lost, HadOvertime: ap.Overtime > 0,
		TableNo: ap.TableNo, IsDecider: ap.TableNo > 3, GamesDrawn: ap.Drawn, OpponentSlug: ap.Opponent.Slug,
		Team: ap.Team.Name, TeamSlug: ap.Team.Slug, Season: ap.SeasonID, Spieltag: appearanceSpieltag(ap),
		StageLabel: stageLabel(ap.Stage), ScheduledAt: ap.ScheduledAt,
	}
	if ap.OpponentPlayer != nil {
		rt.OpponentPlayer, rt.OpponentPlayerSlug = &ap.OpponentPlayer.Name, &ap.OpponentPlayer.Slug
	}
	return rt
}

// player is a player's page: their teams by season, and their record, inks,
// tables and decks over every season.
func (a *API) player(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	p, err := a.store.PlayerProfile(ctx, r.PathValue("slug"))
	if err != nil {
		return err
	}
	if p == nil {
		return NotFound("Dieses Spielerprofil gibt es nicht")
	}
	resp := playerDetailResponse{
		Slug: p.Slug, PlayedDecks: []playedDeck{}, Player: playerInfo{Name: p.Name, Nickname: p.Nickname, Role: p.Role},
		TeamHistory: []teamHistoryEntry{}, InkPlay: []inkPlay{}, Recent: []recentTable{}, GeneratedAt: time.Now().UnixMilli(),
	}
	for _, h := range p.History {
		resp.TeamHistory = append(resp.TeamHistory, teamHistoryEntry{Season: h.Season.ID, Team: newPlayerTeam(h),
			Role: p.Role, IsCurrent: h.Season.Current, SeasonName: h.Season.Name, RosterRole: h.RosterRole})
		if h.Season.Current {
			t := newPlayerTeam(h)
			resp.CurrentTeam = &t
		}
	}

	apps, err := a.store.Appearances(ctx, nil, &p.Slug)
	if err != nil {
		return err
	}
	st := &resp.Stats
	for _, ap := range apps {
		st.Appearances++
		st.GamesPlayed += ap.Games()
		st.GamesWon += ap.Won
		st.GamesLost += ap.Lost
		st.GamesDrawn += ap.Drawn
		if ap.Overtime > 0 {
			st.OvertimeAppearances++
		}
	}
	st.WinRate = percent(st.GamesWon, st.GamesPlayed) / 100
	for _, s := range inkStats(apps) {
		resp.InkPlay = append(resp.InkPlay, inkPlay{Ink: s.Combo, Count: s.Decks, Wins: s.Wins, Losses: s.Losses,
			Draws: s.Draws, Label: s.Label, Inks: s.Inks, Winrate: s.Winrate})
	}

	slices.Reverse(apps)
	for _, ap := range apps {
		resp.Recent = append(resp.Recent, newRecentTable(ap))
		// A decider's deck comes from the match's pool, so it isn't listed as the player's.
		if ap.DeckID != nil && ap.TableNo <= 3 {
			d := playedDeck{SubmissionID: *ap.DeckID, MatchID: ap.MatchID, Inks: []string{}, MatchLabel: matchLabel(ap),
				MatchDate: localMatchDate(ap.ScheduledAt), DeckID: *ap.DeckID}
			if ap.Ink != nil {
				d.Inks = league.Inks(*ap.Ink)
			}
			resp.PlayedDecks = append(resp.PlayedDecks, d)
		}
	}
	writeJSON(w, resp)
	return nil
}

// PlayerTitle is a player page's title and description for the SPA's head, or
// ok false if there is no such player.
func (a *API) PlayerTitle(r *http.Request, slug string) (title, description string, ok bool, err error) {
	p, err := a.store.PlayerProfile(r.Context(), slug)
	if err != nil || p == nil {
		return "", "", false, err
	}
	description = p.Name
	if len(p.History) > 0 {
		description += " (" + p.History[0].Team.Name + ")"
	}
	return p.Name, description + " in der Lorcana-Teamliga: Bilanz, gespielte Inks und letzte Matches.", true, nil
}
