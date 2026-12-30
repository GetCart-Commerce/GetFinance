package scheduler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/connectors"
	"github.com/robfig/cron/v3"
)

const (
	DefaultTimezone = "Asia/Jakarta"
	RunTimeout      = 90 * time.Second
)

var (
	ErrScheduleNotFound = errors.New("schedule not found")
	cronParser          = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor)
)

type Schedule struct {
	ID                   uuid.UUID      `json:"id"`
	LedgerID             uuid.UUID      `json:"ledger_id"`
	CreatedByUserID      uuid.UUID      `json:"created_by_user_id"`
	Name                 string         `json:"name"`
	Description          string         `json:"description"`
	CronExpr             string         `json:"cron_expr"`
	Timezone             string         `json:"timezone"`
	Status               string         `json:"status"` // active | paused
	PromptTemplate       string         `json:"prompt_template"`
	AllowedConnectionIDs []uuid.UUID    `json:"allowed_connection_ids"`
	Config               map[string]any `json:"config"`
	State                map[string]any `json:"state"`
	LastCursorAt         *time.Time     `json:"last_cursor_at,omitempty"`
	LastRunAt            *time.Time     `json:"last_run_at,omitempty"`
	NextRunAt            time.Time      `json:"next_run_at"`
	CreatedAt            time.Time      `json:"created_at"`
	UpdatedAt            time.Time      `json:"updated_at"`
}

type ScheduleRun struct {
	ID             uuid.UUID  `json:"id"`
	ScheduleID     uuid.UUID  `json:"schedule_id"`
	Status         string     `json:"status"` // running | success | failed
	CursorFrom     *time.Time `json:"cursor_from,omitempty"`
	CursorTo       *time.Time `json:"cursor_to,omitempty"`
	Summary        string     `json:"summary"`
	ToolCallsCount int        `json:"tool_calls_count"`
	EntriesCreated int        `json:"entries_created"`
	EntriesStaged  int        `json:"entries_staged"`
	ErrorMessage   string     `json:"error_message,omitempty"`
	StartedAt      time.Time  `json:"started_at"`
	FinishedAt     *time.Time `json:"finished_at,omitempty"`
}

type CreateScheduleInput struct {
	Name                 string         `json:"name"`
	Description          string         `json:"description"`
	CronExpr             string         `json:"cron_expr"`
	Timezone             string         `json:"timezone"`
	PromptTemplate       string         `json:"prompt_template"`
	AllowedConnectionIDs []uuid.UUID    `json:"allowed_connection_ids"`
	Config               map[string]any `json:"config"`
	InitialState         map[string]any `json:"state"`
}

type UpdateScheduleInput struct {
	Name                 *string        `json:"name,omitempty"`
	Description          *string        `json:"description,omitempty"`
	CronExpr             *string        `json:"cron_expr,omitempty"`
	Timezone             *string        `json:"timezone,omitempty"`
	PromptTemplate       *string        `json:"prompt_template,omitempty"`
	AllowedConnectionIDs *[]uuid.UUID   `json:"allowed_connection_ids,omitempty"`
	Config               map[string]any `json:"config,omitempty"`
	State                map[string]any `json:"state,omitempty"`
}

type RunRequest struct {
	Schedule   Schedule
	RunID      uuid.UUID
	LedgerName string
	CursorFrom time.Time
	CursorTo   time.Time
	Prompt     string
}

type RunResult struct {
	Summary        string
	ToolCallsCount int
	EntriesCreated int
	EntriesStaged  int
	UpdatedState   map[string]any
}

type AgentRunner interface {
	RunScheduledTask(ctx context.Context, req RunRequest) (RunResult, error)
}

type Service struct {
	pool    *pgxpool.Pool
	connSvc *connectors.Service
	runner  AgentRunner
}

func NewService(pool *pgxpool.Pool, connSvc *connectors.Service) *Service {
	return &Service{
		pool:    pool,
		connSvc: connSvc,
	}
}

func (s *Service) SetRunner(r AgentRunner) {
	s.runner = r
}

func ComputeNextRun(cronExpr, tz string, from time.Time) (time.Time, error) {
	expr := strings.TrimSpace(cronExpr)
	if expr == "" {
		return time.Time{}, errors.New("cron_expr is required")
	}
	sched, err := cronParser.Parse(expr)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid cron_expr %q: %w", expr, err)
	}
	if strings.TrimSpace(tz) == "" {
		tz = DefaultTimezone
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid timezone %q: %w", tz, err)
	}
	return sched.Next(from.In(loc)).UTC(), nil
}

