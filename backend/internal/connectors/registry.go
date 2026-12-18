package connectors

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

// FieldMeta describes a configuration/credential form field rendered dynamically by the UI.
type FieldMeta struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Type        string `json:"type"` // text | password | email
	Placeholder string `json:"placeholder,omitempty"`
	Required    bool   `json:"required"`
	Default     string `json:"default,omitempty"`
	Help        string `json:"help,omitempty"`
}

// AuthMethodMeta describes one supported authentication mechanism for a connector provider.
type AuthMethodMeta struct {
	AuthType          string      `json:"auth_type"` // app_password | oauth2 | api_key
	Label             string      `json:"label"`
	Description       string      `json:"description"`
	Recommended       bool        `json:"recommended"`
	Available         bool        `json:"available"`
	UnavailableReason string      `json:"unavailable_reason,omitempty"`
	Scopes            []string    `json:"scopes,omitempty"`
	Fields            []FieldMeta `json:"fields,omitempty"`
}

// ProviderMeta describes a connector shown in GET /connectors/catalog.
type ProviderMeta struct {
	ID           string           `json:"id"`
	DisplayName  string           `json:"display_name"`
	Description  string           `json:"description"`
	Status       string           `json:"status"` // active | coming_soon
	AuthType     string           `json:"auth_type"`
	AuthMethods  []AuthMethodMeta `json:"auth_methods,omitempty"`
	Capabilities []string         `json:"capabilities,omitempty"`
	Tools        []string         `json:"tools,omitempty"`
}

// ToolDef is a JSON-schema tool descriptor exposed dynamically to the AI Agent.
type ToolDef struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

// Credentials holds decrypted connector secrets (never exposed in API responses).
type Credentials struct {
	AuthType     string    `json:"auth_type"` // app_password | oauth2 | api_key
	Email        string    `json:"email,omitempty"`
	AppPassword  string    `json:"app_password,omitempty"`
	IMAPHost     string    `json:"imap_host,omitempty"`
	Mailbox      string    `json:"mailbox,omitempty"`
	AccessToken  string    `json:"access_token,omitempty"`
	RefreshToken string    `json:"refresh_token,omitempty"`
	TokenType    string    `json:"token_type,omitempty"`
	ExpiresAt    time.Time `json:"expires_at,omitempty"`
	APIKey       string    `json:"api_key,omitempty"`
}

// RefreshedCreds is returned when RefreshIfNeeded updates an OAuth token.
type RefreshedCreds struct {
	Credentials Credentials
	ExpiresAt   *time.Time
}

// Provider defines the pluggable interface every external integration implements.
type Provider interface {
	Metadata() ProviderMeta
	Tools() []ToolDef
	ExecuteTool(ctx context.Context, creds Credentials, toolName string, args json.RawMessage) (any, error)
	TestConnection(ctx context.Context, creds Credentials) error
	RefreshIfNeeded(ctx context.Context, creds Credentials) (*RefreshedCreds, error)
}

// OAuthProvider is an optional interface implemented by providers that support OAuth2 authorization code flow.
type OAuthProvider interface {
	Provider
	OAuthConfigured() bool
	BuildAuthURL(redirectURI, state string) (string, error)
	ExchangeCode(ctx context.Context, code, redirectURI string) (accountLabel string, creds Credentials, scopes []string, err error)
}

// RegistryConfig configures built-in providers.
type RegistryConfig struct {
	GoogleClientID     string
	GoogleClientSecret string
	HTTPClient         *http.Client
}

// Registry maps provider IDs to Provider implementations.
type Registry struct {
	mu        sync.RWMutex
	providers map[string]Provider
	order     []string
}

func NewRegistry() *Registry {
	return &Registry{
		providers: make(map[string]Provider),
	}
}

func NewDefaultRegistry(cfg RegistryConfig) *Registry {
	r := NewRegistry()
	r.Register(NewGmailProvider(GmailConfig{
		ClientID:     cfg.GoogleClientID,
		ClientSecret: cfg.GoogleClientSecret,
		HTTPClient:   cfg.HTTPClient,
	}))
	for _, p := range UpcomingPlaceholders() {
		r.Register(p)
	}
	return r
}

func NormalizeProviderID(id string) string {
	switch strings.ToLower(strings.TrimSpace(id)) {
	case "gmail", "gmail_imap", "gmail_oauth":
		return "gmail"
	default:
		return strings.ToLower(strings.TrimSpace(id))
	}
}

func (r *Registry) Register(p Provider) {
	if p == nil {
		return
	}
	meta := p.Metadata()
	id := NormalizeProviderID(meta.ID)
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.providers[id]; !exists {
		r.order = append(r.order, id)
	}
	r.providers[id] = p
}

func (r *Registry) Get(id string) (Provider, bool) {
	norm := NormalizeProviderID(id)
	r.mu.RLock()
	defer r.mu.RUnlock()
	p, ok := r.providers[norm]
	return p, ok
}

func (r *Registry) Catalog() []ProviderMeta {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]ProviderMeta, 0, len(r.order))
	for _, id := range r.order {
		if p, ok := r.providers[id]; ok {
			out = append(out, p.Metadata())
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		ai := out[i].Status == "active"
		aj := out[j].Status == "active"
		if ai != aj {
			return ai
		}
		return false
	})
	return out
}
