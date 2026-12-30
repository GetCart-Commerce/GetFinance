package scheduler_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/auth"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/connectors"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/db"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/ledger"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/scheduler"
)

type mockRunner struct {
	fn func(ctx context.Context, req scheduler.RunRequest) (scheduler.RunResult, error)
}

func (m *mockRunner) RunScheduledTask(ctx context.Context, req scheduler.RunRequest) (scheduler.RunResult, error) {
	return m.fn(ctx, req)
}

func setupSchedulerDB(t *testing.T) (*pgxpool.Pool, *auth.Service, *ledger.Service) {
	t.Helper()
	ctx := context.Background()
	adminDSN := os.Getenv("TEST_DATABASE_URL")
	if adminDSN == "" {
		adminDSN = "postgres://getfinance:getfinance@localhost:5439/getfinance_test?sslmode=disable"
	}
	adminPool, err := db.Open(ctx, adminDSN)
	if err != nil {
		t.Fatalf("connect admin postgres: %v", err)
	}
	_, _ = adminPool.Exec(ctx, `CREATE DATABASE getfinance_test_scheduler`)
	adminPool.Close()

	pkgDSN := strings.Replace(adminDSN, "/getfinance_test", "/getfinance_test_scheduler", 1)
	pool, err := db.Open(ctx, pkgDSN)
	if err != nil {
		t.Fatalf("connect scheduler test postgres: %v", err)
	}
	t.Cleanup(pool.Close)

	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate failed: %v", err)
	}
	if _, err := pool.Exec(ctx, `TRUNCATE users CASCADE`); err != nil {
		t.Fatalf("truncate failed: %v", err)
	}

	authSvc, err := auth.NewService(pool, "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	return pool, authSvc, ledger.NewService(pool)
}

func TestCronAndPromptRendering(t *testing.T) {
	from := time.Date(2026, 12, 17, 1, 0, 0, 0, time.UTC) // 08:00 WIB
	next, err := scheduler.ComputeNextRun("0 9 * * *", "Asia/Jakarta", from)
	if err != nil {
		t.Fatal(err)
	}
	// 09:00 WIB == 02:00 UTC
	if next.Hour() != 2 || next.Day() != 17 {
		t.Fatalf("expected 02:00 UTC (09:00 WIB), got %s", next)
	}

	rendered := scheduler.RenderPrompt(
		"Scrape {{ledger_name}} from {{prev_run_at}} to {{current_time}}",
		"Personal",
		from,
		from.Add(time.Hour),
		"Asia/Jakarta",
	)
	if !strings.Contains(rendered, "Personal") || !strings.Contains(rendered, "+07:00") {
		t.Fatalf("unexpected rendered prompt: %s", rendered)
	}
}

