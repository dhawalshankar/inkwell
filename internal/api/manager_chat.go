package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"inkwell/internal/store"
)

func (a *API) routeManagerChat(manager func(handlerFunc) http.Handler) {
	chat := "/api/manager/team/{slug}/matches/{id}/chat"
	a.mux.Handle("GET "+chat, manager(a.managerChat))
	a.mux.Handle("POST "+chat, manager(a.mutation(a.managerPostChat)))
	a.mux.Handle("POST "+chat+"/{message}/delete", manager(a.mutation(a.managerDeleteChat)))
}

const maxChatBody = 2000

type chatAuthorJSON struct {
	Name *string      `json:"name"`
	Team *teamRefJSON `json:"team"`
}

type chatMessageJSON struct {
	ID        int64          `json:"id"`
	Body      string         `json:"body"`
	CreatedAt string         `json:"createdAt"`
	Mine      bool           `json:"mine"`
	Author    chatAuthorJSON `json:"author"`
}

type chatJSON struct {
	CanWrite bool              `json:"canWrite"`
	Messages []chatMessageJSON `json:"messages"`
}

func toChatMessage(m store.ChatMessage, accountID int64) chatMessageJSON {
	out := chatMessageJSON{ID: m.ID, Body: m.Body, CreatedAt: m.CreatedAt, Mine: m.AccountID != nil && *m.AccountID == accountID,
		Author: chatAuthorJSON{Name: m.Author}}
	if m.Team != nil {
		out.Author.Team = &teamRefJSON{m.Team.Slug, m.Team.Name}
	}
	return out
}

func (a *API) managerChat(w http.ResponseWriter, r *http.Request) error {
	_, m, err := a.managedMatch(r)
	if err != nil {
		return err
	}
	var after int64
	if v := r.URL.Query().Get("after"); v != "" {
		if after, err = strconv.ParseInt(v, 10, 64); err != nil || after < 0 {
			return BadRequest("after muss eine Nachrichtennummer sein.").On("after")
		}
	}
	list, err := a.store.ChatMessages(r.Context(), m.ID, after)
	if err != nil {
		return err
	}
	out := chatJSON{CanWrite: !m.HasResult, Messages: make([]chatMessageJSON, len(list))}
	for i, msg := range list {
		out.Messages[i] = toChatMessage(msg, accountFrom(r).ID)
	}
	writeJSON(w, out)
	return nil
}

func (a *API) managerPostChat(w http.ResponseWriter, r *http.Request) error {
	teamID, m, err := a.managedMatch(r)
	if err != nil {
		return err
	}
	var req struct {
		Body string `json:"body"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	body := strings.TrimSpace(req.Body)
	switch n := utf8.RuneCountInString(body); {
	case n == 0:
		return BadRequest("Bitte schreib eine Nachricht.").On("body")
	case n > maxChatBody:
		return BadRequest("Die Nachricht ist zu lang (höchstens " + strconv.Itoa(maxChatBody) + " Zeichen).").On("body")
	}
	if m.HasResult {
		return Conflict("Das Spiel hat ein Ergebnis, der Chat ist geschlossen.")
	}
	acc := accountFrom(r)
	manages, err := a.store.ManagesTeam(r.Context(), acc.ID, teamID)
	if err != nil {
		return err
	}
	var side *int64
	if manages {
		side = &teamID
	}
	msg, err := a.store.PostChat(r.Context(), m.ID, acc.ID, side, body, a.now())
	if err != nil {
		return err
	}
	a.hub.chat(m.ID, roomChat{msg: &msg})
	writeJSON(w, toChatMessage(msg, acc.ID))
	return nil
}

func (a *API) managerDeleteChat(w http.ResponseWriter, r *http.Request) error {
	_, m, err := a.managedMatch(r)
	if err != nil {
		return err
	}
	acc := accountFrom(r)
	if !acc.HasRole("admin") {
		return Forbidden("Nachrichten löscht nur die Ligaleitung.")
	}
	errNoMessage := NotFound("Nachricht nicht gefunden.")
	id, err := strconv.ParseInt(r.PathValue("message"), 10, 64)
	if err != nil {
		return errNoMessage
	}
	if err := a.store.DeleteChat(r.Context(), m.ID, id, &acc.ID); errors.Is(err, store.ErrNoChatMessage) {
		return errNoMessage
	} else if err != nil {
		return err
	}
	a.hub.chat(m.ID, roomChat{deleted: id})
	w.WriteHeader(http.StatusNoContent)
	return nil
}
