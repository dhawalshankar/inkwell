package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"time"
	"unicode/utf8"

	"inkwell/internal/auth"
)

// The judge test (/judge-test#token): admins keep a pool of multiple-choice
// questions and send a candidate a link to a snapshot of the active ones.

var (
	ErrNoQuestion       = errors.New("no such judge test question")
	ErrNoActiveQuestion = errors.New("no active judge test question")
	ErrNoJudgeTest      = errors.New("no such judge test, or it expired")
	ErrTestSubmitted    = errors.New("judge test already submitted")
	ErrAnswerRange      = errors.New("answer names an option the question doesn't have")
)

type JudgeQuestionSettings struct {
	Prompt  string   `json:"prompt"`
	Options []string `json:"options"`
	// Indices into Options, ascending.
	Correct []int `json:"correct"`
	Points  int   `json:"points"`
}

type JudgeQuestion struct {
	ID int64
	JudgeQuestionSettings
	Active bool
}

func (s *Store) JudgeQuestions(ctx context.Context) ([]JudgeQuestion, error) {
	return judgeQuestions(ctx, s.db, "")
}

func judgeQuestions(ctx context.Context, q querier, where string, args ...any) ([]JudgeQuestion, error) {
	rows, err := q.QueryContext(ctx, "SELECT id, prompt, options, correct, points, active FROM judge_questions "+where+" ORDER BY id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []JudgeQuestion{}
	for rows.Next() {
		var jq JudgeQuestion
		var options, correct string
		if err := rows.Scan(&jq.ID, &jq.Prompt, &options, &correct, &jq.Points, &jq.Active); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(options), &jq.Options); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(correct), &jq.Correct); err != nil {
			return nil, err
		}
		out = append(out, jq)
	}
	return out, rows.Err()
}

func questionTarget(id int64) string { return "Frage " + strconv.FormatInt(id, 10) }

// auditQuestion leaves out the texts: the audit log names a question, it
// doesn't keep a copy of the answer key.
func auditQuestion(q JudgeQuestionSettings, active bool) map[string]any {
	length := utf8.RuneCountInString(q.Prompt)
	for _, o := range q.Options {
		length += utf8.RuneCountInString(o)
	}
	return map[string]any{"points": q.Points, "active": active, "options": len(q.Options), "correct": len(q.Correct), "textLength": length}
}

func sameTexts(a, b JudgeQuestionSettings) bool {
	return a.Prompt == b.Prompt && slices.Equal(a.Options, b.Options) && slices.Equal(a.Correct, b.Correct)
}

func questionJSON(q JudgeQuestionSettings) (options, correct string, err error) {
	o, err := json.Marshal(q.Options)
	if err != nil {
		return "", "", err
	}
	c, err := json.Marshal(q.Correct)
	return string(o), string(c), err
}

func (s *Store) CreateJudgeQuestion(ctx context.Context, q JudgeQuestionSettings, active bool, by *int64, now time.Time) error {
	options, correct, err := questionJSON(q)
	if err != nil {
		return err
	}
	return s.writeAuth(ctx, func(tx *sql.Tx) error {
		var id int64
		if err := tx.QueryRowContext(ctx, `INSERT INTO judge_questions (prompt, options, correct, points, active, created_at)
			VALUES (?, ?, ?, ?, ?, ?) RETURNING id`, q.Prompt, options, correct, q.Points, active, stamp(now)).Scan(&id); err != nil {
			return err
		}
		return audit(ctx, tx, by, "judge_test.question_create", questionTarget(id), auditQuestion(q, active))
	})
}

