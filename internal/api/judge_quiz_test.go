package api

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

type judgeTestAdminResp struct {
	Questions []struct {
		ID      int64    `json:"id"`
		Prompt  string   `json:"prompt"`
		Options []string `json:"options"`
		Correct []int    `json:"correct"`
		Points  int      `json:"points"`
		Active  bool     `json:"active"`
	} `json:"questions"`
	Links []testLinkResp `json:"links"`
}

type testLinkResp struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	Email       *string `json:"email"`
	SubmittedAt *string `json:"submittedAt"`
	Score       *int    `json:"score"`
	MaxScore    int     `json:"maxScore"`
	PassPercent int     `json:"passPercent"`
	Passed      *bool   `json:"passed"`
	Expired     bool    `json:"expired"`
	ExpiresAt   string  `json:"expiresAt"`
}

type publicTestResp struct {
	Name      string `json:"name"`
	Submitted bool   `json:"submitted"`
	Questions []struct {
		ID       int      `json:"id"`
		Prompt   string   `json:"prompt"`
		Options  []string `json:"options"`
		Multiple bool     `json:"multiple"`
		Points   int      `json:"points"`
	} `json:"questions"`
	Result *testResultResp `json:"result"`
}

type testResultResp struct {
	Score    int  `json:"score"`
	MaxScore int  `json:"maxScore"`
	Passed   bool `json:"passed"`
}

// quizAPI is an empty league on 10.11.2026 with an admin and two questions:
// one with option 1 correct (2 points), one with options 0 and 2 (3 points).
func quizAPI(t *testing.T) (*API, []string) {
	t.Helper()
	a, s := newTestAPI(t)
	a.now = func() time.Time { return judgeNow }
	_, session := loggedIn(t, s, "admin@example.org", "admin")
	admin := cookieOf(session)
	wantStatus(t, post(t, a, "/api/admin/judge-test/links", `{"name":"Kim"}`, admin...), http.StatusConflict, "conflict")
	wantStatus(t, post(t, a, "/api/admin/judge-test/questions",
		`{"prompt":"Eins?","options":["a","b","c"],"correct":[1],"points":2,"active":true}`, admin...), http.StatusOK, "")
	wantStatus(t, post(t, a, "/api/admin/judge-test/questions",
		`{"prompt":"Zwei?","options":["x","y","z"],"correct":[0,2],"points":3,"active":true}`, admin...), http.StatusOK, "")
	return a, admin
}

func createLink(t *testing.T, a *API, admin []string, body string) (testLinkResp, string) {
	t.Helper()
	rec := post(t, a, "/api/admin/judge-test/links", body, admin...)
	wantStatus(t, rec, http.StatusOK, "")
	resp := decode[struct {
		Link testLinkResp `json:"link"`
		URL  string       `json:"url"`
	}](t, rec.Body.Bytes())
	token, ok := strings.CutPrefix(resp.URL, "https://liga.example/judge-test#")
	if !ok || len(token) < 40 {
		t.Fatalf("link url = %q", resp.URL)
	}
	return resp.Link, token
}

func viewTest(t *testing.T, a *API, token string) *httptest.ResponseRecorder {
	t.Helper()
	return post(t, a, "/api/judge-test", `{"token":`+strconv.Quote(token)+`}`)
}

func submitTest(t *testing.T, a *API, token, answers string) *httptest.ResponseRecorder {
	t.Helper()
	return post(t, a, "/api/judge-test/submit", `{"token":`+strconv.Quote(token)+`,"answers":`+answers+`}`)
}

