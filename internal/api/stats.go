package api

import (
	"cmp"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strconv"
	"time"

	"inkwell/internal/league"
	"inkwell/internal/store"
)

// The original's threshold for the highlighted combo, so a combo played once
// with a 100 % win rate doesn't get it.
const highlightMinDecks = 5

type statsSet struct {
	SetNumber int    `json:"setNumber"`
	Label     string `json:"label"`
	Spieltage []int  `json:"spieltage"`
}

type statsSummary struct {
	PublishedMatches    int     `json:"publishedMatches"`
	MatchesWithInks     int     `json:"matchesWithInks"`
	MatchesWithoutInks  int     `json:"matchesWithoutInks"`
	TotalSingleGames    int     `json:"totalSingleGames"`
	OvertimeSingleGames int     `json:"overtimeSingleGames"`
	OvertimePercent     float64 `json:"overtimePercent"`

	DrawnSingleGames int `json:"drawnSingleGames"`
	// Bo3s of dach2027 duels that time ended without a winner.
	TimedDraws int `json:"timedDraws"`
}

type overtimeByMatchday struct {
	Spieltag      int     `json:"spieltag"`
	TotalGames    int     `json:"totalGames"`
	OvertimeGames int     `json:"overtimeGames"`
	Percent       float64 `json:"percent"`
}

type statsResponse struct {
	Division           string               `json:"division"`
	Spieltag           string               `json:"spieltag"`
	Set                any                  `json:"set"` // "all" or the set number, as on the original
	Season             *int64               `json:"season"`
	AvailableSeasons   []int64              `json:"availableSeasons"`
	CurrentSeason      *int64               `json:"currentSeason"`
	AvailableSpieltage []int                `json:"availableSpieltage"`
	AvailableSets      []statsSet           `json:"availableSets"`
	Summary            statsSummary         `json:"summary"`
	InkCombos          []inkStat            `json:"inkCombos"`
	HighlightCombo     *inkStat             `json:"highlightCombo"`
	HighlightMinDecks  int                  `json:"highlightMinDecks"`
	OvertimeBySpieltag []overtimeByMatchday `json:"overtimeBySpieltag"`
	GeneratedAt        int64                `json:"generatedAt"`

	SeasonOptions []store.Season `json:"seasonOptions"`
	Divisions     []int          `json:"divisions"`
	// A dach2027 season records no overtime.
	Format string `json:"format"`
}

// percent1 is a percentage with one decimal, as the original's overtime shares.
func percent1(part, whole int) float64 {
	if whole == 0 {
		return 0
	}
	return math.Round(float64(part)/float64(whole)*1000) / 10
}

// filterParam reads an optional numeric filter: nil for "" or "all".
func filterParam(r *http.Request, name string) (*int, error) {
	v := r.URL.Query().Get(name)
	if v == "" || v == "all" {
		return nil, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return nil, BadRequest(name + " muss eine Zahl oder all sein")
	}
	return &n, nil
}

func echo(n *int) string {
	if n == nil {
		return "all"
	}
	return strconv.Itoa(*n)
}

