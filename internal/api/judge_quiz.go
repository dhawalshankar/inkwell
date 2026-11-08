package api

import (
	"errors"
	"net/http"

	"inkwell/internal/store"
)

// The judge test a candidate takes through their link (/judge-test#token).
// It never shows the correct answers, before or after submitting. The token
// travels in the body, like invite links' (auth.go link), so it stays out of
// access logs.

func (a *API) routeJudgeTest() {
	a.mux.Handle("POST /api/judge-test", a.mutation(a.publicJudgeTest))
	a.mux.Handle("POST /api/judge-test/submit", a.mutation(a.submitJudgeTest))
}

var errNoJudgeTest = NotFound("Dieser Testlink gilt nicht (mehr).")

func judgeTestError(err error) error {
	switch {
	case errors.Is(err, store.ErrNoJudgeTest):
		return errNoJudgeTest
	case errors.Is(err, store.ErrTestSubmitted):
		return Conflict("Dieser Test ist schon abgegeben.")
	case errors.Is(err, store.ErrAnswerRange):
		return BadRequest("Eine Antwort passt zu keiner Frage des Tests.").On("answers")
	case errors.Is(err, store.ErrNoActiveQuestion):
		return Conflict("Es gibt noch keine aktive Frage. Leg erst Fragen an.")
	case errors.Is(err, store.ErrNoQuestion):
		return NotFound("Frage nicht gefunden.")
	}
	return err
}

type testQuestionJSON struct {
	ID       int      `json:"id"`
	Prompt   string   `json:"prompt"`
	Options  []string `json:"options"`
	Multiple bool     `json:"multiple"`
	Points   int      `json:"points"`
}

type testResultJSON struct {
	Score    int  `json:"score"`
	MaxScore int  `json:"maxScore"`
	Passed   bool `json:"passed"`
}

type publicTestJSON struct {
	Name      string             `json:"name"`
	ExpiresAt string             `json:"expiresAt"`
	Submitted bool               `json:"submitted"`
	Questions []testQuestionJSON `json:"questions"`
	Result    *testResultJSON    `json:"result"`
}

func testResult(t store.JudgeTest) *testResultJSON {
	if t.Score == nil {
		return nil
	}
	return &testResultJSON{*t.Score, t.MaxScore, store.Passed(*t.Score, t.MaxScore, t.PassPercent)}
}

func (a *API) publicJudgeTest(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Token string `json:"token"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	t, err := a.store.JudgeTestByToken(r.Context(), req.Token, a.now())
	if err != nil {
		return judgeTestError(err)
	}
	out := publicTestJSON{Name: t.Name, ExpiresAt: t.ExpiresAt, Submitted: t.SubmittedAt != nil,
		Questions: make([]testQuestionJSON, len(t.Questions)), Result: testResult(t)}
	for i, q := range t.Questions {
		out.Questions[i] = testQuestionJSON{i, q.Prompt, q.Options, len(q.Correct) > 1, q.Points}
	}
	writeJSON(w, out)
	return nil
}

func (a *API) submitJudgeTest(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Token   string        `json:"token"`
		Answers map[int][]int `json:"answers"`
	}
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	t, err := a.store.SubmitJudgeTest(r.Context(), req.Token, req.Answers, a.now())
	if err != nil {
		return judgeTestError(err)
	}
	writeJSON(w, testResult(t))
	return nil
}
