package api

import (
	"net/http"

	"inkwell/internal/draft"
)

type duelObserverOptionJSON struct {
	Key   string   `json:"key"`
	Name  string   `json:"name"`
	Slug  string   `json:"slug,omitempty"`
	Kinds []string `json:"kinds"`
}

// duelObserverOptions are whom the caller's team may send to watch a table
// (an admin: both teams), as keys the observer command takes. People serving
// both teams are left out; the other team's candidates are never sent.
func (a *API) duelObserverOptions(w http.ResponseWriter, r *http.Request) error {
	w.Header().Set("Cache-Control", "no-store")
	dr, actor, err := a.pathDuel(r)
	if err != nil {
		return err
	}
	now := a.now()
	st, err := draft.ReplayDuel(dr, now)
	if err != nil {
		return err
	}
	if st.Allowed(draft.ActObserver, actor, now) != nil {
		return Forbidden("Beobachter tragen die Teams ein.")
	}
	out := map[string][]duelObserverOptionJSON{draft.SideA: {}, draft.SideB: {}}
	for _, side := range []string{draft.SideA, draft.SideB} {
		if actor.Role == draft.RoleTeam && actor.Side != side {
			continue
		}
		for _, o := range st.ObserverCandidates(side) {
			oj := duelObserverOptionJSON{Key: o.Key, Name: o.Name, Kinds: o.Kinds}
			if oj.Kinds == nil {
				oj.Kinds = []string{}
			}
			if id := draft.ObserverPlayer(o.Key); id != 0 {
				if m, ok := st.Member(id); ok {
					oj.Slug = m.Slug
				}
			}
			out[side] = append(out[side], oj)
		}
	}
	writeJSON(w, out)
	return nil
}