func RenderPrompt(template, ledgerName string, cursorFrom, cursorTo time.Time, tz string) string {
	if strings.TrimSpace(tz) == "" {
		tz = DefaultTimezone
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		loc = time.UTC
	}
	r := strings.NewReplacer(
		"{{prev_run_at}}", cursorFrom.In(loc).Format(time.RFC3339),
		"{{current_time}}", cursorTo.In(loc).Format(time.RFC3339),
		"{{ledger_name}}", ledgerName,
	)
	return r.Replace(template)
}

func normalizeScheduleConfig(in map[string]any) (map[string]any, error) {
	out := make(map[string]any, len(in)+1)
	for k, v := range in {
		out[k] = v
	}
	mode, _ := out["mode"].(string)
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode == "" {
		mode = "review_queue"
	}
	if mode != "review_queue" && mode != "auto_post" {
		return nil, fmt.Errorf("config.mode must be 'review_queue' or 'auto_post', got %q", mode)
	}
	out["mode"] = mode
	return out, nil
}

func (s *Service) CreateSchedule(ctx context.Context, ledgerID, userID uuid.UUID, in CreateScheduleInput) (Schedule, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return Schedule{}, errors.New("schedule name is required")
	}
	prompt := strings.TrimSpace(in.PromptTemplate)
	if prompt == "" {
		return Schedule{}, errors.New("prompt_template is required")
	}
	tz := strings.TrimSpace(in.Timezone)
	if tz == "" {
		tz = DefaultTimezone
	}
	nextRun, err := ComputeNextRun(in.CronExpr, tz, time.Now().UTC())
	if err != nil {
		return Schedule{}, err
	}
	if s.connSvc != nil && len(in.AllowedConnectionIDs) > 0 {
		if err := s.connSvc.ValidateAllowedConnectionIDs(ctx, userID, ledgerID, in.AllowedConnectionIDs); err != nil {
			return Schedule{}, err
		}
	}
	allowed := in.AllowedConnectionIDs
	if allowed == nil {
		allowed = []uuid.UUID{}
	}
	cfg, err := normalizeScheduleConfig(in.Config)
	if err != nil {
		return Schedule{}, err
	}
	state := in.InitialState
	if state == nil {
		state = map[string]any{}
	}
	cfgJSON, _ := json.Marshal(cfg)
	stateJSON, _ := json.Marshal(state)

	row := s.pool.QueryRow(ctx, `
		INSERT INTO agent_schedules (
			ledger_id, created_by_user_id, name, description, cron_expr, timezone, status,
			prompt_template, allowed_connection_ids, config_json, state_json, next_run_at
		) VALUES ($1,$2,$3,$4,$5,$6,'active',$7,$8,$9,$10,$11)
		RETURNING id, ledger_id, created_by_user_id, name, description, cron_expr, timezone, status,
		          prompt_template, allowed_connection_ids, config_json, state_json,
		          last_cursor_at, last_run_at, next_run_at, created_at, updated_at
	`, ledgerID, userID, name, strings.TrimSpace(in.Description), strings.TrimSpace(in.CronExpr), tz,
		prompt, allowed, cfgJSON, stateJSON, nextRun)
	return scanSchedule(row)
}