func TestWatermarkPreservedOnFailureAndAdvancedOnSuccess(t *testing.T) {
	pool, authSvc, ledgerSvc := setupSchedulerDB(t)
	ctx := context.Background()

	user, _, err := authSvc.RegisterUser(ctx, "sched@example.com", "Sched User", "strongpass123", ledgerSvc.ProvisionPersonalLedger)
	if err != nil {
		t.Fatal(err)
	}
	ledgers, _ := ledgerSvc.ListUserLedgers(ctx, user.ID)
	lid := ledgers[0].ID

	connSvc := connectors.NewService(pool, authSvc, nil)
	svc := scheduler.NewService(pool, connSvc)

	sc, err := svc.CreateSchedule(ctx, lid, user.ID, scheduler.CreateScheduleInput{
		Name:           "Gmail Bank Sync",
		CronExpr:       "0 */6 * * *",
		Timezone:       "Asia/Jakarta",
		PromptTemplate: "Scrape emails {{prev_run_at}} -> {{current_time}}",
		Config:         map[string]any{"mode": "review_queue"},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Set an initial cursor & due next_run_at in the past
	initialCursor := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)
	dueTime := time.Date(2026, 12, 16, 6, 0, 0, 0, time.UTC)
	if _, err := pool.Exec(ctx, `UPDATE agent_schedules SET last_cursor_at = $2, next_run_at = $3 WHERE id = $1`, sc.ID, initialCursor, dueTime); err != nil {
		t.Fatal(err)
	}

	// 1. Failing run MUST preserve last_cursor_at = initialCursor
	var seenFrom, seenTo time.Time
	svc.SetRunner(&mockRunner{
		fn: func(_ context.Context, req scheduler.RunRequest) (scheduler.RunResult, error) {
			seenFrom = req.CursorFrom
			seenTo = req.CursorTo
			return scheduler.RunResult{ToolCallsCount: 2}, errors.New("gmail 429 temporary error")
		},
	})
	run1Time := time.Date(2026, 12, 16, 6, 1, 0, 0, time.UTC)
	n, err := svc.PollOnce(ctx, run1Time)
	if err != nil || n != 1 {
		t.Fatalf("expected 1 claimed run, got %d (%v)", n, err)
	}
	if !seenFrom.Equal(initialCursor) || !seenTo.Equal(run1Time) {
		t.Fatalf("unexpected window on run1: %s -> %s", seenFrom, seenTo)
	}
	afterFail, _ := svc.GetSchedule(ctx, lid, sc.ID)
	if afterFail.LastCursorAt == nil || !afterFail.LastCursorAt.Equal(initialCursor) {
		t.Fatalf("expected last_cursor_at preserved at %s after failure, got %v", initialCursor, afterFail.LastCursorAt)
	}

	// 2. Subsequent successful run retries starting from preserved initialCursor and advances cursor + state_json
	run2Time := time.Date(2026, 12, 16, 12, 5, 0, 0, time.UTC)
	svc.SetRunner(&mockRunner{
		fn: func(_ context.Context, req scheduler.RunRequest) (scheduler.RunResult, error) {
			seenFrom = req.CursorFrom
			seenTo = req.CursorTo
			return scheduler.RunResult{
				Summary:        "Staged 3 entries",
				ToolCallsCount: 5,
				EntriesStaged:  3,
				UpdatedState:   map[string]any{"last_uid": 999},
			}, nil
		},
	})
	n, err = svc.PollOnce(ctx, run2Time)
	if err != nil || n != 1 {
		t.Fatalf("expected 1 claimed run on retry, got %d (%v)", n, err)
	}
	if !seenFrom.Equal(initialCursor) || !seenTo.Equal(run2Time) {
		t.Fatalf("expected retried window %s -> %s, got %s -> %s", initialCursor, run2Time, seenFrom, seenTo)
	}
	afterSuccess, _ := svc.GetSchedule(ctx, lid, sc.ID)
	if afterSuccess.LastCursorAt == nil || !afterSuccess.LastCursorAt.Equal(run2Time) {
		t.Fatalf("expected last_cursor_at advanced to %s, got %v", run2Time, afterSuccess.LastCursorAt)
	}
	if afterSuccess.State["last_uid"] != float64(999) {
		t.Fatalf("expected state_json persisted, got %+v", afterSuccess.State)
	}
	runs, err := svc.ListRuns(ctx, lid, sc.ID, 10)
	if err != nil || len(runs) != 2 {
		t.Fatalf("expected 2 runs recorded, got %d (%v)", len(runs), err)
	}
	if runs[0].Status != "success" || runs[1].Status != "failed" {
		t.Fatalf("unexpected run statuses: latest=%s previous=%s", runs[0].Status, runs[1].Status)
	}
}

func TestConcurrentSkipLockedClaimsOnce(t *testing.T) {
	pool, authSvc, ledgerSvc := setupSchedulerDB(t)
	ctx := context.Background()

	user, _, err := authSvc.RegisterUser(ctx, "skiplock@example.com", "Lock User", "strongpass123", ledgerSvc.ProvisionPersonalLedger)
	if err != nil {
		t.Fatal(err)
	}
	ledgers, _ := ledgerSvc.ListUserLedgers(ctx, user.ID)
	lid := ledgers[0].ID

	svc1 := scheduler.NewService(pool, nil)
	svc2 := scheduler.NewService(pool, nil)

	sc, err := svc1.CreateSchedule(ctx, lid, user.ID, scheduler.CreateScheduleInput{
		Name:           "Concurrent Check",
		CronExpr:       "0 * * * *",
		PromptTemplate: "Check {{current_time}}",
	})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = pool.Exec(ctx, `UPDATE agent_schedules SET next_run_at = NOW() - INTERVAL '5 minutes' WHERE id = $1`, sc.ID)

	var execCount atomic.Int32
	runner := &mockRunner{
		fn: func(_ context.Context, _ scheduler.RunRequest) (scheduler.RunResult, error) {
			execCount.Add(1)
			time.Sleep(150 * time.Millisecond)
			return scheduler.RunResult{Summary: "ok"}, nil
		},
	}
	svc1.SetRunner(runner)
	svc2.SetRunner(runner)

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, _ = svc1.PollOnce(ctx, time.Now().UTC())
	}()
	go func() {
		defer wg.Done()
		_, _ = svc2.PollOnce(ctx, time.Now().UTC())
	}()
	wg.Wait()

	if execCount.Load() != 1 {
		t.Fatalf("expected FOR UPDATE SKIP LOCKED to execute schedule exactly once, got %d", execCount.Load())
	}
}