func (s *Store) UpdateJudgeQuestion(ctx context.Context, id int64, q JudgeQuestionSettings, active bool, by *int64) error {
	options, correct, err := questionJSON(q)
	if err != nil {
		return err
	}
	return s.writeAuth(ctx, func(tx *sql.Tx) error {
		old, err := judgeQuestions(ctx, tx, "WHERE id = ?", id)
		if err != nil {
			return err
		}
		if len(old) == 0 {
			return ErrNoQuestion
		}
		before, after := auditQuestion(old[0].JudgeQuestionSettings, old[0].Active), auditQuestion(q, active)
		detail := changed(before, after)
		if !sameTexts(old[0].JudgeQuestionSettings, q) {
			detail["from"].(map[string]any)["textLength"] = before["textLength"]
			detail["to"].(map[string]any)["textLength"] = after["textLength"]
		}
		if len(detail["to"].(map[string]any)) == 0 {
			return nil
		}
		if _, err := tx.ExecContext(ctx, "UPDATE judge_questions SET prompt = ?, options = ?, correct = ?, points = ?, active = ? WHERE id = ?",
			q.Prompt, options, correct, q.Points, active, id); err != nil {
			return err
		}
		return audit(ctx, tx, by, "judge_test.question_update", questionTarget(id), detail)
	})
}

func (s *Store) DeleteJudgeQuestion(ctx context.Context, id int64, by *int64) error {
	return s.writeAuth(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, "DELETE FROM judge_questions WHERE id = ?", id)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			if err == nil {
				err = ErrNoQuestion
			}
			return err
		}
		return audit(ctx, tx, by, "judge_test.question_delete", questionTarget(id), nil)
	})
}

type JudgeTest struct {
	ID          int64
	Name        string
	Email       *string
	Questions   []JudgeQuestionSettings
	MaxScore    int
	PassPercent int
	CreatedAt   string
	ExpiresAt   string
	SubmittedAt *string
	// Per question the chosen options, nil where unanswered; nil before submitting.
	Answers [][]int
	Score   *int
}

func (t JudgeTest) Expired(now time.Time) bool { return t.ExpiresAt <= stamp(now) }

func Passed(score, maxScore, passPercent int) bool { return score*100 >= passPercent*maxScore }

// Earned is what the chosen options score on a question: all its points if
// they are exactly the correct ones, else nothing.
func Earned(q JudgeQuestionSettings, chosen []int) int {
	if chosen == nil {
		return 0
	}
	c := slices.Clone(chosen)
	slices.Sort(c)
	if slices.Equal(slices.Compact(c), q.Correct) {
		return q.Points
	}
	return 0
}

const judgeTestQuery = `SELECT id, name, email, questions, max_score, pass_percent, created_at, expires_at, submitted_at, answers, score FROM judge_tests`

func scanJudgeTest(row interface{ Scan(...any) error }) (JudgeTest, error) {
	var t JudgeTest
	var questions string
	var answers *string
	if err := row.Scan(&t.ID, &t.Name, &t.Email, &questions, &t.MaxScore, &t.PassPercent, &t.CreatedAt, &t.ExpiresAt,
		&t.SubmittedAt, &answers, &t.Score); err != nil {
		return t, err
	}
	if err := json.Unmarshal([]byte(questions), &t.Questions); err != nil {
		return t, err
	}
	if answers != nil {
		if err := json.Unmarshal([]byte(*answers), &t.Answers); err != nil {
			return t, err
		}
	}
	return t, nil
}

