package api

import (
	"errors"
	"net/http"

	"inkwell/internal/elo"
	"inkwell/internal/store"
)

// The individual Bo3s of a dach2027 qualifier pairing, entered and corrected
// by league admins for the ELO. Provisional pending the council (season-4.md):
// it fixes neither the qualifier's format nor its number of tables.

func (a *API) routeAdminQualiBo3s(admin func(handlerFunc) http.Handler) {
	a.mux.Handle("GET /api/admin/quali/pairings/{id}/bo3s", admin(a.adminQualiBo3s))
	a.mux.Handle("POST /api/admin/quali/pairings/{id}/bo3s", admin(a.mutation(a.adminSubmitQualiBo3s)))
}

type qualiBo3TableJSON struct {
	Table   int         `json:"table"`
	Kind    elo.Kind    `json:"kind"`
	Status  elo.Status  `json:"status"`
	PlayerA *int64      `json:"playerA"`
	PlayerB *int64      `json:"playerB"`
	GamesA  int         `json:"gamesA"`
	GamesB  int         `json:"gamesB"`
	Winner  elo.Outcome `json:"winner,omitempty"`
	// "a", "b" or "both" for a forfeit or concession.
	ForfeitBy string `json:"forfeitBy,omitempty"`
}

type qualiBo3RevisionJSON struct {
	Revision  int                 `json:"revision"`
	Reason    *string             `json:"reason"`
	EnteredBy *int64              `json:"enteredBy"`
	EnteredAt string              `json:"enteredAt"`
	Tables    []qualiBo3TableJSON `json:"tables"`
}

type qualiPlayerJSON struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type qualiSideJSON struct {
	Participant int64             `json:"participant"`
	TeamID      int64             `json:"teamId"`
	TeamName    string            `json:"teamName"`
	Roster      []qualiPlayerJSON `json:"roster"`
}

type qualiBo3sJSON struct {
	Pairing        int64  `json:"pairing"`
	Tournament     int64  `json:"tournament"`
	SeasonID       *int64 `json:"seasonId"`
	RatingSeasonID *int64 `json:"ratingSeasonId"`
	Format         string `json:"format"`
	Round          int    `json:"round"`
	Status         string `json:"status"`
	// The team result, for reference: the Bo3s are never derived from it.
	GamesA    *int                   `json:"gamesA"`
	GamesB    *int                   `json:"gamesB"`
	A         qualiSideJSON          `json:"a"`
	B         *qualiSideJSON         `json:"b"`
	Current   int                    `json:"currentRevision"`
	Revisions []qualiBo3RevisionJSON `json:"revisions"`
	// Set by a submission: the revision it left current and whether it added one.
	Revision *int  `json:"revision,omitempty"`
	Created  *bool `json:"created,omitempty"`
}

func optionalID(id int64) *int64 {
	if id == 0 {
		return nil
	}
	return &id
}

func idOrZero(id *int64) int64 {
	if id == nil {
		return 0
	}
	return *id
}

func toQualiSide(s store.QualifierSide) qualiSideJSON {
	out := qualiSideJSON{Participant: s.Participant, TeamID: s.TeamID, TeamName: s.TeamName, Roster: []qualiPlayerJSON{}}
	for _, p := range s.Roster {
		out.Roster = append(out.Roster, qualiPlayerJSON{p.ID, p.Name})
	}
	return out
}

func toQualiBo3s(p *store.QualifierBo3Pairing) qualiBo3sJSON {
	out := qualiBo3sJSON{Pairing: p.Pairing, Tournament: p.Tournament, SeasonID: p.SeasonID, RatingSeasonID: p.RatingSeasonID, Format: p.Format, Round: p.Round,
		Status: p.Status, GamesA: p.GamesA, GamesB: p.GamesB, A: toQualiSide(p.A), Current: p.Current(),
		Revisions: []qualiBo3RevisionJSON{}}
	if p.B != nil {
		b := toQualiSide(*p.B)
		out.B = &b
	}
	for _, r := range p.Revisions {
		rj := qualiBo3RevisionJSON{Revision: r.Revision, Reason: r.Reason, EnteredBy: r.EnteredBy, EnteredAt: r.EnteredAt}
		for _, t := range r.Tables {
			rj.Tables = append(rj.Tables, qualiBo3TableJSON{Table: t.Table, Kind: t.Kind, Status: t.Status,
				PlayerA: optionalID(t.PlayerA), PlayerB: optionalID(t.PlayerB), GamesA: t.GamesA, GamesB: t.GamesB,
				Winner: t.Winner, ForfeitBy: t.ForfeitBy})
		}
		out.Revisions = append(out.Revisions, rj)
	}
	return out
}

