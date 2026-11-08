package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

func surveyLeague(t *testing.T) *Store {
	t.Helper()
	s := openTest(t)
	mustExec(t, s, `
		INSERT INTO seasons (id, name, starts_on, is_current) VALUES (1, 'Saison 1', '2025-09-01', 0), (2, 'Saison 2', '2026-09-01', 1);
		INSERT INTO teams (id, slug, name, active) VALUES (1, 'crows', 'Soot Crows', 1), (2, 'bears', 'Bramble Badgers', 1),
			(3, 'ducks', 'Puddle Ducks', 1), (4, 'gone', 'Gone', 0);
		INSERT INTO season_teams (season_id, team_id, division, is_qualifier) VALUES (1, 3, 1, 0), (2, 1, 1, 0), (2, 2, 2, 0), (2, 3, 2, 1);`)
	return s
}

var testQuestions = []SurveyQuestion{
	{ID: "q1", Kind: "text", Label: "Wie geht es?", Options: []string{}, Required: true},
	{ID: "q2", Kind: "choice", Label: "Wann?", Options: []string{"Mo", "Di"}},
	{ID: "q3", Kind: "multi", Label: "Was?", Options: []string{"A", "B"}},
	{ID: "q4", Kind: "yesno", Label: "Ja?", Options: []string{}, Required: true},
}

func TestSurveyAudience(t *testing.T) {
	s := surveyLeague(t)
	ctx := context.Background()
	all, err := s.CreateSurvey(ctx, SurveySettings{Title: "Alle", Questions: testQuestions}, nil, t0)
	if err != nil {
		t.Fatal(err)
	}
	season, err := s.CreateSurvey(ctx, SurveySettings{SeasonID: ptr(int64(2)), Title: "Saison", Questions: testQuestions}, nil, t0)
	if err != nil {
		t.Fatal(err)
	}
	list, err := s.Surveys(ctx)
	if err != nil || len(list) != 2 || list[0].ID != season || list[0].Audience != 2 || list[1].ID != all || list[1].Audience != 3 || list[1].State(t0) != SurveyDraft {
		t.Fatalf("surveys = %+v %v", list, err)
	}
	for _, id := range []int64{all, season} {
		if err := s.OpenSurvey(ctx, id, nil, t0); err != nil {
			t.Fatal(err)
		}
	}
	want := map[int64][]int64{1: {season, all}, 2: {season, all}, 3: {all}, 4: nil}
	for team, ids := range want {
		got, err := s.TeamSurveys(ctx, team, t0)
		if err != nil || len(got) != len(ids) {
			t.Fatalf("team %d: %+v %v", team, got, err)
		}
		for i, id := range ids {
			if got[i].ID != id {
				t.Fatalf("team %d: survey %d at %d", team, got[i].ID, i)
			}
		}
	}
	if _, err := s.AnswerSurvey(ctx, 3, season, map[string]any{}, nil, t0); !errors.Is(err, ErrNoSurvey) {
		t.Fatalf("qualifier entry answered the season's survey: %v", err)
	}
}