// stats is /api/public/stats?season=&division=&spieltag=&set=: ink combo win
// rates and overtime shares of a season's regular matches (playoffs and
// relegation left out, as on the original), counting finished, published
// matches only. Awarded games don't count; drawn games count as played, so a
// win rate is wins per game played.
func (a *API) stats(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	sc, err := a.seasons(r)
	if err != nil {
		return err
	}
	division, err := filterParam(r, "division")
	if err != nil {
		return err
	}
	matchday, err := filterParam(r, "spieltag")
	if err != nil {
		return err
	}
	set, err := filterParam(r, "set")
	if err != nil {
		return err
	}
	resp := statsResponse{Division: echo(division), Spieltag: echo(matchday), Set: "all", Season: seasonID(sc.selected),
		CurrentSeason: seasonID(sc.current), AvailableSeasons: sc.ids(), AvailableSpieltage: []int{},
		AvailableSets: []statsSet{}, InkCombos: []inkStat{}, HighlightMinDecks: highlightMinDecks,
		OvertimeBySpieltag: []overtimeByMatchday{}, SeasonOptions: sc.all, Divisions: []int{},
		GeneratedAt: time.Now().UnixMilli(), Format: formatName(league.FormatLegacy)}
	if set != nil {
		resp.Set = *set
	}
	slices.Sort(resp.AvailableSeasons)
	if sc.selected == nil {
		writeJSON(w, resp)
		return nil
	}

	format, err := a.store.SeasonCompetitionFormat(ctx, sc.selected.ID)
	if err != nil {
		return err
	}
	resp.Format = formatName(format)
	matchdays, err := a.store.Matchdays(ctx, &sc.selected.ID)
	if err != nil {
		return err
	}
	setOf := map[int]*int{}
	for _, md := range matchdays {
		setOf[md.No] = md.SetNo
	}
	matches, err := a.store.Matches(ctx, &sc.selected.ID)
	if err != nil {
		return err
	}
	// The options come from every finished regular match of the season, so a
	// filter never hides the others.
	played := map[int]bool{}
	divisions := map[int]bool{}
	selected := map[int64]bool{}
	for _, m := range matches {
		if m.Stage != "regular" || !m.Final() || m.MatchdayNo == nil {
			continue
		}
		played[*m.MatchdayNo] = true
		divisions[m.Division] = true
		if (division == nil || *division == m.Division) && (matchday == nil || *matchday == *m.MatchdayNo) &&
			(set == nil || (setOf[*m.MatchdayNo] != nil && *setOf[*m.MatchdayNo] == *set)) {
			selected[m.ID] = true
		}
	}
	for no := range played {
		resp.AvailableSpieltage = append(resp.AvailableSpieltage, no)
	}
	slices.Sort(resp.AvailableSpieltage)
	for d := range divisions {
		resp.Divisions = append(resp.Divisions, d)
	}
	slices.Sort(resp.Divisions)
	for _, no := range resp.AvailableSpieltage {
		sn := setOf[no]
		if sn == nil {
			continue
		}
		i := slices.IndexFunc(resp.AvailableSets, func(s statsSet) bool { return s.SetNumber == *sn })
		if i < 0 {
			resp.AvailableSets = append(resp.AvailableSets, statsSet{SetNumber: *sn, Label: fmt.Sprintf("Set %d", *sn)})
			i = len(resp.AvailableSets) - 1
		}
		resp.AvailableSets[i].Spieltage = append(resp.AvailableSets[i].Spieltage, no)
	}
	slices.SortFunc(resp.AvailableSets, func(x, y statsSet) int { return cmp.Compare(x.SetNumber, y.SetNumber) })

	apps, err := a.store.Appearances(ctx, store.AppearanceFilter{Season: &sc.selected.ID})
	if err != nil {
		return err
	}
	var used []store.Appearance
	withoutInks := map[int64]bool{}
	hasTables := map[int64]bool{}
	byMatchday := map[int]*overtimeByMatchday{}
	sum := &resp.Summary
	for _, ap := range apps {
		if !selected[ap.MatchID] {
			continue
		}
		used = append(used, ap)
		hasTables[ap.MatchID] = true
		if ap.Ink == nil || *ap.Ink == "" {
			withoutInks[ap.MatchID] = true
		}
		if !ap.Home {
			continue // a game has two sides; count it once
		}
		sum.TotalSingleGames += ap.Games()
		sum.OvertimeSingleGames += ap.Overtime
		sum.DrawnSingleGames += ap.Drawn
		if ap.TimedDraw {
			sum.TimedDraws++
		}
		o := byMatchday[*ap.MatchdayNo]
		if o == nil {
			o = &overtimeByMatchday{Spieltag: *ap.MatchdayNo}
			byMatchday[*ap.MatchdayNo] = o
		}
		o.TotalGames += ap.Games()
		o.OvertimeGames += ap.Overtime
	}
	sum.PublishedMatches = len(selected)
	for id := range selected {
		if hasTables[id] && !withoutInks[id] {
			sum.MatchesWithInks++
		}
	}
	sum.MatchesWithoutInks = sum.PublishedMatches - sum.MatchesWithInks
	sum.OvertimePercent = percent1(sum.OvertimeSingleGames, sum.TotalSingleGames)
	for _, o := range byMatchday {
		o.Percent = percent1(o.OvertimeGames, o.TotalGames)
		resp.OvertimeBySpieltag = append(resp.OvertimeBySpieltag, *o)
	}
	slices.SortFunc(resp.OvertimeBySpieltag, func(x, y overtimeByMatchday) int { return x.Spieltag - y.Spieltag })

	resp.InkCombos = inkStats(used)
	for i, s := range resp.InkCombos {
		if s.Decks < highlightMinDecks {
			continue
		}
		if h := resp.HighlightCombo; h == nil || s.Winrate > h.Winrate || (s.Winrate == h.Winrate && s.Decks > h.Decks) {
			resp.HighlightCombo = &resp.InkCombos[i]
		}
	}
	writeJSON(w, resp)
	return nil
}