func TestJudgeQuestionValidation(t *testing.T) {
	a, admin := quizAPI(t)
	for _, tc := range []struct{ body, field string }{
		{`{"prompt":"","options":["a","b"],"correct":[0],"points":1,"active":true}`, "prompt"},
		{`{"prompt":"F?","options":["a"],"correct":[0],"points":1,"active":true}`, "options"},
		{`{"prompt":"F?","options":["a",""],"correct":[0],"points":1,"active":true}`, "options"},
		{`{"prompt":"F?","options":["a","b"],"correct":[],"points":1,"active":true}`, "correct"},
		{`{"prompt":"F?","options":["a","b"],"correct":[2],"points":1,"active":true}`, "correct"},
		{`{"prompt":"F?","options":["a","b"],"correct":[0],"points":0,"active":true}`, "points"},
	} {
		rec := post(t, a, "/api/admin/judge-test/questions", tc.body, admin...)
		wantStatus(t, rec, http.StatusBadRequest, "bad_request")
		if !strings.Contains(rec.Body.String(), `"field":"`+tc.field+`"`) {
			t.Fatalf("%s: %s", tc.body, rec.Body)
		}
	}
}

func TestJudgeTestFlow(t *testing.T) {
	a, admin := quizAPI(t)
	link, token := createLink(t, a, admin, `{"name":" Kim ","email":"kim@example.org","passPercent":40}`)
	if link.Name != "Kim" || link.MaxScore != 5 || link.PassPercent != 40 || link.Passed != nil || link.ExpiresAt != "2026-11-24T12:00:00Z" {
		t.Fatalf("link = %+v", link)
	}

	rec := viewTest(t, a, token)
	wantStatus(t, rec, http.StatusOK, "")
	if rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("ETag") != "" {
		t.Fatalf("headers = %v", rec.Header())
	}
	if strings.Contains(rec.Body.String(), "correct") {
		t.Fatalf("test shows the answers: %s", rec.Body)
	}
	test := decode[publicTestResp](t, rec.Body.Bytes())
	if test.Name != "Kim" || test.Submitted || len(test.Questions) != 2 || test.Questions[0].Multiple || !test.Questions[1].Multiple ||
		test.Questions[1].ID != 1 || test.Result != nil {
		t.Fatalf("test = %+v", test)
	}

	list := decode[judgeTestAdminResp](t, get(t, a, "/api/admin/judge-test", admin...).Body.Bytes())
	q := list.Questions[0]
	wantStatus(t, post(t, a, "/api/admin/judge-test/questions/"+strconv.FormatInt(q.ID, 10),
		`{"prompt":"Geändert?","options":["a","b"],"correct":[0],"points":9,"active":true}`, admin...), http.StatusOK, "")
	if again := decode[publicTestResp](t, viewTest(t, a, token).Body.Bytes()); again.Questions[0].Prompt != "Eins?" || len(again.Questions[0].Options) != 3 {
		t.Fatalf("the sent test changed: %+v", again)
	}

	wantStatus(t, submitTest(t, a, token, `{"0":[7]}`), http.StatusBadRequest, "bad_request")
	rec = submitTest(t, a, token, `{"0":[1],"1":[0]}`)
	wantStatus(t, rec, http.StatusOK, "")
	if got := decode[testResultResp](t, rec.Body.Bytes()); got != (testResultResp{2, 5, true}) {
		t.Fatalf("result = %+v", got)
	}
	wantStatus(t, submitTest(t, a, token, `{"0":[1],"1":[0,2]}`), http.StatusConflict, "conflict")
	if done := decode[publicTestResp](t, viewTest(t, a, token).Body.Bytes()); !done.Submitted || done.Result == nil || done.Result.Score != 2 {
		t.Fatalf("after submitting: %+v", done)
	}

	rec = get(t, a, "/api/admin/judge-test/links/"+strconv.FormatInt(link.ID, 10), admin...)
	wantStatus(t, rec, http.StatusOK, "")
	detail := decode[struct {
		Link    testLinkResp `json:"link"`
		Answers []struct {
			Prompt  string `json:"prompt"`
			Correct []int  `json:"correct"`
			Chosen  []int  `json:"chosen"`
			Points  int    `json:"points"`
			Earned  int    `json:"earned"`
		} `json:"answers"`
	}](t, rec.Body.Bytes())
	if detail.Link.Score == nil || *detail.Link.Score != 2 || detail.Link.Passed == nil || !*detail.Link.Passed || len(detail.Answers) != 2 ||
		detail.Answers[0].Prompt != "Eins?" || detail.Answers[0].Earned != 2 || detail.Answers[1].Earned != 0 ||
		len(detail.Answers[1].Chosen) != 1 || len(detail.Answers[1].Correct) != 2 {
		t.Fatalf("detail = %s", rec.Body)
	}

	wantStatus(t, post(t, a, "/api/admin/judge-test/links/"+strconv.FormatInt(link.ID, 10)+"/delete", `{}`, admin...), http.StatusOK, "")
	rec = viewTest(t, a, token)
	wantStatus(t, rec, http.StatusNotFound, "not_found")
	if !strings.Contains(rec.Body.String(), "Dieser Testlink gilt nicht (mehr).") {
		t.Fatal(rec.Body)
	}
	wantStatus(t, viewTest(t, a, "nope"), http.StatusNotFound, "not_found")
}