func (s *Service) GetSchedule(ctx context.Context, ledgerID, scheduleID uuid.UUID) (Schedule, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT id, ledger_id, created_by_user_id, name, description, cron_expr, timezone, status,
		       prompt_template, allowed_connection_ids, config_json, state_json,
		       last_cursor_at, last_run_at, next_run_at, created_at, updated_at
		FROM agent_schedules
		WHERE id = $1 AND ledger_id = $2
	`, scheduleID, ledgerID)
	sc, err := scanSchedule(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Schedule{}, ErrScheduleNotFound
	}
	return sc, err
}

func (s *Service) UpdateSchedule(ctx context.Context, ledgerID, userID, scheduleID uuid.UUID, in UpdateScheduleInput) (Schedule, error) {
	cur, err := s.GetSchedule(ctx, ledgerID, scheduleID)
	if err != nil {
		return Schedule{}, err
	}
	if in.Name != nil {
		v := strings.TrimSpace(*in.Name)
		if v == "" {
			return Schedule{}, errors.New("schedule name cannot be empty")
		}
		cur.Name = v
	}
	if in.Description != nil {
		cur.Description = strings.TrimSpace(*in.Description)
	}
	if in.PromptTemplate != nil {
		v := strings.TrimSpace(*in.PromptTemplate)
		if v == "" {
			return Schedule{}, errors.New("prompt_template cannot be empty")
		}
		cur.PromptTemplate = v
	}
	recomputeNext := false
	if in.CronExpr != nil {
		cur.CronExpr = strings.TrimSpace(*in.CronExpr)
		recomputeNext = true
	}
	if in.Timezone != nil {
		tz := strings.TrimSpace(*in.Timezone)
		if tz == "" {
			tz = DefaultTimezone
		}
		cur.Timezone = tz
		recomputeNext = true
	}
	if recomputeNext {
		nextRun, err := ComputeNextRun(cur.CronExpr, cur.Timezone, time.Now().UTC())
		if err != nil {
			return Schedule{}, err
		}
		cur.NextRunAt = nextRun
	}
	if in.AllowedConnectionIDs != nil {
		if s.connSvc != nil && len(*in.AllowedConnectionIDs) > 0 {
			if err := s.connSvc.ValidateAllowedConnectionIDs(ctx, userID, ledgerID, *in.AllowedConnectionIDs); err != nil {
				return Schedule{}, err
			}
		}
		cur.AllowedConnectionIDs = *in.AllowedConnectionIDs
		if cur.AllowedConnectionIDs == nil {
			cur.AllowedConnectionIDs = []uuid.UUID{}
		}
	}
	if in.Config != nil {
		merged := make(map[string]any, len(cur.Config)+len(in.Config))
		for k, v := range cur.Config {
			merged[k] = v
		}
		for k, v := range in.Config {
			merged[k] = v
		}
		cfg, err := normalizeScheduleConfig(merged)
		if err != nil {
			return Schedule{}, err
		}
		cur.Config = cfg
	}
	if in.State != nil {
		cur.State = in.State
	}

	cfgJSON, _ := json.Marshal(cur.Config)
	stateJSON, _ := json.Marshal(cur.State)

	row := s.pool.QueryRow(ctx, `
		UPDATE agent_schedules
		SET name = $3, description = $4, cron_expr = $5, timezone = $6, prompt_template = $7,
		    allowed_connection_ids = $8, config_json = $9, state_json = $10, next_run_at = $11, updated_at = NOW()
		WHERE id = $1 AND ledger_id = $2
		RETURNING id, ledger_id, created_by_user_id, name, description, cron_expr, timezone, status,
		          prompt_template, allowed_connection_ids, config_json, state_json,
		          last_cursor_at, last_run_at, next_run_at, created_at, updated_at
	`, scheduleID, ledgerID, cur.Name, cur.Description, cur.CronExpr, cur.Timezone, cur.PromptTemplate,
		cur.AllowedConnectionIDs, cfgJSON, stateJSON, cur.NextRunAt)
	return scanSchedule(row)
}

func (s *Service) PauseSchedule(ctx context.Context, ledgerID, scheduleID uuid.UUID) (Schedule, error) {
	row := s.pool.QueryRow(ctx, `
		UPDATE agent_schedules
		SET status = 'paused', updated_at = NOW()
		WHERE id = $1 AND ledger_id = $2
		RETURNING id, ledger_id, created_by_user_id, name, description, cron_expr, timezone, status,
		          prompt_template, allowed_connection_ids, config_json, state_json,
		          last_cursor_at, last_run_at, next_run_at, created_at, updated_at
	`, scheduleID, ledgerID)
	sc, err := scanSchedule(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Schedule{}, ErrScheduleNotFound
	}
	return sc, err
}

func (s *Service) ResumeSchedule(ctx context.Context, ledgerID, scheduleID uuid.UUID) (Schedule, error) {
	cur, err := s.GetSchedule(ctx, ledgerID, scheduleID)
	if err != nil {
		return Schedule{}, err
	}
	nextRun, err := ComputeNextRun(cur.CronExpr, cur.Timezone, time.Now().UTC())
	if err != nil {
		return Schedule{}, err
	}
	row := s.pool.QueryRow(ctx, `
		UPDATE agent_schedules
		SET status = 'active', next_run_at = $3, updated_at = NOW()
		WHERE id = $1 AND ledger_id = $2
		RETURNING id, ledger_id, created_by_user_id, name, description, cron_expr, timezone, status,
		          prompt_template, allowed_connection_ids, config_json, state_json,
		          last_cursor_at, last_run_at, next_run_at, created_at, updated_at
	`, scheduleID, ledgerID, nextRun)
	return scanSchedule(row)
}

func (s *Service) DeleteSchedule(ctx context.Context, ledgerID, scheduleID uuid.UUID) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM agent_schedules WHERE id = $1 AND ledger_id = $2`, scheduleID, ledgerID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrScheduleNotFound
	}
	return nil
}

