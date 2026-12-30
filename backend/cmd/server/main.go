package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/GetCart-Commerce/GetFinance/backend/internal/advisor"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/agent"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/ai"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/auth"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/connectors"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/db"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/httpapi"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/ledger"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/scheduler"
)

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func main() {
	ctx := context.Background()
	databaseURL := envOr("DATABASE_URL", "postgres://getfinance:getfinance@localhost:5439/getfinance_test?sslmode=disable")
	port := envOr("PORT", "8080")

	pool, err := db.Open(ctx, databaseURL)
	if err != nil {
		log.Fatalf("database connection failed: %v", err)
	}
	defer pool.Close()

	if err := db.Migrate(ctx, pool); err != nil {
		log.Fatalf("database migration failed: %v", err)
	}

	authSvc, err := auth.NewService(pool, envOr("ENCRYPTION_KEY", ""))
	if err != nil {
		log.Fatalf("auth service init failed: %v", err)
	}
	googleClientID := os.Getenv("GOOGLE_CLIENT_ID")
	googleClientSecret := os.Getenv("GOOGLE_CLIENT_SECRET")

	ledgerSvc := ledger.NewService(pool)
	advisorSvc := advisor.NewService(pool, ledgerSvc)
	aiSvc := ai.NewService(pool, authSvc, ledgerSvc, advisorSvc)

	connReg := connectors.NewDefaultRegistry(connectors.RegistryConfig{
		GoogleClientID:     googleClientID,
		GoogleClientSecret: googleClientSecret,
	})
	connSvc := connectors.NewService(pool, authSvc, connReg)
	schedSvc := scheduler.NewService(pool, connSvc)
	agentSvc := agent.NewService(pool, ledgerSvc, aiSvc, connSvc, schedSvc)
	schedSvc.SetRunner(agentSvc)

	workerCtx, cancelWorker := context.WithCancel(context.Background())
	go schedSvc.StartWorker(workerCtx, 30*time.Second)

	srv := httpapi.NewServer(httpapi.Config{
		AppURL:             envOr("APP_URL", "http://localhost:"+port),
		StaticDir:          envOr("STATIC_DIR", ""),
		CookieSecure:       strings.EqualFold(envOr("COOKIE_SECURE", "false"), "true"),
		GoogleClientID:     googleClientID,
		GoogleClientSecret: googleClientSecret,
	}, pool, authSvc, ledgerSvc, advisorSvc, aiSvc, connSvc, agentSvc, schedSvc)

	httpServer := &http.Server{
		Addr:              ":" + port,
		Handler:           srv.Router(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("GetFinance API listening on :%s", port)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	cancelWorker()
	shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(shutCtx)
}