func TestSurveyQuestionsLockOnFirstAnswer(t *testing.T) {
	s := surveyLeague(t)
	ctx := context.Background()
	id, err := s.CreateSurvey(ctx, SurveySettings{Title: "Umfrage", Questions: testQuestions}, nil, t0)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.OpenSurvey(ctx, id, nil, t0); err != nil {
		t.Fatal(err)
	}
	edited := SurveySettings{Title: "Neu", Intro: "Hallo", Questions: testQuestions[:3]}
	if err := s.UpdateSurvey(ctx, id, edited, nil, t0); err != nil {
		t.Fatalf("before an answer: %v", err)
	}
	full := SurveySettings{Title: "Neu", Intro: "Hallo", Questions: testQuestions}
	if err := s.UpdateSurvey(ctx, id, full, nil, t0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AnswerSurvey(ctx, 1, id, map[string]any{"q1": "gut", "q4": false}, nil, t0); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateSurvey(ctx, id, edited, nil, t0); !errors.Is(err, ErrQuestionsLocked) {
		t.Fatalf("after an answer: %v", err)
	}
	closes := stamp(t0.Add(time.Hour))
	full.Title, full.ClosesAt = "Später", &closes
	if err := s.UpdateSurvey(ctx, id, full, nil, t0); err != nil {
		t.Fatalf("title and closing stay editable: %v", err)
	}
	if err := s.DeleteSurvey(ctx, id, nil); err != nil {
		t.Fatal(err)
	}
	var n int
	mustQuery(t, s, "SELECT count(*) FROM survey_responses", &n)
	if n != 0 {
		t.Fatalf("%d responses outlive the survey", n)
	}
}

func TestSurveyAnswersAreChecked(t *testing.T) {
	s := surveyLeague(t)
	ctx := context.Background()
	id, _ := s.CreateSurvey(ctx, SurveySettings{Title: "Umfrage", Questions: testQuestions}, nil, t0)
	if _, err := s.AnswerSurvey(ctx, 1, id, map[string]any{"q1": "x", "q4": true}, nil, t0); !errors.Is(err, ErrNoSurvey) {
		t.Fatalf("draft: %v", err)
	}
	if err := s.OpenSurvey(ctx, id, nil, t0); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name    string
		answers map[string]any
		field   string
	}{
		{"required text missing", map[string]any{"q4": true}, "q1"},
		{"required text blank", map[string]any{"q1": "", "q4": true}, "q1"},
		{"required yes/no missing", map[string]any{"q1": "x"}, "q4"},
		{"unknown option", map[string]any{"q1": "x", "q4": true, "q2": "Mi"}, "q2"},
		{"unknown multi option", map[string]any{"q1": "x", "q4": true, "q3": []any{"A", "C"}}, "q3"},
		{"yes/no not a bool", map[string]any{"q1": "x", "q4": "ja"}, "q4"},
		{"too long", map[string]any{"q1": string(make([]rune, 2001)), "q4": true}, "q1"},
	}
	for _, c := range cases {
		_, err := s.AnswerSurvey(ctx, 1, id, c.answers, nil, t0)
		var ae *AnswerError
		if !errors.As(err, &ae) || ae.Question != c.field {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	got, err := s.AnswerSurvey(ctx, 1, id, map[string]any{"q1": "ok", "q4": false, "q3": []any{"B", "B"}, "zzz": 1}, nil, t0)
	if err != nil || len(got.Answers) != 3 || got.Answers["q4"] != false {
		t.Fatalf("answers = %+v %v", got.Answers, err)
	}
	if err := s.CloseSurvey(ctx, id, nil, t0.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AnswerSurvey(ctx, 1, id, map[string]any{"q1": "spät", "q4": true}, nil, t0.Add(2*time.Minute)); !errors.Is(err, ErrSurveyClosed) {
		t.Fatalf("closed: %v", err)
	}
	_, responses, missing, err := s.SurveyResponses(ctx, id)
	if err != nil || len(responses) != 1 || responses[0].Team.Slug != "crows" || len(missing) != 2 {
		t.Fatalf("responses = %+v, missing = %+v, %v", responses, missing, err)
	}
	if err := s.OpenSurvey(ctx, id, nil, t0.Add(3*time.Minute)); err != nil {
		t.Fatalf("reopening: %v", err)
	}
	if err := s.OpenSurvey(ctx, id, nil, t0.Add(4*time.Minute)); !errors.Is(err, ErrSurveyOpen) {
		t.Fatalf("opening twice: %v", err)
	}
}

func TestSurveyOpensOnlyWithQuestions(t *testing.T) {
	s := surveyLeague(t)
	ctx := context.Background()
	id, _ := s.CreateSurvey(ctx, SurveySettings{Title: "Leer", Questions: []SurveyQuestion{}}, nil, t0)
	if err := s.OpenSurvey(ctx, id, nil, t0); !errors.Is(err, ErrSurveyEmpty) {
		t.Fatal(err)
	}
	closes := stamp(t0)
	if err := s.UpdateSurvey(ctx, id, SurveySettings{Title: "Leer", Questions: []SurveyQuestion{}, ClosesAt: &closes}, nil, t0); !errors.Is(err, ErrSurveyDraft) {
		t.Fatalf("a draft closing: %v", err)
	}
}

func mustQuery(t *testing.T, s *Store, query string, dest ...any) {
	t.Helper()
	if err := s.db.QueryRow(query).Scan(dest...); err != nil {
		t.Fatal(err)
	}
}
