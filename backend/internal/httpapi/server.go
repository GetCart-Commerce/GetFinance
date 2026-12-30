package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/advisor"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/agent"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/ai"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/auth"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/connectors"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/importer"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/ledger"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/scheduler"
)

type ctxKey string

const (
	ctxUser   ctxKey = "user"
	ctxAPIKey ctxKey = "api_key"
)

type Config struct {
	AppURL             string
	StaticDir          string
	CookieSecure       bool
	GoogleClientID     string
	GoogleClientSecret string
}

type Server struct {
	cfg         Config
	pool        *pgxpool.Pool
	authSvc     *auth.Service
	ledgerSvc   *ledger.Service
	advisorSvc  *advisor.Service
	aiSvc       *ai.Service
	connSvc     *connectors.Service
	agentSvc    *agent.Service
	schedSvc    *scheduler.Service
	authLimiter *auth.RateLimiter
	apiLimiter  *auth.RateLimiter
}

func NewServer(
	cfg Config,
	pool *pgxpool.Pool,
	authSvc *auth.Service,
	ledgerSvc *ledger.Service,
	advisorSvc *advisor.Service,
	aiSvc *ai.Service,
	connSvc *connectors.Service,
	agentSvc *agent.Service,
	schedSvc *scheduler.Service,
) *Server {
	return &Server{
		cfg:         cfg,
		pool:        pool,
		authSvc:     authSvc,
		ledgerSvc:   ledgerSvc,
		advisorSvc:  advisorSvc,
		aiSvc:       aiSvc,
		connSvc:     connSvc,
		agentSvc:    agentSvc,
		schedSvc:    schedSvc,
		authLimiter: auth.NewRateLimiter(30, time.Minute),
		apiLimiter:  auth.NewRateLimiter(300, time.Minute),
	}
}

