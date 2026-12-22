package api

import (
	"errors"
	"net/http"

	"inkwell/internal/demo"
	"inkwell/internal/jobs"
)

// The Season 4 demo (/demo): what it has prepared for testers, and starting
// it over. Only a server with SEED=season-4 has these routes answer.

// WithDemo offers the demo's logins, its test plan and its reset.
func (a *API) WithDemo(k *demo.Keeper) *API {
	a.demo = k
	return a.WithDemoLogins()
}

type demoResponse struct {
	// "" while the first league is being built.
	Scenario  string          `json:"scenario"`
	BuiltAt   string          `json:"builtAt"`
	Resetting bool            `json:"resetting"`
	Scenarios []demo.Scenario `json:"scenarios"`
	Groups    []demo.Group    `json:"groups"`
}

func (a *API) demoStatus(w http.ResponseWriter, r *http.Request) error {
	if a.demo == nil {
		return NotFound("Hier läuft keine Demo.")
	}
	// Read first: a reset that ends in between still shows as running.
	resetting := a.demo.Resetting()
	scenario, guide, err := a.demo.Status(r.Context())
	if err != nil {
		return err
	}
	if scenario == "" && !resetting {
		return NotFound("Hier läuft keine Demo.")
	}
	groups := guide.Groups
	if groups == nil {
		groups = []demo.Group{}
	}
	w.Header().Set("Cache-Control", "no-cache")
	writeJSON(w, demoResponse{scenario, guide.BuiltAt, resetting, demo.Scenarios(), groups})
	return nil
}

func (a *API) adminResetDemo(w http.ResponseWriter, r *http.Request) error {
	if a.demo == nil {
		return NotFound("Hier läuft keine Demo.")
	}
	var in struct {
		Scenario string `json:"scenario"`
	}
	if err := decodeBody(r, &in); err != nil {
		return err
	}
	isDemo, err := a.store.HasDemoSeed(r.Context())
	if err != nil {
		return err
	}
	if !isDemo {
		return NotFound("Hier läuft keine Demo.")
	}
	switch err := a.demo.Reset(in.Scenario, accountFrom(r).ID); {
	case errors.Is(err, demo.ErrUnknownScenario):
		return BadRequest("Diesen Ausgangspunkt gibt es nicht.")
	case errors.Is(err, jobs.ErrJobRunning):
		return Conflict("Die Demo wird gerade schon neu aufgebaut.")
	case err != nil:
		return err
	}
	return a.demoStatus(w, r)
}

// DemoReset is called when the whole database was replaced.
func (a *API) DemoReset() { a.hub.Reload() }
