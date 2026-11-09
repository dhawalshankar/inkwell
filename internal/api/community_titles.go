package api

import (
	"net/http"

	"inkwell/internal/store"
)

// CommunityTitle is the head of /community/stores/{id}, /community/events/{id}
// or /community/spieler/{id} (kind store, event or player).
func (a *API) CommunityTitle(r *http.Request, kind string, id int64) (title, description string, ok bool, err error) {
	d, err := a.store.Community(r.Context())
	if err != nil {
		return "", "", false, err
	}
	stores := map[int64]store.CommunityStore{}
	for _, st := range d.Stores {
		stores[st.ID] = st
	}
	switch kind {
	case "store":
		if st, found := stores[id]; found {
			return st.Name, st.Name + " in " + st.City + ": Lorcana-Events, Ergebnisse und die besten Spielerinnen und Spieler vor Ort.", true, nil
		}
	case "event":
		for _, e := range d.Events {
			if e.ID == id {
				st := stores[e.StoreID]
				return e.Name, e.Name + " bei " + st.Name + " (" + st.City + "): Platzierungen und Ergebnisse.", true, nil
			}
		}
	case "player":
		for _, p := range d.Players {
			if p.ID == id && !p.Erased {
				return p.Name, p.Name + " in der Lorcana-Community: Wertung, Platzierungen und Events.", true, nil
			}
		}
	}
	return "", "", false, nil
}