func (s *Server) Router() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Compress(5))
	r.Use(s.securityHeaders)

	r.Get("/healthz", s.handleHealth)

	r.Route("/api/v1", func(api chi.Router) {
		api.Use(s.rateLimitMiddleware(s.apiLimiter))

		// Public auth endpoints
		api.Route("/auth", func(ar chi.Router) {
			ar.Use(s.rateLimitMiddleware(s.authLimiter))
			ar.Get("/providers", s.handleAuthProviders)
			ar.Post("/register", s.handleRegister)
			ar.Post("/login", s.handleLogin)
			ar.Post("/logout", s.handleLogout)
			ar.Get("/google/start", s.handleGoogleStart)
			ar.Get("/google/callback", s.handleGoogleCallback)
		})

		// Authenticated endpoints (Session Cookie OR Scoped Bearer API Key)
		api.Group(func(pr chi.Router) {
			pr.Use(s.requireAuth)
			pr.Use(s.csrfCheck)

			pr.Get("/auth/me", s.handleMe)

			// Ledgers (Personal + Family Wallets)
			pr.Get("/ledgers", s.handleListLedgers)
			pr.Post("/ledgers/transfer-to-family", s.handlePersonalToFamilyTransfer)

			pr.Route("/ledgers/{ledgerID}", func(lr chi.Router) {
				lr.Patch("/", s.handleUpdateLedger)
				lr.Get("/summary", s.handleLedgerSummary)
				lr.Get("/members", s.handleListMembers)
				lr.Post("/invites", s.handleCreateInvite)
				lr.Patch("/members/{memberUserID}", s.handleUpdateMemberRole)

				lr.Get("/accounts", s.handleListAccounts)
				lr.Post("/accounts", s.handleCreateAccount)
				lr.Put("/accounts/order", s.handleReorderAccounts)
				lr.Patch("/accounts/{accountID}", s.handleUpdateAccount)
				lr.Post("/accounts/{accountID}/reconcile", s.handleReconcileAccount)
				lr.Post("/accounts/{accountID}/archive", s.handleArchiveAccount)

				lr.Get("/instruments", s.handleListInstruments)
				lr.Post("/instruments", s.handleUpsertInstrument)
				lr.Get("/holdings", s.handleListHoldings)
				lr.Post("/prices", s.handleSetPrice)

				lr.Get("/entries", s.handleListEntries)
				lr.Post("/entries", s.handleRecordAction)
				lr.Patch("/entries/{entryID}", s.handleUpdateEntry)
				lr.Delete("/entries/{entryID}", s.handleDeleteEntry)

				lr.Post("/advisor/check", s.handleAffordabilityCheck)
				lr.Post("/advisor/ask", s.handleAskAdvisor)

				lr.Get("/goals", s.handleGoalsOverview)
				lr.Post("/goals", s.handleUpsertGoal)
				lr.Delete("/goals/{goalID}", s.handleDeleteGoal)
				lr.Put("/planner", s.handleUpdatePlanner)

				lr.Post("/imports/preview", s.handleImportPreview)
				lr.Post("/imports/commit", s.handleImportCommit)
				lr.Get("/imports", s.handleImportHistory)

				// Multi-tenant Connectors
				lr.Get("/connectors/catalog", s.handleConnectorsCatalog)
				lr.Get("/connections", s.handleListConnections)
				lr.Post("/connections", s.handleCreateConnection)
				lr.Post("/connections/{connID}/test", s.handleTestConnection)
				lr.Delete("/connections/{connID}", s.handleDeleteConnection)

				// In-App AI Agent & Review Queue
				lr.Get("/agent/conversations", s.handleListAgentConversations)
				lr.Get("/agent/conversations/{convID}", s.handleGetAgentConversation)
				lr.Delete("/agent/conversations/{convID}", s.handleDeleteAgentConversation)
				lr.Post("/agent/chat", s.handleAgentChat)
				lr.Get("/agent/staged", s.handleListStagedEntries)
				lr.Post("/agent/staged/{stagedID}/approve", s.handleApproveStagedEntry)
				lr.Post("/agent/staged/approve-all", s.handleApproveAllStagedEntries)
				lr.Post("/agent/staged/{stagedID}/reject", s.handleRejectStagedEntry)

				// AI-Only Scheduler (Humans: Read, Stop/Pause, Delete ONLY; NO create/edit endpoints)
				lr.Get("/schedules", s.handleListSchedules)
				lr.Get("/schedules/{scheduleID}/runs", s.handleListScheduleRuns)
				lr.Post("/schedules/{scheduleID}/stop", s.handleStopSchedule)
				lr.Delete("/schedules/{scheduleID}", s.handleDeleteSchedule)
			})

			pr.Post("/ai/parse-entry", s.handleParseNaturalEntry)

			// Session-only administrative endpoints (never callable with scoped API keys)
			pr.Group(func(sr chi.Router) {
				sr.Use(s.requireSessionOnly)
				sr.Get("/connectors/oauth/{provider}/callback", s.handleConnectorOAuthCallback)
				sr.Post("/ledgers/family", s.handleCreateFamilyWallet)
				sr.Post("/ledgers/invites/accept", s.handleAcceptInvite)

				// Outbound BYOK AI Settings
				sr.Get("/ai/config", s.handleGetAIConfig)
				sr.Put("/ai/config", s.handleSaveAIConfig)
				sr.Delete("/ai/config", s.handleDeleteAIConfig)

				// Inbound Scoped API Keys for MCP & External Bots
				sr.Get("/api-keys", s.handleListAPIKeys)
				sr.Post("/api-keys", s.handleCreateAPIKey)
				sr.Delete("/api-keys/{keyID}", s.handleRevokeAPIKey)
			})
		})
	})

	// Built-in Inbound MCP JSON-RPC 2.0 Endpoint
	r.Group(func(mr chi.Router) {
		mr.Use(s.rateLimitMiddleware(s.apiLimiter))
		mr.Use(s.requireAuth)
		mr.Use(s.csrfCheck)
		mr.Post("/mcp", s.handleMCP)
	})

	// Static PWA Hosting + SPA Fallback
	if s.cfg.StaticDir != "" {
		r.NotFound(s.serveSPA)
	}
	return r
}

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		if s.cfg.CookieSecure {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) rateLimitMiddleware(lim *auth.RateLimiter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip, _, err := net.SplitHostPort(r.RemoteAddr)
			if err != nil {
				ip = r.RemoteAddr
			}
			if !lim.Allow(ip) {
				writeError(w, http.StatusTooManyRequests, "rate limit exceeded")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func (s *Server) csrfCheck(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
			next.ServeHTTP(w, r)
			return
		}
		// API key requests are not vulnerable to browser cookie CSRF
		if r.Context().Value(ctxAPIKey) != nil {
			next.ServeHTTP(w, r)
			return
		}
		if strings.EqualFold(r.Header.Get("Sec-Fetch-Site"), "cross-site") {
			writeError(w, http.StatusForbidden, "cross-site request rejected")
			return
		}
		source := r.Header.Get("Origin")
		if source == "" {
			source = r.Header.Get("Referer")
		}
		if source != "" {
			got, err2 := url.Parse(source)
			if err2 == nil && got.Host != "" {
				sameHost := r.Host != "" && strings.EqualFold(r.Host, got.Host)
				matchesAppURL := false
				if s.cfg.AppURL != "" {
					if allowed, err1 := url.Parse(s.cfg.AppURL); err1 == nil && allowed.Host != "" {
						matchesAppURL = strings.EqualFold(allowed.Host, got.Host)
					}
				}
				if !sameHost && !matchesAppURL && (s.cfg.AppURL != "" || r.Host != "") {
					writeError(w, http.StatusForbidden, "invalid origin")
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHdr := r.Header.Get("Authorization")
		if strings.HasPrefix(authHdr, "Bearer ") {
			rawKey := strings.TrimSpace(strings.TrimPrefix(authHdr, "Bearer "))
			u, ak, err := s.authSvc.ValidateAPIKey(r.Context(), rawKey)
			if err != nil {
				writeError(w, http.StatusUnauthorized, "invalid api key")
				return
			}
			ctx := context.WithValue(r.Context(), ctxUser, u)
			ctx = context.WithValue(ctx, ctxAPIKey, ak)
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}

		c, err := r.Cookie(auth.SessionCookieName)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "authentication required")
			return
		}
		u, err := s.authSvc.ValidateSession(r.Context(), c.Value)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "session expired")
			return
		}
		ctx := context.WithValue(r.Context(), ctxUser, u)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *Server) requireSessionOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if currentAPIKey(r) != nil {
			writeError(w, http.StatusForbidden, "this endpoint requires an interactive session")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func currentUser(r *http.Request) auth.User {
	return r.Context().Value(ctxUser).(auth.User)
}

func currentAPIKey(r *http.Request) *auth.APIKeyContext {
	v := r.Context().Value(ctxAPIKey)
	if v == nil {
		return nil
	}
	return v.(*auth.APIKeyContext)
}

func filterLedgersForAPIKey(ledgers []ledger.Ledger, ak *auth.APIKeyContext) []ledger.Ledger {
	if ak == nil {
		return ledgers
	}
	out := make([]ledger.Ledger, 0, len(ledgers))
	for _, l := range ledgers {
		if ak.AllowsLedger(l.ID) {
			out = append(out, l)
		}
	}
	return out
}

func (s *Server) authorizeLedger(w http.ResponseWriter, r *http.Request, minRole, apiScope string) (uuid.UUID, bool) {
	lid, err := uuid.Parse(chi.URLParam(r, "ledgerID"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid ledger_id")
		return uuid.Nil, false
	}
	if ak := currentAPIKey(r); ak != nil {
		if !ak.HasScope(apiScope) || !ak.AllowsLedger(lid) {
			writeError(w, http.StatusForbidden, "api key lacks scope or ledger access")
			return uuid.Nil, false
		}
	}
	u := currentUser(r)
	if _, err := s.ledgerSvc.RequireRole(r.Context(), lid, u.ID, minRole); err != nil {
		writeError(w, http.StatusForbidden, "access denied for ledger")
		return uuid.Nil, false
	}
	return lid, true
}

func (s *Server) setSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     auth.SessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   s.cfg.CookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(auth.SessionTTL.Seconds()),
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if err := s.pool.Ping(r.Context()); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "db_unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "app": "GetFinance"})
}

func (s *Server) handleAuthProviders(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"email_password": true,
		"google_oauth":   s.cfg.GoogleClientID != "" && s.cfg.GoogleClientSecret != "",
	})
}

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Name     string `json:"name"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	u, token, err := s.authSvc.RegisterUser(r.Context(), in.Email, in.Name, in.Password, s.ledgerSvc.ProvisionPersonalLedger)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, auth.ErrEmailExists) {
			status = http.StatusConflict
		}
		writeError(w, status, err.Error())
		return
	}
	s.setSessionCookie(w, token)
	ledgers, _ := s.ledgerSvc.ListUserLedgers(r.Context(), u.ID)
	writeJSON(w, http.StatusCreated, map[string]any{"user": u, "ledgers": ledgers})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	u, token, err := s.authSvc.LoginUser(r.Context(), in.Email, in.Password)
	if err != nil {
		writeError(w, http.StatusUnauthorized, err.Error())
		return
	}
	s.setSessionCookie(w, token)
	ledgers, _ := s.ledgerSvc.ListUserLedgers(r.Context(), u.ID)
	writeJSON(w, http.StatusOK, map[string]any{"user": u, "ledgers": ledgers})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(auth.SessionCookieName); err == nil {
		_ = s.authSvc.LogoutSession(r.Context(), c.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: auth.SessionCookieName, Value: "", Path: "/", HttpOnly: true, MaxAge: -1})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleGoogleStart(w http.ResponseWriter, r *http.Request) {
	if s.cfg.GoogleClientID == "" || s.cfg.GoogleClientSecret == "" {
		writeError(w, http.StatusNotImplemented, "Google OAuth is not configured on this server")
		return
	}
	state, err := auth.RandomToken(16)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to generate state")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "gf_oauth_state", Value: state, Path: "/", HttpOnly: true, Secure: s.cfg.CookieSecure, SameSite: http.SameSiteLaxMode, MaxAge: 600})
	redirectURI := strings.TrimRight(s.cfg.AppURL, "/") + "/api/v1/auth/google/callback"
	q := url.Values{
		"client_id":     {s.cfg.GoogleClientID},
		"redirect_uri":  {redirectURI},
		"response_type": {"code"},
		"scope":         {"openid email profile"},
		"state":         {state},
	}
	http.Redirect(w, r, "https://accounts.google.com/o/oauth2/v2/auth?"+q.Encode(), http.StatusFound)
}

func (s *Server) handleGoogleCallback(w http.ResponseWriter, r *http.Request) {
	if s.cfg.GoogleClientID == "" || s.cfg.GoogleClientSecret == "" {
		writeError(w, http.StatusNotImplemented, "Google OAuth is not configured")
		return
	}
	stCookie, err := r.Cookie("gf_oauth_state")
	if err != nil || stCookie.Value != r.URL.Query().Get("state") {
		writeError(w, http.StatusBadRequest, "invalid oauth state")
		return
	}
	code := r.URL.Query().Get("code")
	redirectURI := strings.TrimRight(s.cfg.AppURL, "/") + "/api/v1/auth/google/callback"

	resp, err := http.PostForm("https://oauth2.googleapis.com/token", url.Values{
		"code":          {code},
		"client_id":     {s.cfg.GoogleClientID},
		"client_secret": {s.cfg.GoogleClientSecret},
		"redirect_uri":  {redirectURI},
		"grant_type":    {"authorization_code"},
	})
	if err != nil {
		writeError(w, http.StatusBadGateway, "google token exchange failed")
		return
	}
	defer resp.Body.Close()
	var tok struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&tok); err != nil || tok.AccessToken == "" {
		writeError(w, http.StatusBadGateway, "invalid google token response")
		return
	}
	req, _ := http.NewRequestWithContext(r.Context(), http.MethodGet, "https://www.googleapis.com/oauth2/v3/userinfo", nil)
	req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	uResp, err := http.DefaultClient.Do(req)
	if err != nil {
		writeError(w, http.StatusBadGateway, "google userinfo failed")
		return
	}
	defer uResp.Body.Close()
	var info struct {
		Sub   string `json:"sub"`
		Email string `json:"email"`
		Name  string `json:"name"`
	}
	if err := json.NewDecoder(uResp.Body).Decode(&info); err != nil || info.Email == "" {
		writeError(w, http.StatusBadGateway, "invalid google userinfo")
		return
	}
	_, sessionToken, err := s.authSvc.UpsertGoogleUser(r.Context(), info.Sub, info.Email, info.Name, s.ledgerSvc.ProvisionPersonalLedger)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.setSessionCookie(w, sessionToken)
	http.Redirect(w, r, "/", http.StatusFound)
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	ledgers, err := s.ledgerSvc.ListUserLedgers(r.Context(), u.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	ledgers = filterLedgersForAPIKey(ledgers, currentAPIKey(r))
	resp := map[string]any{"user": u, "ledgers": ledgers}

	if r.URL.Query().Get("include_home") == "1" && len(ledgers) > 0 {
		targetID := ledgers[0].ID
		if reqID := r.URL.Query().Get("ledger_id"); reqID != "" {
			if parsed, err := uuid.Parse(reqID); err == nil {
				for _, l := range ledgers {
					if l.ID == parsed {
						targetID = parsed
						break
					}
				}
			}
		}
		month := r.URL.Query().Get("month")
		if sum, err := s.ledgerSvc.GetSummary(r.Context(), targetID, u.ID, month); err == nil {
			resp["summary"] = sum
		}
		if entries, err := s.ledgerSvc.ListJournalEntries(r.Context(), targetID, month, "", "", nil, nil, 50); err == nil {
			resp["entries"] = entries
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleListLedgers(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	ledgers, err := s.ledgerSvc.ListUserLedgers(r.Context(), u.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	ledgers = filterLedgersForAPIKey(ledgers, currentAPIKey(r))
	writeJSON(w, http.StatusOK, map[string]any{"ledgers": ledgers})
}

func (s *Server) handleCreateFamilyWallet(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name                   string `json:"name"`
		BaseCurrency           string `json:"base_currency"`
		WeeklyAllowanceMinor   int64  `json:"weekly_allowance_minor"`
		MonthlyExpenseCapMinor int64  `json:"monthly_expense_cap_minor"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	l, err := s.ledgerSvc.CreateFamilyWallet(r.Context(), currentUser(r).ID, in.Name, in.BaseCurrency, in.WeeklyAllowanceMinor, in.MonthlyExpenseCapMinor)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, l)
}