func (a *API) adminQualiBo3s(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id", "Diese Begegnung gibt es nicht.")
	if err != nil {
		return err
	}
	p, err := a.store.QualifierBo3s(r.Context(), id)
	if err != nil {
		return qualiBo3Error(err)
	}
	writeJSON(w, toQualiBo3s(p))
	return nil
}

type qualiBo3sRequest struct {
	// The tournament the admin is entering for: a pairing id of another
	// tournament (or season) is refused instead of overwritten.
	TournamentID int64 `json:"tournamentId"`
	// The revision shown when the form was opened, 0 if none.
	BaseRevision int                 `json:"baseRevision"`
	Reason       string              `json:"reason"`
	Tables       []qualiBo3TableJSON `json:"tables"`
}

func (a *API) adminSubmitQualiBo3s(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id", "Diese Begegnung gibt es nicht.")
	if err != nil {
		return err
	}
	var req qualiBo3sRequest
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	if req.TournamentID == 0 {
		return BadRequest("Das Turnier fehlt.").On("tournamentId")
	}
	e := store.QualifierBo3Entry{Tournament: req.TournamentID, Pairing: id, BaseRevision: req.BaseRevision, Reason: req.Reason}
	for _, t := range req.Tables {
		kind := t.Kind
		if kind == "" {
			kind = elo.KindTable
		}
		e.Tables = append(e.Tables, store.QualifierBo3Table{Table: t.Table, Kind: kind, Status: t.Status,
			PlayerA: idOrZero(t.PlayerA), PlayerB: idOrZero(t.PlayerB), GamesA: t.GamesA, GamesB: t.GamesB,
			Winner: t.Winner, ForfeitBy: t.ForfeitBy})
	}
	acc := accountFrom(r)
	rev, created, err := a.store.SubmitQualifierBo3s(r.Context(), e, &acc.ID, a.now())
	if err != nil {
		return qualiBo3Error(err)
	}
	p, err := a.store.QualifierBo3s(r.Context(), id)
	if err != nil {
		return err
	}
	out := toQualiBo3s(p)
	out.Revision, out.Created = &rev, &created
	writeJSON(w, out)
	return nil
}

func qualiBo3Error(err error) error {
	switch {
	case errors.Is(err, store.ErrQualifierPairingNotFound):
		return NotFound("Diese Begegnung gibt es nicht.")
	case errors.Is(err, store.ErrQualifierWrongTournament):
		return &Error{Status: http.StatusConflict, Code: "wrong_tournament", Message: "Diese Begegnung gehört zu einem anderen Turnier.", Field: "tournamentId"}
	case errors.Is(err, store.ErrQualifierNotRated):
		return &Error{Status: http.StatusConflict, Code: "not_rated",
			Message: "Für diese Qualifikation ist keine ELO-Saison gesetzt, deshalb werden keine Einzelergebnisse erfasst. Setzen lässt sie sich unter /admin/qualifikation, solange das Turnier noch nicht begonnen hat."}
	case errors.Is(err, store.ErrQualifierBye):
		return BadRequest("Ein Freilos hat keine Einzelergebnisse.")
	case errors.Is(err, store.ErrQualifierNotPlayed):
		return &Error{Status: http.StatusConflict, Code: "not_played", Message: "Für diese Begegnung ist noch kein Ergebnis gemeldet."}
	case errors.Is(err, store.ErrQualifierBo3Stale):
		return &Error{Status: http.StatusConflict, Code: "stale", Message: "Die Einzelergebnisse wurden inzwischen geändert. Bitte neu laden.", Field: "baseRevision"}
	case errors.Is(err, store.ErrQualifierBo3ReasonRequired):
		return BadRequest("Eine Korrektur braucht eine Begründung.").On("reason")
	case errors.Is(err, store.ErrInvalidQualifierBo3):
		return &Error{Status: http.StatusBadRequest, Code: "invalid_bo3s", Message: "Die Einzelergebnisse sind unvollständig oder widersprüchlich: " + err.Error(), Field: "tables"}
	}
	return err
}
