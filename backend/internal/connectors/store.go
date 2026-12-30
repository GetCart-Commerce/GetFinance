package connectors

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/auth"
)

var (
	ErrConnectionNotFound = errors.New("connection not found")
	ErrProviderNotFound   = errors.New("connector provider not found")
)

// Connection is the sanitized public representation returned to clients (never contains credentials).
type Connection struct {
	ID             uuid.UUID      `json:"id"`
	UserID         uuid.UUID      `json:"user_id"`
	LedgerID       uuid.UUID      `json:"ledger_id"`
	Provider       string         `json:"provider"`
	AuthType       string         `json:"auth_type"`
	Status         string         `json:"status"` // connected | expired | error | disconnected
	AccountLabel   string         `json:"account_label"`
	Scopes         []string       `json:"scopes"`
	Config         map[string]any `json:"config"`
	TokenExpiresAt *time.Time     `json:"token_expires_at,omitempty"`
	LastSyncedAt   *time.Time     `json:"last_synced_at,omitempty"`
	LastError      string         `json:"last_error,omitempty"`
	CreatedAt      time.Time      `json:"created_at"`
	UpdatedAt      time.Time      `json:"updated_at"`
}

type CreateConnectionInput struct {
	Provider     string         `json:"provider"`
	AuthType     string         `json:"auth_type"` // app_password | oauth2 | api_key
	AccountLabel string         `json:"account_label"`
	Credentials  Credentials    `json:"credentials"`
	Scopes       []string       `json:"scopes"`
	Config       map[string]any `json:"config"`
	TestOnSave   bool           `json:"test_on_save"`
}

type Service struct {
	pool     *pgxpool.Pool
	authSvc  *auth.Service
	registry *Registry
}

func NewService(pool *pgxpool.Pool, authSvc *auth.Service, registry *Registry) *Service {
	if registry == nil {
		registry = NewDefaultRegistry(RegistryConfig{})
	}
	return &Service{
		pool:     pool,
		authSvc:  authSvc,
		registry: registry,
	}
}

func (s *Service) Registry() *Registry {
	return s.registry
}

func (s *Service) Catalog() []ProviderMeta {
	return s.registry.Catalog()
}

func (s *Service) ListConnections(ctx context.Context, userID, ledgerID uuid.UUID) ([]Connection, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, user_id, ledger_id, provider, auth_type, status, account_label,
		       scopes, config_json, token_expires_at, last_synced_at, last_error, created_at, updated_at
		FROM connections
		WHERE user_id = $1 AND ledger_id = $2
		ORDER BY created_at DESC
	`, userID, ledgerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Connection, 0)
	for rows.Next() {
		c, err := scanConnection(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Service) GetConnection(ctx context.Context, userID, ledgerID, connID uuid.UUID) (Connection, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT id, user_id, ledger_id, provider, auth_type, status, account_label,
		       scopes, config_json, token_expires_at, last_synced_at, last_error, created_at, updated_at
		FROM connections
		WHERE id = $1 AND user_id = $2 AND ledger_id = $3
	`, connID, userID, ledgerID)
	c, err := scanConnection(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Connection{}, ErrConnectionNotFound
	}
	return c, err
}