func (s *Server) handleUpdateLedger(w http.ResponseWriter, r *http.Request) {
	lid, ok := s.authorizeLedger(w, r, "owner", "write")
	if !ok {
		return
	}
	var in struct {
		Name                   string       `json:"name"`
		WeeklyAllowanceMinor   int64        `json:"weekly_allowance_minor"`
		MonthlyExpenseCapMinor int64        `json:"monthly_expense_cap_minor"`
		WeeklyCategoryIDs      *[]uuid.UUID `json:"weekly_category_ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	l, err := s.ledgerSvc.UpdateLedgerCaps(r.Context(), lid, in.WeeklyAllowanceMinor, in.MonthlyExpenseCapMinor, in.Name, in.WeeklyCategoryIDs)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, l)
}

func (s *Server) handleCreateInvite(w http.ResponseWriter, r *http.Request) {
	lid, ok := s.authorizeLedger(w, r, "owner", "write")
	if !ok {
		return
	}
	var in struct {
		Role         string `json:"role"`
		InvitedEmail string `json:"invited_email"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if in.Role == "" {
		in.Role = "editor"
	}
	tok, err := s.ledgerSvc.CreateInvite(r.Context(), lid, currentUser(r).ID, in.Role, in.InvitedEmail)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	inviteURL := strings.TrimRight(s.cfg.AppURL, "/") + "/?invite=" + tok
	writeJSON(w, http.StatusCreated, map[string]string{"token": tok, "invite_url": inviteURL, "role": in.Role})
}

func (s *Server) handleAcceptInvite(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Token == "" {
		writeError(w, http.StatusBadRequest, "token is required")
		return
	}
	l, err := s.ledgerSvc.AcceptInvite(r.Context(), currentUser(r).ID, in.Token)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, l)
}