func (s *Service) ListSchedules(ctx context.Context, ledgerID uuid.UUID) ([]Schedule, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, ledger_id, created_by_user_id, name, description, cron_expr, timezone, status,
		       prompt_template, allowed_connection_ids, config_json, state_json,
		       last_cursor_at, last_run_at, next_run_at, created_at, updated_at
		FROM agent_schedules
		WHERE ledger_id = $1
		ORDER BY created_at DESC
	`, ledgerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Schedule, 0)
	for rows.Next() {
		sc, err := scanSchedule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sc)
	}
	return out, rows.Err()
}

func (s *Service) ListRuns(ctx context.Context, ledgerID, scheduleID uuid.UUID, limit int) ([]ScheduleRun, error) {
	if _, err := s.GetSchedule(ctx, ledgerID, scheduleID); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, schedule_id, status, cursor_from, cursor_to, summary,
		       tool_calls_count, entries_created, entries_staged, error_message, started_at, finished_at
		FROM agent_schedule_runs
		WHERE schedule_id = $1
		ORDER BY started_at DESC
		LIMIT $2
	`, scheduleID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ScheduleRun, 0)
	for rows.Next() {
		var r ScheduleRun
		if err := rows.Scan(
			&r.ID, &r.ScheduleID, &r.Status, &r.CursorFrom, &r.CursorTo, &r.Summary,
			&r.ToolCallsCount, &r.EntriesCreated, &r.EntriesStaged, &r.ErrorMessage, &r.StartedAt, &r.FinishedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// StartWorker runs the 30s background polling ticker until ctx is canceled.
func (s *Service) StartWorker(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = 30 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if _, err := s.PollOnce(ctx, time.Now().UTC()); err != nil && ctx.Err() == nil {
				log.Printf("scheduler poll error: %v", err)
			}
		}
	}
}

type claimedJob struct {
	schedule   Schedule
	ledgerName string
	runID      uuid.UUID
	cursorFrom time.Time
	cursorTo   time.Time
}