func TestJudgeTestScoring(t *testing.T) {
	a, admin := quizAPI(t)
	for _, tc := range []struct {
		pass    int
		answers string
		want    testResultResp
	}{
		{50, `{"0":[1],"1":[0]}`, testResultResp{2, 5, false}},
		{50, `{"0":[1],"1":[2,0]}`, testResultResp{5, 5, true}},
		{50, `{"1":[0,2]}`, testResultResp{3, 5, true}},
		{50, `{"0":[0,1],"1":[0,1,2]}`, testResultResp{0, 5, false}},
		{80, `{}`, testResultResp{0, 5, false}},
	} {
		_, token := createLink(t, a, admin, `{"name":"Kim","passPercent":`+strconv.Itoa(tc.pass)+`}`)
		rec := submitTest(t, a, token, tc.answers)
		wantStatus(t, rec, http.StatusOK, "")
		if got := decode[testResultResp](t, rec.Body.Bytes()); got != tc.want {
			t.Errorf("%s at %d%%: %+v, want %+v", tc.answers, tc.pass, got, tc.want)
		}
	}
}

func TestJudgeTestExpires(t *testing.T) {
	a, admin := quizAPI(t)
	_, token := createLink(t, a, admin, `{"name":"Kim","days":1}`)
	wantStatus(t, viewTest(t, a, token), http.StatusOK, "")
	a.now = func() time.Time { return judgeNow.Add(24 * time.Hour) }
	wantStatus(t, viewTest(t, a, token), http.StatusNotFound, "not_found")
	wantStatus(t, submitTest(t, a, token, `{}`), http.StatusNotFound, "not_found")
	list := decode[judgeTestAdminResp](t, get(t, a, "/api/admin/judge-test", admin...).Body.Bytes())
	if len(list.Links) != 1 || !list.Links[0].Expired {
		t.Fatalf("links = %+v", list.Links)
	}
}

func TestDemoJudgeTest(t *testing.T) {
	a, _, judge, admin, _ := judgeAPI(t)
	rec := viewTest(t, a, "inkwell-demo-judge-test")
	wantStatus(t, rec, http.StatusOK, "")
	test := decode[publicTestResp](t, rec.Body.Bytes())
	multiple := 0
	for _, q := range test.Questions {
		if q.Multiple {
			multiple++
		}
	}
	if test.Name != "Demo Kandidat" || test.Submitted || len(test.Questions) != 4 || multiple != 1 {
		t.Fatalf("demo test = %+v", test)
	}
	wantStatus(t, get(t, a, "/api/admin/judge-test", judge...), http.StatusForbidden, "forbidden")
	list := decode[judgeTestAdminResp](t, get(t, a, "/api/admin/judge-test", admin...).Body.Bytes())
	submitted := 0
	for _, l := range list.Links {
		if l.SubmittedAt != nil {
			submitted++
		}
	}
	if len(list.Questions) != 4 || len(list.Links) != 2 || submitted != 1 {
		t.Fatalf("demo judge tests = %+v", list)
	}
}
