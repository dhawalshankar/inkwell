// Package demo builds the Season 4 demo league testers work with: the fixture
// league (testdata/demo) as the seasons before, and a dach2027 season on top,
// dated around the moment it is built and played through the store's own
// rules, so nothing in it is a state the site couldn't reach.
package demo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"time"

	"inkwell/internal/cards"
	"inkwell/internal/store"
)

type Scenario struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	build       func(*world) error
}

const DefaultScenario = "midseason"

func Scenarios() []Scenario {
	return []Scenario{
		{"preseason", "Vor der Saison", "Relegation, Übergang in die Saison 4, Kader melden und Spielplan erstellen.", (*world).preseason},
		{"midseason", "Mitten in der Saison", "Spieltag 5 läuft: Termine, Decks, Duellraum, Ergebnisse und Streams.", (*world).midseason},
		{"finals", "Saisonende", "Halbfinale und Finale der Liga 1 und die Relegation zur Saison 5.", (*world).finals},
	}
}

var ErrUnknownScenario = errors.New("no such demo scenario")

func Find(id string) (Scenario, error) {
	for _, s := range Scenarios() {
		if s.ID == id {
			return s, nil
		}
	}
	return Scenario{}, fmt.Errorf("%w: %q", ErrUnknownScenario, id)
}

// Guide tells the testers what is prepared and who plays which part.
type Guide struct {
	BuiltAt string  `json:"builtAt"`
	Groups  []Group `json:"groups"`
}

// Group is a set of accounts and matches of its own, so several people can
// test side by side.
type Group struct {
	Name  string `json:"name"`
	Steps []Step `json:"steps"`
}

type Step struct {
	Title string `json:"title"`
	Text  string `json:"text"`
	// Emails of the accounts that take part, in order.
	Logins []string `json:"logins"`
	// Where the step starts.
	Path string `json:"path"`
}

// Files are what a scenario is built from.
type Files struct {
	// The numbered demo files (testdata/demo).
	League fs.FS
	// Cards for a database without any (testdata/lorcast): the decks need them.
	Cards cards.Source
}

// Reset replaces st, which must be empty or a demo database, with the
// scenario as of now.
func Reset(ctx context.Context, st *store.Store, f Files, scenario string, now time.Time) error {
	sc, err := Find(scenario)
	if err != nil {
		return err
	}
	return st.ReplaceDemo(ctx, func(ctx context.Context, next *store.Store) error {
		if err := build(ctx, next, f, sc, now); err != nil {
			return fmt.Errorf("demo scenario %s: %w", sc.ID, err)
		}
		return nil
	})
}

func build(ctx context.Context, st *store.Store, f Files, sc Scenario, now time.Time) error {
	w := &world{ctx: ctx, st: st, now: now.UTC().Truncate(time.Second), rng: newRand(), decks: map[int][]deck{}}
	if err := w.ensureCards(f.Cards); err != nil {
		return err
	}
	if _, err := st.SeedDemo(ctx, f.League); err != nil {
		return err
	}
	if err := sc.build(w); err != nil {
		return err
	}
	if err := w.finish(); err != nil {
		return err
	}
	guide, err := json.Marshal(Guide{BuiltAt: w.now.Format(time.RFC3339), Groups: w.groups()})
	if err != nil {
		return err
	}
	return st.SetDemoScenario(ctx, sc.ID, string(guide))
}