// PollOnce claims up to 5 due active schedules atomically via FOR UPDATE SKIP LOCKED and executes them.
func (s *Service) PollOnce(ctx context.Context, now time.Time) (int, error) {
	if s.runner == nil {
		return 0, errors.New("scheduler runner not configured")
	}
	nowUTC := now.UTC()

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)

	rows, err := tx.Query(ctx, `
		SELECT s.id, s.ledger_id, s.created_by_user_id, s.name, s.description, s.cron_expr, s.timezone, s.status,
		       s.prompt_template, s.allowed_connection_ids, s.config_json, s.state_json,
		       s.last_cursor_at, s.last_run_at, s.next_run_at, s.created_at, s.updated_at,
		       l.name
		FROM agent_schedules s
		JOIN ledgers l ON l.id = s.ledger_id
		WHERE s.status = 'active' AND s.next_run_at <= $1
		ORDER BY s.next_run_at ASC
		LIMIT 5
		FOR UPDATE OF s SKIP LOCKED
	`, nowUTC)
	if err != nil {
		return 0, err
	}

	type rawClaim struct {
		sc         Schedule
		ledgerName string
	}
	var rawClaims []rawClaim
	for rows.Next() {
		var sc Schedule
		var cfgBytes, stateBytes []byte
		var ledgerName string
		if err := rows.Scan(
			&sc.ID, &sc.LedgerID, &sc.CreatedByUserID, &sc.Name, &sc.Description, &sc.CronExpr, &sc.Timezone, &sc.Status,
			&sc.PromptTemplate, &sc.AllowedConnectionIDs, &cfgBytes, &stateBytes,
			&sc.LastCursorAt, &sc.LastRunAt, &sc.NextRunAt, &sc.CreatedAt, &sc.UpdatedAt,
			&ledgerName,
		); err != nil {
			rows.Close()
			return 0, err
		}
		sc.Config = map[string]any{}
		sc.State = map[string]any{}
		_ = json.Unmarshal(cfgBytes, &sc.Config)
		_ = json.Unmarshal(stateBytes, &sc.State)
		if sc.AllowedConnectionIDs == nil {
			sc.AllowedConnectionIDs = []uuid.UUID{}
		}
		rawClaims = append(rawClaims, rawClaim{sc: sc, ledgerName: ledgerName})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if len(rawClaims) == 0 {
		return 0, nil
	}

	jobs := make([]claimedJob, 0, len(rawClaims))
	for _, rc := range rawClaims {
		cursorFrom := nowUTC.Add(-24 * time.Hour)
		if rc.sc.LastCursorAt != nil {
			cursorFrom = rc.sc.LastCursorAt.UTC()
		}
		cursorTo := nowUTC

		nextRun, err := ComputeNextRun(rc.sc.CronExpr, rc.sc.Timezone, cursorTo)
		if err != nil {
			nextRun = cursorTo.Add(time.Hour)
		}
		// Advance next_run_at so overlapping polls do not re-claim, while keeping last_cursor_at untouched until success.
		if _, err := tx.Exec(ctx, `
			UPDATE agent_schedules SET next_run_at = $2, updated_at = NOW() WHERE id = $1
		`, rc.sc.ID, nextRun); err != nil {
			return 0, err
		}

		var runID uuid.UUID
		if err := tx.QueryRow(ctx, `
			INSERT INTO agent_schedule_runs (schedule_id, status, cursor_from, cursor_to, started_at)
			VALUES ($1, 'running', $2, $3, NOW())
			RETURNING id
		`, rc.sc.ID, cursorFrom, cursorTo).Scan(&runID); err != nil {
			return 0, err
		}
		jobs = append(jobs, claimedJob{
			schedule:   rc.sc,
			ledgerName: rc.ledgerName,
			runID:      runID,
			cursorFrom: cursorFrom,
			cursorTo:   cursorTo,
		})
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}

	for _, job := range jobs {
		prompt := RenderPrompt(job.schedule.PromptTemplate, job.ledgerName, job.cursorFrom, job.cursorTo, job.schedule.Timezone)
		runCtx, cancel := context.WithTimeout(ctx, RunTimeout)
		res, runErr := s.runner.RunScheduledTask(runCtx, RunRequest{
			Schedule:   job.schedule,
			RunID:      job.runID,
			LedgerName: job.ledgerName,
			CursorFrom: job.cursorFrom,
			CursorTo:   job.cursorTo,
			Prompt:     prompt,
		})
		cancel()

		if runErr != nil {
			// Failure: log error and preserve last_cursor_at so the next run retries the missed window.
			_, _ = s.pool.Exec(ctx, `
				UPDATE agent_schedules SET last_run_at = NOW(), updated_at = NOW() WHERE id = $1
			`, job.schedule.ID)
			_, _ = s.pool.Exec(ctx, `
				UPDATE agent_schedule_runs
				SET status = 'failed', error_message = $2, tool_calls_count = $3,
				    entries_created = $4, entries_staged = $5, finished_at = NOW()
				WHERE id = $1
			`, job.runID, runErr.Error(), res.ToolCallsCount, res.EntriesCreated, res.EntriesStaged)
			continue
		}

		// Success: advance last_cursor_at = cursorTo and persist updated state_json if provided.
		if res.UpdatedState != nil {
			stateBytes, _ := json.Marshal(res.UpdatedState)
			_, _ = s.pool.Exec(ctx, `
				UPDATE agent_schedules
				SET last_cursor_at = $2, last_run_at = NOW(), state_json = $3, updated_at = NOW()
				WHERE id = $1
			`, job.schedule.ID, job.cursorTo, stateBytes)
		} else {
			_, _ = s.pool.Exec(ctx, `
				UPDATE agent_schedules
				SET last_cursor_at = $2, last_run_at = NOW(), updated_at = NOW()
				WHERE id = $1
			`, job.schedule.ID, job.cursorTo)
		}
		_, _ = s.pool.Exec(ctx, `
			UPDATE agent_schedule_runs
			SET status = 'success', summary = $2, tool_calls_count = $3,
			    entries_created = $4, entries_staged = $5, finished_at = NOW()
			WHERE id = $1
		`, job.runID, res.Summary, res.ToolCallsCount, res.EntriesCreated, res.EntriesStaged)
	}

	return len(jobs), nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanSchedule(row rowScanner) (Schedule, error) {
	var sc Schedule
	var cfgBytes, stateBytes []byte
	err := row.Scan(
		&sc.ID, &sc.LedgerID, &sc.CreatedByUserID, &sc.Name, &sc.Description, &sc.CronExpr, &sc.Timezone, &sc.Status,
		&sc.PromptTemplate, &sc.AllowedConnectionIDs, &cfgBytes, &stateBytes,
		&sc.LastCursorAt, &sc.LastRunAt, &sc.NextRunAt, &sc.CreatedAt, &sc.UpdatedAt,
	)
	if err != nil {
		return Schedule{}, err
	}
	sc.Config = map[string]any{}
	sc.State = map[string]any{}
	if len(cfgBytes) > 0 {
		_ = json.Unmarshal(cfgBytes, &sc.Config)
	}
	if len(stateBytes) > 0 {
		_ = json.Unmarshal(stateBytes, &sc.State)
	}
	if sc.AllowedConnectionIDs == nil {
		sc.AllowedConnectionIDs = []uuid.UUID{}
	}
	return sc, nil
}
