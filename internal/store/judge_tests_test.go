package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestEarned(t *testing.T) {
	q := JudgeQuestionSettings{Options: []string{"a", "b", "c"}, Correct: []int{0, 2}, Points: 3}
	for _, tc := range []struct {
		chosen []int
		want   int
	}{
		{nil, 0}, {[]int{}, 0}, {[]int{0}, 0}, {[]int{0, 1, 2}, 0}, {[]int{0, 2}, 3}, {[]int{2, 0}, 3}, {[]int{2, 0, 2}, 3},
	} {
		if got := Earned(q, tc.chosen); got != tc.want {
			t.Errorf("Earned(%v) = %d, want %d", tc.chosen, got, tc.want)
		}
	}
	if !Passed(4, 5, 80) || Passed(3, 5, 80) || !Passed(0, 5, 0) {
		t.Fatal("Passed")
	}
}

func TestJudgeTestSnapshot(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx, now := context.Background(), time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	if _, _, err := s.CreateJudgeTest(ctx, "Kim", nil, 80, now.AddDate(0, 0, 14), nil, now); !errors.Is(err, ErrNoActiveQuestion) {
		t.Fatalf("without questions: %v", err)
	}
	q := JudgeQuestionSettings{Prompt: "Eins?", Options: []string{"a", "b"}, Correct: []int{1}, Points: 2}
	if err := s.CreateJudgeQuestion(ctx, q, true, nil, now); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateJudgeQuestion(ctx, JudgeQuestionSettings{Prompt: "Aus?", Options: []string{"a", "b"}, Correct: []int{0}, Points: 5}, false, nil, now); err != nil {
		t.Fatal(err)
	}
	created, token, err := s.CreateJudgeTest(ctx, "Kim", nil, 80, now.AddDate(0, 0, 14), nil, now)
	if err != nil || created.MaxScore != 2 || len(created.Questions) != 1 {
		t.Fatalf("created = %+v, %v", created, err)
	}
	list, _ := s.JudgeQuestions(ctx)
	if err := s.UpdateJudgeQuestion(ctx, list[0].ID, JudgeQuestionSettings{Prompt: "Neu?", Options: []string{"x", "y", "z"}, Correct: []int{2}, Points: 9}, true, nil); err != nil {
		t.Fatal(err)
	}
	got, err := s.JudgeTestByToken(ctx, token, now)
	if err != nil || got.Questions[0].Prompt != "Eins?" || got.MaxScore != 2 {
		t.Fatalf("snapshot = %+v, %v", got, err)
	}
	if _, err := s.SubmitJudgeTest(ctx, token, map[int][]int{1: {0}}, now); !errors.Is(err, ErrAnswerRange) {
		t.Fatalf("answer to question 1: %v", err)
	}
	if _, err := s.SubmitJudgeTest(ctx, token, map[int][]int{0: {2}}, now); !errors.Is(err, ErrAnswerRange) {
		t.Fatalf("option 2: %v", err)
	}
	done, err := s.SubmitJudgeTest(ctx, token, map[int][]int{0: {1}}, now)
	if err != nil || *done.Score != 2 {
		t.Fatalf("submitted = %+v, %v", done, err)
	}
	if _, err := s.SubmitJudgeTest(ctx, token, map[int][]int{}, now); !errors.Is(err, ErrTestSubmitted) {
		t.Fatalf("second submission: %v", err)
	}
	if _, err := s.JudgeTestByToken(ctx, token, now.AddDate(0, 0, 14)); !errors.Is(err, ErrNoJudgeTest) {
		t.Fatalf("expired: %v", err)
	}
}
