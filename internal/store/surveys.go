package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"time"
	"unicode/utf8"
)

var (
	ErrNoSurvey        = errors.New("no such survey")
	ErrQuestionsLocked = errors.New("survey has responses, its questions stay")
	ErrSurveyClosed    = errors.New("survey isn't open")
	ErrSurveyEmpty     = errors.New("survey has no questions")
	ErrSurveyOpen      = errors.New("survey is open already")
	ErrSurveyDraft     = errors.New("survey is a draft")
)

const MaxAnswerLength = 2000

const (
	SurveyDraft  = "draft"
	SurveyOpen   = "open"
	SurveyClosed = "closed"
)

type SurveyQuestion struct {
	ID       string   `json:"id"`
	Kind     string   `json:"kind"`
	Label    string   `json:"label"`
	Options  []string `json:"options"`
	Required bool     `json:"required"`
}

// SurveySettings is what an admin sets on a survey. SeasonID nil: every active
// team; ClosesAt is RFC 3339.
type SurveySettings struct {
	SeasonID  *int64
	Title     string
	Intro     string
	Questions []SurveyQuestion
	ClosesAt  *string
}

type Survey struct {
	ID         int64
	SeasonID   *int64
	SeasonName *string
	Title      string
	Intro      string
	Questions  []SurveyQuestion
	OpensAt    *string
	ClosesAt   *string
	Responses  int
	Audience   int
}

func (sv Survey) State(now time.Time) string {
	switch {
	case sv.OpensAt == nil:
		return SurveyDraft
	case sv.ClosesAt != nil && *sv.ClosesAt <= stamp(now):
		return SurveyClosed
	}
	return SurveyOpen
}

type AnswerError struct {
	Question string
	Message  string
}

func (e *AnswerError) Error() string { return e.Message }

// teamInAudience is true for the teams t a survey s is for: every active team,
// or the teams entered in its season (not as qualifier).
const teamInAudience = `(CASE WHEN s.season_id IS NULL THEN t.active
	ELSE EXISTS (SELECT 1 FROM season_teams st WHERE st.season_id = s.season_id AND st.team_id = t.id AND NOT st.is_qualifier) END)`

const surveyQuery = `
	SELECT s.id, s.season_id, se.name, s.title, s.intro, s.questions, s.opens_at, s.closes_at,
	       (SELECT count(*) FROM survey_responses r WHERE r.survey_id = s.id),
	       (SELECT count(*) FROM teams t WHERE ` + teamInAudience + `)
	FROM surveys s LEFT JOIN seasons se ON se.id = s.season_id`

func scanSurvey(row interface{ Scan(...any) error }) (Survey, error) {
	var sv Survey
	var questions string
	err := row.Scan(&sv.ID, &sv.SeasonID, &sv.SeasonName, &sv.Title, &sv.Intro, &questions, &sv.OpensAt, &sv.ClosesAt, &sv.Responses, &sv.Audience)
	if err != nil {
		return sv, err
	}
	err = json.Unmarshal([]byte(questions), &sv.Questions)
	if sv.Questions == nil {
		sv.Questions = []SurveyQuestion{}
	}
	return sv, err
}

func surveyByID(ctx context.Context, q querier, id int64) (Survey, error) {
	sv, err := scanSurvey(q.QueryRowContext(ctx, surveyQuery+" WHERE s.id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return sv, ErrNoSurvey
	}
	return sv, err
}

// Surveys lists the newest first.
func (s *Store) Surveys(ctx context.Context) ([]Survey, error) {
	rows, err := s.db.QueryContext(ctx, surveyQuery+" ORDER BY s.id DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Survey{}
	for rows.Next() {
		sv, err := scanSurvey(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sv)
	}
	return out, rows.Err()
}

func (s *Store) Survey(ctx context.Context, id int64) (Survey, error) {
	return surveyByID(ctx, s.db, id)
}

func auditSurvey(sv SurveySettings) map[string]any {
	questions, _ := json.Marshal(sv.Questions)
	d := map[string]any{"title": sv.Title, "intro": sv.Intro, "questions": string(questions)}
	if sv.SeasonID != nil {
		d["season"] = *sv.SeasonID
	} else {
		d["season"] = nil
	}
	if sv.ClosesAt != nil {
		d["closesAt"] = *sv.ClosesAt
	} else {
		d["closesAt"] = nil
	}
	return d
}

func surveySettings(sv Survey) SurveySettings {
	return SurveySettings{SeasonID: sv.SeasonID, Title: sv.Title, Intro: sv.Intro, Questions: sv.Questions, ClosesAt: sv.ClosesAt}
}

func checkSurveySeason(ctx context.Context, q querier, id *int64) error {
	if id == nil {
		return nil
	}
	var ok bool
	if err := q.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM seasons WHERE id = ?)", *id).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return ErrNoSeason
	}
	return nil
}