func (s *Server) handleListMembers(w http.ResponseWriter, r *http.Request) {
	lid, ok := s.authorizeLedger(w, r, "viewer", "read")
	if !ok {
		return
	}
	members, err := s.ledgerSvc.ListMembers(r.Context(), lid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"members": members})
}

func (s *Server) handleUpdateMemberRole(w http.ResponseWriter, r *http.Request) {
	lid, ok := s.authorizeLedger(w, r, "owner", "write")
	if !ok {
		return
	}
	targetID, err := uuid.Parse(chi.URLParam(r, "memberUserID"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid member user id")
		return
	}
	var in struct {
		Role string `json:"role"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if err := s.ledgerSvc.UpdateMemberRole(r.Context(), lid, targetID, in.Role); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handlePersonalToFamilyTransfer(w http.ResponseWriter, r *http.Request) {
	var in struct {
		PersonalLedgerID       uuid.UUID `json:"personal_ledger_id"`
		PersonalAssetAccountID uuid.UUID `json:"personal_asset_account_id"`
		FamilyLedgerID         uuid.UUID `json:"family_ledger_id"`
		FamilyAssetAccountID   uuid.UUID `json:"family_asset_account_id"`
		AmountMinor            int64     `json:"amount_minor"`
		TxDate                 string    `json:"tx_date"`
		Description            string    `json:"description"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if ak := currentAPIKey(r); ak != nil {
		if !ak.HasScope("write") || !ak.AllowsLedger(in.PersonalLedgerID) || !ak.AllowsLedger(in.FamilyLedgerID) {
			writeError(w, http.StatusForbidden, "api key lacks write scope or ledger access")
			return
		}
	}
	pe, fe, err := s.ledgerSvc.TransferPersonalToFamily(
		r.Context(), currentUser(r).ID, in.PersonalLedgerID, in.PersonalAssetAccountID,
		in.FamilyLedgerID, in.FamilyAssetAccountID, in.AmountMinor, in.TxDate, in.Description,
	)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, ledger.ErrForbidden) {
			status = http.StatusForbidden
		}
		writeError(w, status, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"personal_entry": pe, "family_entry": fe})
}