func (s *Service) CreateOrUpdateConnection(ctx context.Context, userID, ledgerID uuid.UUID, in CreateConnectionInput) (Connection, error) {
	providerID := NormalizeProviderID(in.Provider)
	prov, ok := s.registry.Get(providerID)
	if !ok {
		return Connection{}, ErrProviderNotFound
	}
	if prov.Metadata().Status != "active" {
		return Connection{}, fmt.Errorf("connector %s is coming soon", prov.Metadata().DisplayName)
	}

	authType := strings.ToLower(strings.TrimSpace(in.AuthType))
	if authType == "" {
		authType = prov.Metadata().AuthType
	}
	if authType != "app_password" && authType != "oauth2" && authType != "api_key" {
		return Connection{}, errors.New("auth_type must be app_password, oauth2, or api_key")
	}

	creds := in.Credentials
	creds.AuthType = authType
	if creds.Email == "" && strings.Contains(in.AccountLabel, "@") {
		creds.Email = strings.TrimSpace(in.AccountLabel)
	}
	if authType == "app_password" {
		if strings.TrimSpace(creds.Email) == "" || strings.TrimSpace(creds.AppPassword) == "" {
			return Connection{}, errors.New("email and app_password are required")
		}
		creds.Email = strings.ToLower(strings.TrimSpace(creds.Email))
		if strings.TrimSpace(creds.Mailbox) == "" {
			creds.Mailbox = defaultMailbox
		}
	}

	label := strings.TrimSpace(in.AccountLabel)
	if label == "" {
		label = creds.Email
	}
	if label == "" {
		return Connection{}, errors.New("account_label is required")
	}

	status := "connected"
	lastErr := ""
	var lastSynced *time.Time
	if in.TestOnSave {
		if err := prov.TestConnection(ctx, creds); err != nil {
			return Connection{}, fmt.Errorf("connection test failed: %w", err)
		}
		now := time.Now().UTC()
		lastSynced = &now
	}

	rawCreds, err := json.Marshal(creds)
	if err != nil {
		return Connection{}, err
	}
	encrypted, err := s.authSvc.EncryptSecret(string(rawCreds))
	if err != nil {
		return Connection{}, err
	}

	scopes := in.Scopes
	if scopes == nil {
		scopes = []string{}
	}
	cfg := in.Config
	if cfg == nil {
		cfg = map[string]any{}
	}
	cfgBytes, _ := json.Marshal(cfg)

	var expiresPtr *time.Time
	if !creds.ExpiresAt.IsZero() {
		exp := creds.ExpiresAt.UTC()
		expiresPtr = &exp
	}

	row := s.pool.QueryRow(ctx, `
		INSERT INTO connections (
			user_id, ledger_id, provider, auth_type, status, account_label,
			encrypted_credentials, scopes, config_json, token_expires_at, last_synced_at, last_error, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,NOW())
		ON CONFLICT (user_id, ledger_id, provider, account_label) DO UPDATE SET
			auth_type = EXCLUDED.auth_type,
			status = EXCLUDED.status,
			encrypted_credentials = EXCLUDED.encrypted_credentials,
			scopes = EXCLUDED.scopes,
			config_json = EXCLUDED.config_json,
			token_expires_at = EXCLUDED.token_expires_at,
			last_synced_at = COALESCE(EXCLUDED.last_synced_at, connections.last_synced_at),
			last_error = EXCLUDED.last_error,
			updated_at = NOW()
		RETURNING id, user_id, ledger_id, provider, auth_type, status, account_label,
		          scopes, config_json, token_expires_at, last_synced_at, last_error, created_at, updated_at
	`, userID, ledgerID, providerID, authType, status, label, encrypted, scopes, cfgBytes, expiresPtr, lastSynced, lastErr)
	return scanConnection(row)
}

func (s *Service) TestConnection(ctx context.Context, userID, ledgerID, connID uuid.UUID) (Connection, error) {
	conn, creds, prov, err := s.loadDecrypted(ctx, userID, ledgerID, connID)
	if err != nil {
		return Connection{}, err
	}
	creds, err = s.refreshAndPersist(ctx, conn.ID, prov, creds)
	if err != nil {
		_, _ = s.pool.Exec(ctx, `
			UPDATE connections SET status = 'expired', last_error = $2, updated_at = NOW() WHERE id = $1
		`, conn.ID, err.Error())
		conn.Status = "expired"
		conn.LastError = err.Error()
		return conn, err
	}
	if err := prov.TestConnection(ctx, creds); err != nil {
		_, _ = s.pool.Exec(ctx, `
			UPDATE connections SET status = 'error', last_error = $2, updated_at = NOW() WHERE id = $1
		`, conn.ID, err.Error())
		conn.Status = "error"
		conn.LastError = err.Error()
		return conn, err
	}
	row := s.pool.QueryRow(ctx, `
		UPDATE connections
		SET status = 'connected', last_error = '', last_synced_at = NOW(), updated_at = NOW()
		WHERE id = $1 AND user_id = $2 AND ledger_id = $3
		RETURNING id, user_id, ledger_id, provider, auth_type, status, account_label,
		          scopes, config_json, token_expires_at, last_synced_at, last_error, created_at, updated_at
	`, conn.ID, userID, ledgerID)
	return scanConnection(row)
}