func (s *Store) JudgeTests(ctx context.Context) ([]JudgeTest, error) {
	rows, err := s.db.QueryContext(ctx, judgeTestQuery+" ORDER BY created_at DESC, id DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []JudgeTest{}
	for rows.Next() {
		t, err := scanJudgeTest(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) JudgeTest(ctx context.Context, id int64) (JudgeTest, error) {
	t, err := scanJudgeTest(s.db.QueryRowContext(ctx, judgeTestQuery+" WHERE id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return t, ErrNoJudgeTest
	}
	return t, err
}

// JudgeTestByToken is the link's test, unless it is unknown or expired.
func (s *Store) JudgeTestByToken(ctx context.Context, token string, now time.Time) (JudgeTest, error) {
	return judgeTestByToken(ctx, s.db, token, now)
}

func judgeTestByToken(ctx context.Context, q querier, token string, now time.Time) (JudgeTest, error) {
	t, err := scanJudgeTest(q.QueryRowContext(ctx, judgeTestQuery+" WHERE token_hash = ? AND expires_at > ?", auth.HashToken(token), stamp(now)))
	if errors.Is(err, sql.ErrNoRows) {
		return t, ErrNoJudgeTest
	}
	return t, err
}

// CreateJudgeTest makes a link to the active questions as they are now and
// returns the test with its token, which isn't stored.
func (s *Store) CreateJudgeTest(ctx context.Context, name string, email *string, passPercent int, expires time.Time, by *int64, now time.Time) (JudgeTest, string, error) {
	var t JudgeTest
	var token string
	err := s.writeAuth(ctx, func(tx *sql.Tx) error {
		active, err := judgeQuestions(ctx, tx, "WHERE active")
		if err != nil {
			return err
		}
		if len(active) == 0 {
			return ErrNoActiveQuestion
		}
		t, token, err = createJudgeTest(ctx, tx, active, name, email, passPercent, expires, by, now)
		return err
	})
	return t, token, err
}

func createJudgeTest(ctx context.Context, tx *sql.Tx, active []JudgeQuestion, name string, email *string, passPercent int, expires time.Time, by *int64, now time.Time) (JudgeTest, string, error) {
	token, hash := auth.NewToken()
	t := JudgeTest{Name: name, Email: email, PassPercent: passPercent, CreatedAt: stamp(now), ExpiresAt: stamp(expires)}
	for _, q := range active {
		t.Questions = append(t.Questions, q.JudgeQuestionSettings)
		t.MaxScore += q.Points
	}
	snapshot, err := json.Marshal(t.Questions)
	if err != nil {
		return t, "", err
	}
	if err := tx.QueryRowContext(ctx, `INSERT INTO judge_tests (token_hash, name, email, questions, max_score, pass_percent, created_at, created_by, expires_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`, hash, name, email, string(snapshot), t.MaxScore, passPercent, t.CreatedAt, by, t.ExpiresAt).Scan(&t.ID); err != nil {
		return t, "", err
	}
	return t, token, audit(ctx, tx, by, "judge_test.create", name, map[string]any{"questions": len(t.Questions), "passPercent": passPercent, "expiresAt": t.ExpiresAt})
}

func (s *Store) DeleteJudgeTest(ctx context.Context, id int64, by *int64) error {
	return s.writeAuth(ctx, func(tx *sql.Tx) error {
		var name string
		err := tx.QueryRowContext(ctx, "DELETE FROM judge_tests WHERE id = ? RETURNING name", id).Scan(&name)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNoJudgeTest
		}
		if err != nil {
			return err
		}
		return audit(ctx, tx, by, "judge_test.delete", name, nil)
	})
}

// SubmitJudgeTest scores the answers (question index → chosen options) and
// stores them; a link takes one submission.
func (s *Store) SubmitJudgeTest(ctx context.Context, token string, answers map[int][]int, now time.Time) (JudgeTest, error) {
	var t JudgeTest
	err := s.writeAuth(ctx, func(tx *sql.Tx) error {
		var err error
		if t, err = judgeTestByToken(ctx, tx, token, now); err != nil {
			return err
		}
		if t.SubmittedAt != nil {
			return ErrTestSubmitted
		}
		t.Answers = make([][]int, len(t.Questions))
		score := 0
		for i, chosen := range answers {
			if i < 0 || i >= len(t.Questions) {
				return ErrAnswerRange
			}
			for _, o := range chosen {
				if o < 0 || o >= len(t.Questions[i].Options) {
					return ErrAnswerRange
				}
			}
			c := slices.Clone(chosen)
			slices.Sort(c)
			t.Answers[i] = slices.Compact(c)
			if t.Answers[i] == nil {
				t.Answers[i] = []int{}
			}
			score += Earned(t.Questions[i], t.Answers[i])
		}
		stored, err := json.Marshal(t.Answers)
		if err != nil {
			return err
		}
		at := stamp(now)
		t.SubmittedAt, t.Score = &at, &score
		if _, err := tx.ExecContext(ctx, "UPDATE judge_tests SET submitted_at = ?, answers = ?, score = ? WHERE id = ?", at, string(stored), score, t.ID); err != nil {
			return err
		}
		return audit(ctx, tx, nil, "judge_test.submit", t.Name,
			map[string]any{"score": score, "maxScore": t.MaxScore, "passed": Passed(score, t.MaxScore, t.PassPercent)})
	})
	return t, err
}