// CreateSurvey adds a draft; sv.ClosesAt must be nil, as a draft doesn't close.
func (s *Store) CreateSurvey(ctx context.Context, sv SurveySettings, by *int64, now time.Time) (int64, error) {
	questions, err := json.Marshal(sv.Questions)
	if err != nil {
		return 0, err
	}
	var id int64
	err = s.writeAuth(ctx, func(tx *sql.Tx) error {
		if err := checkSurveySeason(ctx, tx, sv.SeasonID); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO surveys (season_id, title, intro, questions, created_at, created_by)
			VALUES (?, ?, ?, ?, ?, ?)`, sv.SeasonID, sv.Title, sv.Intro, string(questions), stamp(now), by)
		if err != nil {
			return err
		}
		if id, err = res.LastInsertId(); err != nil {
			return err
		}
		return audit(ctx, tx, by, "survey.create", sv.Title, map[string]any{"questions": len(sv.Questions)})
	})
	return id, err
}

// UpdateSurvey saves a survey. Once it has responses its questions stay
// (ErrQuestionsLocked); a draft can't have a closing time (ErrSurveyDraft).
func (s *Store) UpdateSurvey(ctx context.Context, id int64, sv SurveySettings, by *int64, now time.Time) error {
	questions, err := json.Marshal(sv.Questions)
	if err != nil {
		return err
	}
	return s.writeAuth(ctx, func(tx *sql.Tx) error {
		old, err := surveyByID(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := checkSurveySeason(ctx, tx, sv.SeasonID); err != nil {
			return err
		}
		if old.Responses > 0 && !slices.EqualFunc(old.Questions, sv.Questions, func(a, b SurveyQuestion) bool {
			return a.ID == b.ID && a.Kind == b.Kind && a.Label == b.Label && a.Required == b.Required && slices.Equal(a.Options, b.Options)
		}) {
			return ErrQuestionsLocked
		}
		if old.OpensAt == nil && sv.ClosesAt != nil {
			return ErrSurveyDraft
		}
		if _, err := tx.ExecContext(ctx, `UPDATE surveys SET season_id = ?, title = ?, intro = ?, questions = ?, closes_at = ?, updated_at = ?
			WHERE id = ?`, sv.SeasonID, sv.Title, sv.Intro, string(questions), sv.ClosesAt, stamp(now), id); err != nil {
			return err
		}
		diff := changed(auditSurvey(surveySettings(old)), auditSurvey(sv))
		if len(diff["to"].(map[string]any)) == 0 {
			return nil
		}
		return audit(ctx, tx, by, "survey.update", sv.Title, diff)
	})
}

// OpenSurvey opens a draft, or reopens a closed survey by clearing a closing
// time that has passed.
func (s *Store) OpenSurvey(ctx context.Context, id int64, by *int64, now time.Time) error {
	return s.writeAuth(ctx, func(tx *sql.Tx) error {
		sv, err := surveyByID(ctx, tx, id)
		if err != nil {
			return err
		}
		switch {
		case len(sv.Questions) == 0:
			return ErrSurveyEmpty
		case sv.State(now) == SurveyOpen:
			return ErrSurveyOpen
		}
		opens := stamp(now)
		if sv.OpensAt != nil {
			opens = *sv.OpensAt
		}
		if _, err := tx.ExecContext(ctx, "UPDATE surveys SET opens_at = ?, closes_at = NULL, updated_at = ? WHERE id = ?", opens, stamp(now), id); err != nil {
			return err
		}
		return audit(ctx, tx, by, "survey.open", sv.Title, nil)
	})
}

func (s *Store) CloseSurvey(ctx context.Context, id int64, by *int64, now time.Time) error {
	return s.writeAuth(ctx, func(tx *sql.Tx) error {
		sv, err := surveyByID(ctx, tx, id)
		if err != nil {
			return err
		}
		if sv.State(now) != SurveyOpen {
			return ErrSurveyClosed
		}
		if _, err := tx.ExecContext(ctx, "UPDATE surveys SET closes_at = ?, updated_at = ? WHERE id = ?", stamp(now), stamp(now), id); err != nil {
			return err
		}
		return audit(ctx, tx, by, "survey.close", sv.Title, nil)
	})
}

func (s *Store) DeleteSurvey(ctx context.Context, id int64, by *int64) error {
	return s.writeAuth(ctx, func(tx *sql.Tx) error {
		sv, err := surveyByID(ctx, tx, id)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM surveys WHERE id = ?", id); err != nil {
			return err
		}
		return audit(ctx, tx, by, "survey.delete", sv.Title, map[string]any{"responses": sv.Responses})
	})
}

type SurveyResponse struct {
	Team        MatchTeam
	SubmittedAt string
	SubmittedBy *string
	Answers     map[string]any
}

// SurveyResponses are the answers by team name, with the teams in the
// audience that haven't answered.
func (s *Store) SurveyResponses(ctx context.Context, id int64) (Survey, []SurveyResponse, []MatchTeam, error) {
	sv, err := surveyByID(ctx, s.db, id)
	if err != nil {
		return sv, nil, nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT t.id, t.slug, t.name, r.submitted_at, a.name, r.answers
		FROM survey_responses r JOIN teams t ON t.id = r.team_id LEFT JOIN accounts a ON a.id = r.submitted_by
		WHERE r.survey_id = ? ORDER BY lower(t.name), t.id`, id)
	if err != nil {
		return sv, nil, nil, err
	}
	defer rows.Close()
	responses := []SurveyResponse{}
	for rows.Next() {
		var r SurveyResponse
		var answers string
		if err := rows.Scan(&r.Team.ID, &r.Team.Slug, &r.Team.Name, &r.SubmittedAt, &r.SubmittedBy, &answers); err != nil {
			return sv, nil, nil, err
		}
		if err := json.Unmarshal([]byte(answers), &r.Answers); err != nil {
			return sv, nil, nil, err
		}
		responses = append(responses, r)
	}
	if err := rows.Err(); err != nil {
		return sv, nil, nil, err
	}
	missing, err := s.db.QueryContext(ctx, `
		SELECT t.id, t.slug, t.name FROM surveys s, teams t
		WHERE s.id = ?1 AND `+teamInAudience+`
		  AND NOT EXISTS (SELECT 1 FROM survey_responses r WHERE r.survey_id = s.id AND r.team_id = t.id)
		ORDER BY lower(t.name), t.id`, id)
	if err != nil {
		return sv, nil, nil, err
	}
	defer missing.Close()
	teams := []MatchTeam{}
	for missing.Next() {
		var t MatchTeam
		if err := missing.Scan(&t.ID, &t.Slug, &t.Name); err != nil {
			return sv, nil, nil, err
		}
		teams = append(teams, t)
	}
	return sv, responses, teams, missing.Err()
}

type ManagerSurvey struct {
	Survey
	Answers     map[string]any
	SubmittedAt *string
}

// TeamSurveys are the open and closed surveys for the team, newest first.
func (s *Store) TeamSurveys(ctx context.Context, teamID int64, now time.Time) ([]ManagerSurvey, error) {
	rows, err := s.db.QueryContext(ctx, surveyQuery+`
		JOIN teams t ON t.id = ?1 WHERE s.opens_at IS NOT NULL AND `+teamInAudience+` ORDER BY s.id DESC`, teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ManagerSurvey{}
	for rows.Next() {
		sv, err := scanSurvey(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, ManagerSurvey{Survey: sv})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		var answers string
		err := s.db.QueryRowContext(ctx, "SELECT answers, submitted_at FROM survey_responses WHERE survey_id = ? AND team_id = ?",
			out[i].ID, teamID).Scan(&answers, &out[i].SubmittedAt)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(answers), &out[i].Answers); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// AnswerSurvey saves the team's answers, replacing earlier ones while the
// survey is open. A survey that isn't for the team, or is a draft, is ErrNoSurvey.
func (s *Store) AnswerSurvey(ctx context.Context, teamID, surveyID int64, answers map[string]any, by *int64, now time.Time) (ManagerSurvey, error) {
	var out ManagerSurvey
	err := s.writeAuth(ctx, func(tx *sql.Tx) error {
		var inAudience bool
		if err := tx.QueryRowContext(ctx, "SELECT "+teamInAudience+" FROM surveys s, teams t WHERE s.id = ?1 AND t.id = ?2",
			surveyID, teamID).Scan(&inAudience); errors.Is(err, sql.ErrNoRows) {
			return ErrNoSurvey
		} else if err != nil {
			return err
		}
		sv, err := surveyByID(ctx, tx, surveyID)
		if err != nil {
			return err
		}
		if !inAudience || sv.State(now) == SurveyDraft {
			return ErrNoSurvey
		}
		if sv.State(now) == SurveyClosed {
			return ErrSurveyClosed
		}
		clean, err := CheckAnswers(sv.Questions, answers)
		if err != nil {
			return err
		}
		body, err := json.Marshal(clean)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO survey_responses (survey_id, team_id, answers, submitted_at, submitted_by)
			VALUES (?1, ?2, ?3, ?4, ?5)
			ON CONFLICT (survey_id, team_id) DO UPDATE SET answers = excluded.answers, submitted_at = excluded.submitted_at, submitted_by = excluded.submitted_by`,
			surveyID, teamID, string(body), stamp(now), by); err != nil {
			return err
		}
		var team string
		if err := tx.QueryRowContext(ctx, "SELECT name FROM teams WHERE id = ?", teamID).Scan(&team); err != nil {
			return err
		}
		at := stamp(now)
		out = ManagerSurvey{Survey: sv, Answers: clean, SubmittedAt: &at}
		return audit(ctx, tx, by, "survey.answer", sv.Title+" · "+team, nil)
	})
	return out, err
}

// CheckAnswers keeps the answers to the questions, in the shape of their kind,
// and fails with an *AnswerError for the first that doesn't fit. A question
// without an answer is left out unless it is required.
func CheckAnswers(questions []SurveyQuestion, answers map[string]any) (map[string]any, error) {
	clean := map[string]any{}
	for _, q := range questions {
		v, given := answers[q.ID]
		fail := func(msg string) error { return &AnswerError{q.ID, msg} }
		switch q.Kind {
		case "text":
			text, _ := v.(string)
			if utf8.RuneCountInString(text) > MaxAnswerLength {
				return nil, fail("Bitte fass dich auf höchstens 2000 Zeichen.")
			}
			if text != "" {
				clean[q.ID] = text
			}
		case "choice":
			text, _ := v.(string)
			if text != "" && !slices.Contains(q.Options, text) {
				return nil, fail("Bitte wähl eine der Antworten.")
			}
			if text != "" {
				clean[q.ID] = text
			}
		case "multi":
			list, _ := v.([]any)
			picked := []string{}
			for _, item := range list {
				text, _ := item.(string)
				if !slices.Contains(q.Options, text) {
					return nil, fail("Bitte wähl nur unter den Antworten.")
				}
				if !slices.Contains(picked, text) {
					picked = append(picked, text)
				}
			}
			if len(picked) > 0 {
				clean[q.ID] = picked
			}
		case "yesno":
			if b, ok := v.(bool); ok {
				clean[q.ID] = b
			} else if given && v != nil {
				return nil, fail("Bitte antworte mit Ja oder Nein.")
			}
		}
		if _, ok := clean[q.ID]; q.Required && !ok {
			return nil, fail("Diese Frage braucht eine Antwort.")
		}
	}
	return clean, nil
}