func (s *Server) handleLedgerSummary(w http.ResponseWriter, r *http.Request) {
	lid, ok := s.authorizeLedger(w, r, "viewer", "read")
	if !ok {
		return
	}
	sum, err := s.ledgerSvc.GetSummary(r.Context(), lid, currentUser(r).ID, r.URL.Query().Get("month"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, sum)
}

func (s *Server) handleListAccounts(w http.ResponseWriter, r *http.Request) {
	lid, ok := s.authorizeLedger(w, r, "viewer", "read")
	if !ok {
		return
	}
	accts, err := s.ledgerSvc.ListAccounts(r.Context(), lid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"accounts": accts})
}

func (s *Server) handleCreateAccount(w http.ResponseWriter, r *http.Request) {
	lid, ok := s.authorizeLedger(w, r, "editor", "write")
	if !ok {
		return
	}
	var in struct {
		Name                     string `json:"name"`
		AccountType              string `json:"account_type"`
		Subtype                  string `json:"subtype"`
		Currency                 string `json:"currency"`
		MonthlyBudgetMinor       int64  `json:"monthly_budget_minor"`
		IncludeInWeeklyAllowance *bool  `json:"include_in_weekly_allowance"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	a, err := s.ledgerSvc.CreateAccount(r.Context(), lid, in.Name, in.AccountType, in.Subtype, in.Currency, in.MonthlyBudgetMinor, in.IncludeInWeeklyAllowance)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, a)
}

func (s *Server) handleListEntries(w http.ResponseWriter, r *http.Request) {
	lid, ok := s.authorizeLedger(w, r, "viewer", "read")
	if !ok {
		return
	}
	q := r.URL.Query()
	var acctFilter *uuid.UUID
	if rawAcct := q.Get("account_id"); rawAcct != "" {
		parsed, err := uuid.Parse(rawAcct)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid account_id")
			return
		}
		acctFilter = &parsed
	}
	var goalFilter *uuid.UUID
	if rawGoal := q.Get("goal_id"); rawGoal != "" {
		parsed, err := uuid.Parse(rawGoal)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid goal_id")
			return
		}
		goalFilter = &parsed
	}
	entries, err := s.ledgerSvc.ListJournalEntries(r.Context(), lid, q.Get("month"), q.Get("action"), q.Get("q"), acctFilter, goalFilter, 500)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": entries})
}

func (s *Server) handleRecordAction(w http.ResponseWriter, r *http.Request) {
	lid, ok := s.authorizeLedger(w, r, "editor", "write")
	if !ok {
		return
	}
	var in ledger.RecordActionInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	entry, err := s.ledgerSvc.RecordAction(r.Context(), lid, currentUser(r).ID, in)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, entry)
}

func (s *Server) handleAffordabilityCheck(w http.ResponseWriter, r *http.Request) {
	lid, ok := s.authorizeLedger(w, r, "viewer", "read")
	if !ok {
		return
	}
	var req advisor.CheckRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	res, err := s.advisorSvc.CheckAffordability(r.Context(), lid, currentUser(r).ID, r.URL.Query().Get("month"), req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleAskAdvisor(w http.ResponseWriter, r *http.Request) {
	lid, ok := s.authorizeLedger(w, r, "viewer", "read")
	if !ok {
		return
	}
	var req advisor.CheckRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	check, err := s.advisorSvc.CheckAffordability(r.Context(), lid, currentUser(r).ID, r.URL.Query().Get("month"), req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	advice, usedAI := s.aiSvc.AdviseOnCheck(r.Context(), currentUser(r).ID, check, req.ItemName)
	writeJSON(w, http.StatusOK, map[string]any{"check": check, "advice": advice, "used_ai": usedAI})
}

func (s *Server) handleGoalsOverview(w http.ResponseWriter, r *http.Request) {
	lid, ok := s.authorizeLedger(w, r, "viewer", "read")
	if !ok {
		return
	}
	ov, err := s.advisorSvc.GetGoalsOverview(r.Context(), lid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, ov)
}

func (s *Server) handleUpsertGoal(w http.ResponseWriter, r *http.Request) {
	lid, ok := s.authorizeLedger(w, r, "editor", "write")
	if !ok {
		return
	}
	var g advisor.Goal
	if err := json.NewDecoder(r.Body).Decode(&g); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	saved, err := s.advisorSvc.UpsertGoal(r.Context(), lid, g)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteGoal(w http.ResponseWriter, r *http.Request) {
	lid, ok := s.authorizeLedger(w, r, "editor", "write")
	if !ok {
		return
	}
	gid, err := uuid.Parse(chi.URLParam(r, "goalID"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid goal_id")
		return
	}
	if err := s.advisorSvc.DeleteGoal(r.Context(), lid, gid); err != nil {
		if errors.Is(err, ledger.ErrNotFound) {
			writeError(w, http.StatusNotFound, "goal not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func (s *Server) handleUpdatePlanner(w http.ResponseWriter, r *http.Request) {
	lid, ok := s.authorizeLedger(w, r, "editor", "write")
	if !ok {
		return
	}
	var p advisor.PlannerProfile
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	p.LedgerID = lid
	saved, err := s.advisorSvc.UpdatePlannerProfile(r.Context(), p)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleImportPreview(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.authorizeLedger(w, r, "editor", "write"); !ok {
		return
	}
	if err := r.ParseMultipartForm(20 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "multipart form upload required (max 20MB)")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "file field is required")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil {
		writeError(w, http.StatusBadRequest, "failed to read file")
		return
	}

	name := header.Filename
	lower := strings.ToLower(name)
	if strings.HasSuffix(lower, ".csv") {
		acctName := r.FormValue("account_name")
		if acctName == "" {
			acctName = "Bank Checking"
		}
		stmt, err := importer.ParseCSV(name, acctName, r.FormValue("currency"), strings.NewReader(string(data)))
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"statements": []importer.ParsedStatement{stmt}})
		return
	}

	stmts, err := importer.ParsePDFBytes(name, data)
	if err != nil {
		// Optional BYOK AI fallback for unsupported bank PDF formats
		if r.FormValue("use_ai_fallback") == "true" {
			tmp, _ := os.CreateTemp("", "gf-fb-*.pdf")
			if tmp != nil {
				_, _ = tmp.Write(data)
				_ = tmp.Close()
				pages, pErr := importer.ExtractPDFTextPages(tmp.Name())
				_ = os.Remove(tmp.Name())
				if pErr == nil {
					if fbStmt, fErr := s.aiSvc.FallbackParseStatement(r.Context(), currentUser(r).ID, name, strings.Join(pages, "\n")); fErr == nil {
						writeJSON(w, http.StatusOK, map[string]any{"statements": []importer.ParsedStatement{fbStmt}})
						return
					}
				}
			}
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"statements": stmts})
}

func (s *Server) handleImportCommit(w http.ResponseWriter, r *http.Request) {
	lid, ok := s.authorizeLedger(w, r, "editor", "write")
	if !ok {
		return
	}
	var in struct {
		Statements []importer.ParsedStatement `json:"statements"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || len(in.Statements) == 0 {
		writeError(w, http.StatusBadRequest, "statements array is required")
		return
	}
	res, err := importer.CommitStatements(r.Context(), s.pool, s.ledgerSvc, lid, currentUser(r).ID, in.Statements)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

func (s *Server) handleImportHistory(w http.ResponseWriter, r *http.Request) {
	lid, ok := s.authorizeLedger(w, r, "viewer", "read")
	if !ok {
		return
	}
	rows, err := s.pool.Query(r.Context(), `
		SELECT id, file_name, bank_format, account_label, sub_account, period, currency,
		       opening_minor, total_credit_minor, total_debit_minor, closing_minor, residual_minor,
		       economic_count, excluded_count, imported_at
		FROM statement_imports
		WHERE ledger_id = $1
		ORDER BY imported_at DESC
		LIMIT 50
	`, lid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	type item struct {
		ID               uuid.UUID `json:"id"`
		FileName         string    `json:"file_name"`
		BankFormat       string    `json:"bank_format"`
		AccountLabel     string    `json:"account_label"`
		SubAccount       string    `json:"sub_account"`
		Period           string    `json:"period"`
		Currency         string    `json:"currency"`
		OpeningMinor     int64     `json:"opening_minor"`
		TotalCreditMinor int64     `json:"total_credit_minor"`
		TotalDebitMinor  int64     `json:"total_debit_minor"`
		ClosingMinor     int64     `json:"closing_minor"`
		ResidualMinor    int64     `json:"residual_minor"`
		EconomicCount    int       `json:"economic_count"`
		ExcludedCount    int       `json:"excluded_count"`
		ImportedAt       time.Time `json:"imported_at"`
	}
	out := make([]item, 0)
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.ID, &it.FileName, &it.BankFormat, &it.AccountLabel, &it.SubAccount, &it.Period, &it.Currency,
			&it.OpeningMinor, &it.TotalCreditMinor, &it.TotalDebitMinor, &it.ClosingMinor, &it.ResidualMinor,
			&it.EconomicCount, &it.ExcludedCount, &it.ImportedAt); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		out = append(out, it)
	}
	writeJSON(w, http.StatusOK, map[string]any{"imports": out})
}

func (s *Server) handleGetAIConfig(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.aiSvc.GetConfig(r.Context(), currentUser(r).ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"config": cfg})
}

