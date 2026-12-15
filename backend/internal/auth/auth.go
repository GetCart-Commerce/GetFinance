package auth

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/argon2"
)

const (
	SessionCookieName = "gf_session"
	SessionTTL        = 30 * 24 * time.Hour
	APIKeyPrefix      = "gf_live_"
)

var (
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrEmailExists        = errors.New("email already registered")
	ErrUnauthorized       = errors.New("unauthorized")
)

type User struct {
	ID        uuid.UUID `json:"id"`
	Email     string    `json:"email"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

type APIKeyContext struct {
	KeyID            uuid.UUID
	UserID           uuid.UUID
	Scopes           []string
	AllowedLedgerIDs []uuid.UUID
}

type Service struct {
	pool          *pgxpool.Pool
	encryptionKey []byte
}

func NewService(pool *pgxpool.Pool, encryptionKeyHex string) (*Service, error) {
	key, err := decodeEncryptionKey(encryptionKeyHex)
	if err != nil {
		return nil, err
	}
	return &Service{pool: pool, encryptionKey: key}, nil
}

func decodeEncryptionKey(raw string) ([]byte, error) {
	if raw == "" {
		sum := sha256.Sum256([]byte("getfinance-dev-encryption-key-change-me"))
		return sum[:], nil
	}
	if b, err := hex.DecodeString(strings.TrimSpace(raw)); err == nil && len(b) == 32 {
		return b, nil
	}
	sum := sha256.Sum256([]byte(raw))
	return sum[:], nil
}

// HashPassword hashes a plaintext password with Argon2id.
func HashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	hash := argon2.IDKey([]byte(password), salt, 2, 32*1024, 2, 32)
	return fmt.Sprintf("argon2id$%s$%s", base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(hash)), nil
}

func VerifyPassword(password, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 3 || parts[0] != "argon2id" {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[1])
	if err != nil {
		return false
	}
	expected, err := base64.RawStdEncoding.DecodeString(parts[2])
	if err != nil {
		return false
	}
	got := argon2.IDKey([]byte(password), salt, 2, 32*1024, 2, uint32(len(expected)))
	return subtle.ConstantTimeCompare(got, expected) == 1
}

func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func RandomToken(numBytes int) (string, error) {
	b := make([]byte, numBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// EncryptSecret encrypts sensitive BYOK API keys with AES-256-GCM.
func (s *Service) EncryptSecret(plaintext string) ([]byte, error) {
	block, err := aes.NewCipher(s.encryptionKey)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, []byte(plaintext), nil), nil
}

func (s *Service) DecryptSecret(ciphertext []byte) (string, error) {
	if len(ciphertext) == 0 {
		return "", nil
	}
	block, err := aes.NewCipher(s.encryptionKey)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(ciphertext) < gcm.NonceSize() {
		return "", errors.New("invalid ciphertext")
	}
	nonce, data := ciphertext[:gcm.NonceSize()], ciphertext[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, data, nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

func (s *Service) RegisterUser(ctx context.Context, email, name, password string, onCreated func(context.Context, pgx.Tx, User) error) (User, string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	name = strings.TrimSpace(name)
	if email == "" || !strings.Contains(email, "@") {
		return User{}, "", errors.New("valid email is required")
	}
	if len(password) < 8 {
		return User{}, "", errors.New("password must be at least 8 characters")
	}
	if name == "" {
		name = strings.Split(email, "@")[0]
	}

	pwHash, err := HashPassword(password)
	if err != nil {
		return User{}, "", err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return User{}, "", err
	}
	defer tx.Rollback(ctx)

	var u User
	err = tx.QueryRow(ctx, `
		INSERT INTO users (email, name, password_hash)
		VALUES ($1, $2, $3)
		RETURNING id, email, name, created_at
	`, email, name, pwHash).Scan(&u.ID, &u.Email, &u.Name, &u.CreatedAt)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return User{}, "", ErrEmailExists
		}
		return User{}, "", err
	}

	if onCreated != nil {
		if err := onCreated(ctx, tx, u); err != nil {
			return User{}, "", err
		}
	}

	rawToken, err := RandomToken(32)
	if err != nil {
		return User{}, "", err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO sessions (user_id, token_hash, expires_at)
		VALUES ($1, $2, $3)
	`, u.ID, HashToken(rawToken), time.Now().Add(SessionTTL)); err != nil {
		return User{}, "", err
	}

	if err := tx.Commit(ctx); err != nil {
		return User{}, "", err
	}
	return u, rawToken, nil
}

func (s *Service) LoginUser(ctx context.Context, email, password string) (User, string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	var u User
	var pwHash *string
	err := s.pool.QueryRow(ctx, `
		SELECT id, email, name, password_hash, created_at
		FROM users WHERE email = $1
	`, email).Scan(&u.ID, &u.Email, &u.Name, &pwHash, &u.CreatedAt)
	if err != nil || pwHash == nil || !VerifyPassword(password, *pwHash) {
		return User{}, "", ErrInvalidCredentials
	}

	rawToken, err := RandomToken(32)
	if err != nil {
		return User{}, "", err
	}
	if _, err := s.pool.Exec(ctx, `
		INSERT INTO sessions (user_id, token_hash, expires_at)
		VALUES ($1, $2, $3)
	`, u.ID, HashToken(rawToken), time.Now().Add(SessionTTL)); err != nil {
		return User{}, "", err
	}
	return u, rawToken, nil
}