func (s *Service) DeleteConnection(ctx context.Context, userID, ledgerID, connID uuid.UUID) error {
	tag, err := s.pool.Exec(ctx, `
		DELETE FROM connections WHERE id = $1 AND user_id = $2 AND ledger_id = $3
	`, connID, userID, ledgerID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrConnectionNotFound
	}
	return nil
}

// ValidateAllowedConnectionIDs verifies that every ID belongs to (userID, ledgerID).
func (s *Service) ValidateAllowedConnectionIDs(ctx context.Context, userID, ledgerID uuid.UUID, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	var count int
	err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM connections
		WHERE user_id = $1 AND ledger_id = $2 AND id = ANY($3)
	`, userID, ledgerID, ids).Scan(&count)
	if err != nil {
		return err
	}
	if count != len(ids) {
		return errors.New("one or more allowed_connection_ids do not belong to your active ledger connections")
	}
	return nil
}

// ListActiveTools returns all tool definitions exposed by connected providers scoped to (userID, ledgerID) and optional allowedConnIDs.
func (s *Service) ListActiveTools(ctx context.Context, userID, ledgerID uuid.UUID, allowedConnIDs []uuid.UUID) ([]ToolDef, []Connection, error) {
	conns, err := s.ListConnections(ctx, userID, ledgerID)
	if err != nil {
		return nil, nil, err
	}
	allowedSet := make(map[uuid.UUID]bool, len(allowedConnIDs))
	for _, id := range allowedConnIDs {
		allowedSet[id] = true
	}

	activeConns := make([]Connection, 0, len(conns))
	seenTool := make(map[string]bool)
	tools := make([]ToolDef, 0)

	for _, c := range conns {
		if c.Status != "connected" {
			continue
		}
		if len(allowedSet) > 0 && !allowedSet[c.ID] {
			continue
		}
		prov, ok := s.registry.Get(c.Provider)
		if !ok {
			continue
		}
		activeConns = append(activeConns, c)
		for _, td := range prov.Tools() {
			if !seenTool[td.Name] {
				seenTool[td.Name] = true
				tools = append(tools, td)
			}
		}
	}
	return tools, activeConns, nil
}

// ExecuteTool locates the matching active connection for (userID, ledgerID), refreshes OAuth tokens if needed, and runs the tool.
func (s *Service) ExecuteTool(ctx context.Context, userID, ledgerID uuid.UUID, allowedConnIDs []uuid.UUID, toolName string, args json.RawMessage) (any, uuid.UUID, error) {
	var argMeta struct {
		ConnectionID string `json:"connection_id"`
	}
	if len(args) > 0 {
		_ = json.Unmarshal(args, &argMeta)
	}
	var explicitConnID uuid.UUID
	if strings.TrimSpace(argMeta.ConnectionID) != "" {
		parsed, err := uuid.Parse(strings.TrimSpace(argMeta.ConnectionID))
		if err != nil {
			return nil, uuid.Nil, errors.New("invalid connection_id")
		}
		explicitConnID = parsed
	}

	conns, err := s.ListConnections(ctx, userID, ledgerID)
	if err != nil {
		return nil, uuid.Nil, err
	}
	allowedSet := make(map[uuid.UUID]bool, len(allowedConnIDs))
	for _, id := range allowedConnIDs {
		allowedSet[id] = true
	}

	var target *Connection
	var targetProv Provider
	for i := range conns {
		c := &conns[i]
		if c.Status != "connected" {
			continue
		}
		if len(allowedSet) > 0 && !allowedSet[c.ID] {
			continue
		}
		if explicitConnID != uuid.Nil && c.ID != explicitConnID {
			continue
		}
		prov, ok := s.registry.Get(c.Provider)
		if !ok {
			continue
		}
		for _, td := range prov.Tools() {
			if td.Name == toolName {
				target = c
				targetProv = prov
				break
			}
		}
		if target != nil {
			break
		}
	}
	if target == nil || targetProv == nil {
		return nil, uuid.Nil, fmt.Errorf("no connected integration provides tool %q", toolName)
	}

	_, creds, _, err := s.loadDecrypted(ctx, userID, ledgerID, target.ID)
	if err != nil {
		return nil, uuid.Nil, err
	}
	creds, err = s.refreshAndPersist(ctx, target.ID, targetProv, creds)
	if err != nil {
		_, _ = s.pool.Exec(ctx, `UPDATE connections SET status = 'expired', last_error = $2, updated_at = NOW() WHERE id = $1`, target.ID, err.Error())
		return nil, target.ID, err
	}

	res, err := targetProv.ExecuteTool(ctx, creds, toolName, args)
	if err != nil {
		return nil, target.ID, err
	}
	_, _ = s.pool.Exec(ctx, `UPDATE connections SET last_synced_at = NOW(), last_error = '', updated_at = NOW() WHERE id = $1`, target.ID)
	return res, target.ID, nil
}

func (s *Service) loadDecrypted(ctx context.Context, userID, ledgerID, connID uuid.UUID) (Connection, Credentials, Provider, error) {
	var c Connection
	var enc []byte
	var cfgBytes []byte
	err := s.pool.QueryRow(ctx, `
		SELECT id, user_id, ledger_id, provider, auth_type, status, account_label,
		       scopes, config_json, token_expires_at, last_synced_at, last_error, created_at, updated_at,
		       encrypted_credentials
		FROM connections
		WHERE id = $1 AND user_id = $2 AND ledger_id = $3
	`, connID, userID, ledgerID).Scan(
		&c.ID, &c.UserID, &c.LedgerID, &c.Provider, &c.AuthType, &c.Status, &c.AccountLabel,
		&c.Scopes, &cfgBytes, &c.TokenExpiresAt, &c.LastSyncedAt, &c.LastError, &c.CreatedAt, &c.UpdatedAt,
		&enc,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Connection{}, Credentials{}, nil, ErrConnectionNotFound
	}
	if err != nil {
		return Connection{}, Credentials{}, nil, err
	}
	c.Config = map[string]any{}
	if len(cfgBytes) > 0 {
		_ = json.Unmarshal(cfgBytes, &c.Config)
	}
	plain, err := s.authSvc.DecryptSecret(enc)
	if err != nil {
		return Connection{}, Credentials{}, nil, fmt.Errorf("decrypt credentials: %w", err)
	}
	var creds Credentials
	if err := json.Unmarshal([]byte(plain), &creds); err != nil {
		return Connection{}, Credentials{}, nil, fmt.Errorf("parse credentials: %w", err)
	}
	if creds.AuthType == "" {
		creds.AuthType = c.AuthType
	}
	prov, ok := s.registry.Get(c.Provider)
	if !ok {
		return Connection{}, Credentials{}, nil, ErrProviderNotFound
	}
	return c, creds, prov, nil
}

func (s *Service) refreshAndPersist(ctx context.Context, connID uuid.UUID, prov Provider, creds Credentials) (Credentials, error) {
	ref, err := prov.RefreshIfNeeded(ctx, creds)
	if err != nil {
		return creds, err
	}
	if ref == nil {
		return creds, nil
	}
	raw, err := json.Marshal(ref.Credentials)
	if err != nil {
		return ref.Credentials, err
	}
	enc, err := s.authSvc.EncryptSecret(string(raw))
	if err != nil {
		return ref.Credentials, err
	}
	_, err = s.pool.Exec(ctx, `
		UPDATE connections
		SET encrypted_credentials = $2, token_expires_at = $3, status = 'connected', last_error = '', updated_at = NOW()
		WHERE id = $1
	`, connID, enc, ref.ExpiresAt)
	return ref.Credentials, err
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanConnection(row rowScanner) (Connection, error) {
	var c Connection
	var cfgBytes []byte
	err := row.Scan(
		&c.ID, &c.UserID, &c.LedgerID, &c.Provider, &c.AuthType, &c.Status, &c.AccountLabel,
		&c.Scopes, &cfgBytes, &c.TokenExpiresAt, &c.LastSyncedAt, &c.LastError, &c.CreatedAt, &c.UpdatedAt,
	)
	if err != nil {
		return Connection{}, err
	}
	c.Config = map[string]any{}
	if len(cfgBytes) > 0 {
		_ = json.Unmarshal(cfgBytes, &c.Config)
	}
	if c.Scopes == nil {
		c.Scopes = []string{}
	}
	return c, nil
}