func (s *Server) handleSaveAIConfig(w http.ResponseWriter, r *http.Request) {
	var in ai.SaveConfigInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	cfg, err := s.aiSvc.SaveConfig(r.Context(), currentUser(r).ID, in)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"config": cfg})
}

func (s *Server) handleDeleteAIConfig(w http.ResponseWriter, r *http.Request) {
	if err := s.aiSvc.DeleteConfig(r.Context(), currentUser(r).ID); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleParseNaturalEntry(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Text string `json:"text"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || strings.TrimSpace(in.Text) == "" {
		writeError(w, http.StatusBadRequest, "text is required")
		return
	}
	draft := s.aiSvc.ParseNaturalEntry(r.Context(), currentUser(r).ID, in.Text)
	writeJSON(w, http.StatusOK, draft)
}

func (s *Server) handleCreateAPIKey(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name             string      `json:"name"`
		Scopes           []string    `json:"scopes"`
		AllowedLedgerIDs []uuid.UUID `json:"allowed_ledger_ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if strings.TrimSpace(in.Name) == "" {
		in.Name = "External AI Agent"
	}
	if len(in.Scopes) == 0 {
		in.Scopes = []string{"read", "write"}
	}
	if in.AllowedLedgerIDs == nil {
		in.AllowedLedgerIDs = []uuid.UUID{}
	}
	randPart, err := auth.RandomToken(24)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to generate api key")
		return
	}
	rawKey := auth.APIKeyPrefix + randPart
	prefix := rawKey[:14]

	var id uuid.UUID
	err = s.pool.QueryRow(r.Context(), `
		INSERT INTO api_keys (user_id, name, key_prefix, key_hash, scopes, allowed_ledger_ids)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id
	`, currentUser(r).ID, strings.TrimSpace(in.Name), prefix, auth.HashToken(rawKey), in.Scopes, in.AllowedLedgerIDs).Scan(&id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":                 id,
		"name":               strings.TrimSpace(in.Name),
		"api_key":            rawKey, // shown once
		"key_prefix":         prefix,
		"scopes":             in.Scopes,
		"allowed_ledger_ids": in.AllowedLedgerIDs,
	})
}