func (s *Service) UpsertGoogleUser(ctx context.Context, googleSub, email, name string, onCreated func(context.Context, pgx.Tx, User) error) (User, string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	name = strings.TrimSpace(name)
	if name == "" {
		name = strings.Split(email, "@")[0]
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return User{}, "", err
	}
	defer tx.Rollback(ctx)

	var u User
	err = tx.QueryRow(ctx, `
		SELECT id, email, name, created_at
		FROM users WHERE google_sub = $1 OR email = $2
		LIMIT 1
	`, googleSub, email).Scan(&u.ID, &u.Email, &u.Name, &u.CreatedAt)

	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(ctx, `
			INSERT INTO users (email, name, google_sub)
			VALUES ($1, $2, $3)
			RETURNING id, email, name, created_at
		`, email, name, googleSub).Scan(&u.ID, &u.Email, &u.Name, &u.CreatedAt)
		if err != nil {
			return User{}, "", err
		}
		if onCreated != nil {
			if err := onCreated(ctx, tx, u); err != nil {
				return User{}, "", err
			}
		}
	} else if err != nil {
		return User{}, "", err
	} else {
		_, _ = tx.Exec(ctx, `UPDATE users SET google_sub = COALESCE(google_sub, $1) WHERE id = $2`, googleSub, u.ID)
	}

	rawToken, err := RandomToken(32)
	if err != nil {
		return User{}, "", err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO sessions (user_id, token_hash, expires_at)
		VALUES ($1, $2, $3)
	`, u.ID, HashToken(rawToken), time.Now().Add(SessionTTL)); err != nil {
		return User{}, "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return User{}, "", err
	}
	return u, rawToken, nil
}

func (s *Service) ValidateSession(ctx context.Context, rawToken string) (User, error) {
	if rawToken == "" {
		return User{}, ErrUnauthorized
	}
	var u User
	err := s.pool.QueryRow(ctx, `
		SELECT u.id, u.email, u.name, u.created_at
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.expires_at > NOW()
	`, HashToken(rawToken)).Scan(&u.ID, &u.Email, &u.Name, &u.CreatedAt)
	if err != nil {
		return User{}, ErrUnauthorized
	}
	return u, nil
}

func (s *Service) LogoutSession(ctx context.Context, rawToken string) error {
	if rawToken == "" {
		return nil
	}
	_, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, HashToken(rawToken))
	return err
}

func (s *Service) ValidateAPIKey(ctx context.Context, rawKey string) (User, *APIKeyContext, error) {
	if !strings.HasPrefix(rawKey, APIKeyPrefix) {
		return User{}, nil, ErrUnauthorized
	}
	var u User
	var ak APIKeyContext
	err := s.pool.QueryRow(ctx, `
		SELECT k.id, k.user_id, k.scopes, k.allowed_ledger_ids, u.id, u.email, u.name, u.created_at
		FROM api_keys k
		JOIN users u ON u.id = k.user_id
		WHERE k.key_hash = $1 AND k.revoked_at IS NULL
	`, HashToken(rawKey)).Scan(&ak.KeyID, &ak.UserID, &ak.Scopes, &ak.AllowedLedgerIDs, &u.ID, &u.Email, &u.Name, &u.CreatedAt)
	if err != nil {
		return User{}, nil, ErrUnauthorized
	}
	_, _ = s.pool.Exec(ctx, `UPDATE api_keys SET last_used_at = NOW() WHERE id = $1`, ak.KeyID)
	return u, &ak, nil
}

func (ak *APIKeyContext) AllowsLedger(ledgerID uuid.UUID) bool {
	if ak == nil || len(ak.AllowedLedgerIDs) == 0 {
		return true
	}
	for _, id := range ak.AllowedLedgerIDs {
		if id == ledgerID {
			return true
		}
	}
	return false
}

func (ak *APIKeyContext) HasScope(scope string) bool {
	if ak == nil {
		return true
	}
	for _, s := range ak.Scopes {
		if s == scope || s == "write" && scope == "read" {
			return true
		}
	}
	return false
}

// RateLimiter provides simple per-IP fixed-window rate limiting.
type RateLimiter struct {
	mu      sync.Mutex
	limit   int
	window  time.Duration
	entries map[string]*rateBucket
}

type rateBucket struct {
	count int
	reset time.Time
}

func NewRateLimiter(limit int, window time.Duration) *RateLimiter {
	return &RateLimiter{
		limit:   limit,
		window:  window,
		entries: make(map[string]*rateBucket),
	}
}

func (r *RateLimiter) Allow(key string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	if len(r.entries) > 2048 {
		for k, v := range r.entries {
			if now.After(v.reset) {
				delete(r.entries, k)
			}
		}
	}
	b, ok := r.entries[key]
	if !ok || now.After(b.reset) {
		r.entries[key] = &rateBucket{count: 1, reset: now.Add(r.window)}
		return true
	}
	if b.count >= r.limit {
		return false
	}
	b.count++
	return true
}