func (s *Server) handleListAPIKeys(w http.ResponseWriter, r *http.Request) {
	rows, err := s.pool.Query(r.Context(), `
		SELECT id, name, key_prefix, scopes, allowed_ledger_ids, last_used_at, created_at
		FROM api_keys
		WHERE user_id = $1 AND revoked_at IS NULL
		ORDER BY created_at DESC
	`, currentUser(r).ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	type item struct {
		ID               uuid.UUID   `json:"id"`
		Name             string      `json:"name"`
		KeyPrefix        string      `json:"key_prefix"`
		Scopes           []string    `json:"scopes"`
		AllowedLedgerIDs []uuid.UUID `json:"allowed_ledger_ids"`
		LastUsedAt       *time.Time  `json:"last_used_at,omitempty"`
		CreatedAt        time.Time   `json:"created_at"`
	}
	out := make([]item, 0)
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.ID, &it.Name, &it.KeyPrefix, &it.Scopes, &it.AllowedLedgerIDs, &it.LastUsedAt, &it.CreatedAt); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		out = append(out, it)
	}
	writeJSON(w, http.StatusOK, map[string]any{"api_keys": out})
}

func (s *Server) handleRevokeAPIKey(w http.ResponseWriter, r *http.Request) {
	keyID, err := uuid.Parse(chi.URLParam(r, "keyID"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid key id")
		return
	}
	_, err = s.pool.Exec(r.Context(), `UPDATE api_keys SET revoked_at = NOW() WHERE id = $1 AND user_id = $2`, keyID, currentUser(r).ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleMCP(w http.ResponseWriter, r *http.Request) {
	var req ai.MCPRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, ai.MCPResponse{JSONRPC: "2.0", Error: map[string]any{"code": -32700, "message": "parse error"}})
		return
	}
	if strings.HasPrefix(req.Method, "notifications/") && req.ID == nil {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	resp := s.aiSvc.HandleMCP(r.Context(), currentUser(r), currentAPIKey(r), req)
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) serveSPA(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		writeError(w, http.StatusNotFound, "endpoint not found")
		return
	}
	clean := filepath.Clean(r.URL.Path)
	fullPath := filepath.Join(s.cfg.StaticDir, clean)
	if info, err := os.Stat(fullPath); err == nil && !info.IsDir() {
		switch {
		case strings.HasPrefix(r.URL.Path, "/assets/"):
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		case strings.HasSuffix(r.URL.Path, ".png") || strings.HasSuffix(r.URL.Path, ".svg") || strings.HasSuffix(r.URL.Path, ".ico"):
			w.Header().Set("Cache-Control", "public, max-age=604800")
		default:
			w.Header().Set("Cache-Control", "no-cache")
		}
		http.ServeFile(w, r, fullPath)
		return
	}
	indexPath := filepath.Join(s.cfg.StaticDir, "index.html")
	if _, err := os.Stat(indexPath); err != nil {
		writeError(w, http.StatusNotFound, fmt.Sprintf("frontend build not found at %s", s.cfg.StaticDir))
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFile(w, r, indexPath)
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (s *Server) handleListInstruments(w http.ResponseWriter, r *http.Request) {
	lid, ok := s.authorizeLedger(w, r, "viewer", "read")
	if !ok {
		return
	}
	items, err := s.ledgerSvc.ListInstruments(r.Context(), lid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"instruments": items})
}

func (s *Server) handleUpsertInstrument(w http.ResponseWriter, r *http.Request) {
	lid, ok := s.authorizeLedger(w, r, "editor", "write")
	if !ok {
		return
	}
	var in ledger.Instrument
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	saved, err := s.ledgerSvc.UpsertInstrument(r.Context(), lid, in)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleListHoldings(w http.ResponseWriter, r *http.Request) {
	lid, ok := s.authorizeLedger(w, r, "viewer", "read")
	if !ok {
		return
	}
	items, err := s.ledgerSvc.ListHoldings(r.Context(), lid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"holdings": items})
}

// handleSetPrice stores a manual Rp price per display unit and revalues the holdings.
func (s *Server) handleSetPrice(w http.ResponseWriter, r *http.Request) {
	lid, ok := s.authorizeLedger(w, r, "editor", "write")
	if !ok {
		return
	}
	var in struct {
		Code        string `json:"code"`
		PriceMicros int64  `json:"price_micros"`
		Date        string `json:"date"`
		Source      string `json:"source"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if err := s.ledgerSvc.SetPrice(r.Context(), lid, in.Code, in.PriceMicros, in.Date, in.Source); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	posted, err := s.ledgerSvc.Revalue(r.Context(), lid, currentUser(r).ID, in.Date)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"revaluation_entries": len(posted)})
}

func (s *Server) handleArchiveAccount(w http.ResponseWriter, r *http.Request) {
	lid, ok := s.authorizeLedger(w, r, "editor", "write")
	if !ok {
		return
	}
	aid, err := uuid.Parse(chi.URLParam(r, "accountID"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid account id")
		return
	}
	if err := s.ledgerSvc.ArchiveAccount(r.Context(), lid, aid); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"archived": true})
}

func (s *Server) handleUpdateAccount(w http.ResponseWriter, r *http.Request) {
	lid, ok := s.authorizeLedger(w, r, "editor", "write")
	if !ok {
		return
	}
	aid, err := uuid.Parse(chi.URLParam(r, "accountID"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid account id")
		return
	}
	var in ledger.UpdateAccountInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	acct, err := s.ledgerSvc.UpdateAccount(r.Context(), lid, aid, in)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, acct)
}

func (s *Server) handleReconcileAccount(w http.ResponseWriter, r *http.Request) {
	lid, ok := s.authorizeLedger(w, r, "editor", "write")
	if !ok {
		return
	}
	aid, err := uuid.Parse(chi.URLParam(r, "accountID"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid account id")
		return
	}
	var in struct {
		TargetMinor int64  `json:"target_minor"`
		PriceMicros *int64 `json:"price_micros,omitempty"`
		Date        string `json:"date"`
		Note        string `json:"note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	entry, err := s.ledgerSvc.ReconcileAccount(r.Context(), lid, currentUser(r).ID, aid, in.TargetMinor, in.PriceMicros, in.Date, in.Note)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"entry": entry})
}

func (s *Server) handleUpdateEntry(w http.ResponseWriter, r *http.Request) {
	lid, ok := s.authorizeLedger(w, r, "editor", "write")
	if !ok {
		return
	}
	eid, err := uuid.Parse(chi.URLParam(r, "entryID"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid entry id")
		return
	}
	var in ledger.UpdateEntryInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	entry, err := s.ledgerSvc.UpdateEntry(r.Context(), lid, eid, in)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, entry)
}

func (s *Server) handleDeleteEntry(w http.ResponseWriter, r *http.Request) {
	lid, ok := s.authorizeLedger(w, r, "editor", "write")
	if !ok {
		return
	}
	eid, err := uuid.Parse(chi.URLParam(r, "entryID"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid entry id")
		return
	}
	if err := s.ledgerSvc.DeleteEntry(r.Context(), lid, eid); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func (s *Server) handleReorderAccounts(w http.ResponseWriter, r *http.Request) {
	lid, ok := s.authorizeLedger(w, r, "editor", "write")
	if !ok {
		return
	}
	var in struct {
		AccountIDs []uuid.UUID `json:"account_ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if err := s.ledgerSvc.ReorderAccounts(r.Context(), lid, in.AccountIDs); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"reordered": len(in.AccountIDs)})
}


