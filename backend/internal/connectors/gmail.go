package connectors

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/http"
	"net/mail"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
)

const (
	defaultIMAPHost      = "imap.gmail.com:993"
	defaultMailbox       = "INBOX"
	defaultGmailAPIBase  = "https://gmail.googleapis.com/gmail/v1/users/me"
	defaultGoogleToken   = "https://oauth2.googleapis.com/token"
	defaultGoogleUserInf   = "https://www.googleapis.com/oauth2/v3/userinfo"
	maxEmailBodyBytes      = 4096
	maxBatchEmailBodyBytes = 2048
	maxBatchReadCount      = 15
)

type GmailConfig struct {
	ClientID     string
	ClientSecret string
	APIBaseURL   string
	TokenURL     string
	UserInfoURL  string
	HTTPClient   *http.Client
	PaceInterval time.Duration // 0 => 100ms default, <0 => disabled (tests)
}

type GmailProvider struct {
	cfg        GmailConfig
	httpClient *http.Client
	paceMu     sync.Mutex
	lastReqAt  time.Time
}

func NewGmailProvider(cfg GmailConfig) *GmailProvider {
	if strings.TrimSpace(cfg.APIBaseURL) == "" {
		cfg.APIBaseURL = defaultGmailAPIBase
	}
	if strings.TrimSpace(cfg.TokenURL) == "" {
		cfg.TokenURL = defaultGoogleToken
	}
	if strings.TrimSpace(cfg.UserInfoURL) == "" {
		cfg.UserInfoURL = defaultGoogleUserInf
	}
	hc := cfg.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: 25 * time.Second}
	}
	if cfg.PaceInterval == 0 {
		cfg.PaceInterval = 100 * time.Millisecond
	}
	return &GmailProvider{
		cfg:        cfg,
		httpClient: hc,
	}
}

func (g *GmailProvider) OAuthConfigured() bool {
	return strings.TrimSpace(g.cfg.ClientID) != "" && strings.TrimSpace(g.cfg.ClientSecret) != ""
}

func (g *GmailProvider) Metadata() ProviderMeta {
	oauthReady := g.OAuthConfigured()
	oauthReason := ""
	if !oauthReady {
		oauthReason = "Server GOOGLE_CLIENT_ID and GOOGLE_CLIENT_SECRET are not configured."
	}
	return ProviderMeta{
		ID:          "gmail",
		DisplayName: "Gmail",
		Description: "Read-only access to bank alerts, e-wallet receipts, and billing emails for the AI Agent and scheduler.",
		Status:      "active",
		AuthType:    "app_password",
		Capabilities: []string{
			"Search emails by query and date window",
			"Read compact plain-text email bodies",
			"Strictly read-only (IMAP EXAMINE / gmail.readonly)",
		},
		Tools: []string{"gmail_search_emails", "gmail_read_emails", "gmail_read_email"},
		AuthMethods: []AuthMethodMeta{
			{
				AuthType:    "app_password",
				Label:       "IMAP App Password",
				Description: "Zero-cost multi-tenant access using a 16-character Google App Password and read-only IMAP EXAMINE.",
				Recommended: true,
				Available:   true,
				Fields: []FieldMeta{
					{Key: "email", Label: "Gmail Address", Type: "email", Placeholder: "you@gmail.com", Required: true},
					{Key: "app_password", Label: "Google App Password (16 chars)", Type: "password", Placeholder: "xxxx xxxx xxxx xxxx", Required: true, Help: "Generated in Google Account > Security > App passwords (requires 2-Step Verification)."},
					{Key: "mailbox", Label: "Mailbox Folder", Type: "text", Placeholder: "INBOX", Required: false, Default: "INBOX"},
				},
			},
			{
				AuthType:          "oauth2",
				Label:             "Google OAuth2 (gmail.readonly)",
				Description:       "Sign in with Google using read-only Gmail REST API access.",
				Recommended:       false,
				Available:         oauthReady,
				UnavailableReason: oauthReason,
				Scopes:            []string{"https://www.googleapis.com/auth/gmail.readonly"},
			},
		},
	}
}

func (g *GmailProvider) Tools() []ToolDef {
	return []ToolDef{
		{
			Name:        "gmail_search_emails",
			Description: "Search connected Gmail messages in an optional ISO-8601 time range. Returns compact metadata (message_id, date, from, subject, snippet). For windows <= 14 days, pass query=\"\" with after_iso/before_iso and max_results=50 so no bank or e-wallet sender is missed.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query": map[string]any{
						"type":        "string",
						"description": "Optional search filter (supports keywords, OR, AND, parentheses, from:, subject:, -negation). Leave empty \"\" to list all messages in the date range.",
					},
					"after_iso": map[string]any{
						"type":        "string",
						"description": "Inclusive lower bound timestamp in RFC3339 or YYYY-MM-DD format.",
					},
					"before_iso": map[string]any{
						"type":        "string",
						"description": "Inclusive upper bound timestamp in RFC3339 or YYYY-MM-DD format.",
					},
					"max_results": map[string]any{
						"type":        "integer",
						"description": "Maximum number of messages to return (default 20, max 50).",
					},
					"connection_id": map[string]any{
						"type":        "string",
						"description": "Optional specific Gmail connection UUID if multiple Gmail accounts are connected.",
					},
				},
			},
		},
		{
			Name:        "gmail_read_emails",
			Description: "Batch-read up to 15 emails in ONE call (preferred over calling gmail_read_email repeatedly). Returns compact plain-text bodies stripped of HTML/CSS noise.",
			Parameters: map[string]any{
				"type":     "object",
				"required": []string{"message_ids"},
				"properties": map[string]any{
					"message_ids": map[string]any{
						"type":        "array",
						"items":       map[string]any{"type": "string"},
						"description": "List of up to 15 message_ids returned by gmail_search_emails.",
					},
					"connection_id": map[string]any{
						"type":        "string",
						"description": "Optional specific Gmail connection UUID if multiple Gmail accounts are connected.",
					},
				},
			},
		},
		{
			Name:        "gmail_read_email",
			Description: "Read a single email by message_id and return plain text stripped of HTML/CSS noise (capped at 4 KB). Prefer gmail_read_emails when reading 2 or more emails.",
			Parameters: map[string]any{
				"type":     "object",
				"required": []string{"message_id"},
				"properties": map[string]any{
					"message_id": map[string]any{
						"type":        "string",
						"description": "The message_id returned by gmail_search_emails.",
					},
					"connection_id": map[string]any{
						"type":        "string",
						"description": "Optional specific Gmail connection UUID if multiple Gmail accounts are connected.",
					},
				},
			},
		},
	}
}

func (g *GmailProvider) BuildAuthURL(redirectURI, state string) (string, error) {
	if !g.OAuthConfigured() {
		return "", errors.New("Google OAuth is not configured on this server")
	}
	q := url.Values{
		"client_id":     {g.cfg.ClientID},
		"redirect_uri":  {redirectURI},
		"response_type": {"code"},
		"scope":         {"https://www.googleapis.com/auth/gmail.readonly https://www.googleapis.com/auth/userinfo.email"},
		"access_type":   {"offline"},
		"prompt":        {"consent"},
		"state":         {state},
	}
	return "https://accounts.google.com/o/oauth2/v2/auth?" + q.Encode(), nil
}

func (g *GmailProvider) ExchangeCode(ctx context.Context, code, redirectURI string) (string, Credentials, []string, error) {
	if !g.OAuthConfigured() {
		return "", Credentials{}, nil, errors.New("Google OAuth is not configured on this server")
	}
	form := url.Values{
		"code":          {code},
		"client_id":     {g.cfg.ClientID},
		"client_secret": {g.cfg.ClientSecret},
		"redirect_uri":  {redirectURI},
		"grant_type":    {"authorization_code"},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.cfg.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", Credentials{}, nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := g.httpClient.Do(req)
	if err != nil {
		return "", Credentials{}, nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return "", Credentials{}, nil, fmt.Errorf("google token exchange HTTP %d: %s", resp.StatusCode, string(raw))
	}
	var tok struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		TokenType    string `json:"token_type"`
		ExpiresIn    int64  `json:"expires_in"`
		Scope        string `json:"scope"`
	}
	if err := json.Unmarshal(raw, &tok); err != nil || tok.AccessToken == "" {
		return "", Credentials{}, nil, errors.New("invalid google token response")
	}

	// Fetch connected Gmail address from userinfo
	uReq, err := http.NewRequestWithContext(ctx, http.MethodGet, g.cfg.UserInfoURL, nil)
	if err != nil {
		return "", Credentials{}, nil, err
	}
	uReq.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	uResp, err := g.httpClient.Do(uReq)
	if err != nil {
		return "", Credentials{}, nil, err
	}
	defer uResp.Body.Close()
	var info struct {
		Email string `json:"email"`
	}
	if err := json.NewDecoder(uResp.Body).Decode(&info); err != nil || strings.TrimSpace(info.Email) == "" {
		return "", Credentials{}, nil, errors.New("failed to determine Google account email")
	}

	exp := time.Now().Add(time.Duration(tok.ExpiresIn) * time.Second)
	if tok.ExpiresIn <= 0 {
		exp = time.Now().Add(50 * time.Minute)
	}
	scopes := strings.Fields(tok.Scope)
	if len(scopes) == 0 {
		scopes = []string{"https://www.googleapis.com/auth/gmail.readonly"}
	}
	creds := Credentials{
		AuthType:     "oauth2",
		Email:        strings.ToLower(strings.TrimSpace(info.Email)),
		AccessToken:  tok.AccessToken,
		RefreshToken: tok.RefreshToken,
		TokenType:    tok.TokenType,
		ExpiresAt:    exp.UTC(),
	}
	return creds.Email, creds, scopes, nil
}

func (g *GmailProvider) RefreshIfNeeded(ctx context.Context, creds Credentials) (*RefreshedCreds, error) {
	if creds.AuthType != "oauth2" {
		return nil, nil
	}
	if creds.AccessToken != "" && (creds.ExpiresAt.IsZero() || time.Until(creds.ExpiresAt) > 2*time.Minute) {
		return nil, nil
	}
	if strings.TrimSpace(creds.RefreshToken) == "" {
		return nil, errors.New("oauth access token expired and no refresh_token is stored")
	}
	if !g.OAuthConfigured() {
		return nil, errors.New("cannot refresh oauth token: GOOGLE_CLIENT_ID / GOOGLE_CLIENT_SECRET not configured")
	}
	form := url.Values{
		"client_id":     {g.cfg.ClientID},
		"client_secret": {g.cfg.ClientSecret},
		"refresh_token": {creds.RefreshToken},
		"grant_type":    {"refresh_token"},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.cfg.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := g.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("oauth refresh HTTP %d: %s", resp.StatusCode, string(raw))
	}
	var tok struct {
		AccessToken string `json:"access_token"`
		TokenType   string `json:"token_type"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	if err := json.Unmarshal(raw, &tok); err != nil || tok.AccessToken == "" {
		return nil, errors.New("invalid oauth refresh response")
	}
	exp := time.Now().Add(time.Duration(tok.ExpiresIn) * time.Second)
	if tok.ExpiresIn <= 0 {
		exp = time.Now().Add(50 * time.Minute)
	}
	expUTC := exp.UTC()
	creds.AccessToken = tok.AccessToken
	if tok.TokenType != "" {
		creds.TokenType = tok.TokenType
	}
	creds.ExpiresAt = expUTC
	return &RefreshedCreds{Credentials: creds, ExpiresAt: &expUTC}, nil
}

func (g *GmailProvider) TestConnection(ctx context.Context, creds Credentials) error {
	switch creds.AuthType {
	case "app_password":
		c, err := g.dialAndExamine(creds)
		if err != nil {
			return err
		}
		_ = c.Logout().Wait()
		_ = c.Close()
		return nil
	case "oauth2":
		if strings.TrimSpace(creds.AccessToken) == "" {
			return errors.New("missing oauth2 access_token")
		}
		var out map[string]any
		return g.doGmailGET(ctx, creds.AccessToken, "/profile", nil, &out)
	default:
		return fmt.Errorf("unsupported gmail auth_type %q", creds.AuthType)
	}
}

type EmailSummary struct {
	MessageID string `json:"message_id"`
	Date      string `json:"date"`
	From      string `json:"from"`
	Subject   string `json:"subject"`
	Snippet   string `json:"snippet"`
}

type EmailDetail struct {
	MessageID string `json:"message_id"`
	Date      string `json:"date"`
	From      string `json:"from"`
	To        string `json:"to,omitempty"`
	Subject   string `json:"subject"`
	BodyText  string `json:"body_text"`
	Truncated bool   `json:"truncated"`
}

func (g *GmailProvider) ExecuteTool(ctx context.Context, creds Credentials, toolName string, args json.RawMessage) (any, error) {
	switch toolName {
	case "gmail_search_emails":
		var a struct {
			Query      string `json:"query"`
			AfterISO   string `json:"after_iso"`
			BeforeISO  string `json:"before_iso"`
			MaxResults int    `json:"max_results"`
		}
		if len(args) > 0 {
			if err := json.Unmarshal(args, &a); err != nil {
				return nil, fmt.Errorf("invalid arguments: %w", err)
			}
		}
		if a.MaxResults <= 0 {
			a.MaxResults = 20
		}
		if a.MaxResults > 50 {
			a.MaxResults = 50
		}
		var afterT, beforeT *time.Time
		if strings.TrimSpace(a.AfterISO) != "" {
			t, err := parseFlexibleTime(a.AfterISO, false)
			if err != nil {
				return nil, fmt.Errorf("invalid after_iso: %w", err)
			}
			afterT = &t
		}
		if strings.TrimSpace(a.BeforeISO) != "" {
			t, err := parseFlexibleTime(a.BeforeISO, true)
			if err != nil {
				return nil, fmt.Errorf("invalid before_iso: %w", err)
			}
			beforeT = &t
		}
		var emails []EmailSummary
		var totalInWindow int
		var err error
		switch creds.AuthType {
		case "app_password":
			emails, totalInWindow, err = g.imapSearchEmails(ctx, creds, a.Query, afterT, beforeT, a.MaxResults)
		case "oauth2":
			emails, err = g.oauthSearchEmails(ctx, creds, a.Query, afterT, beforeT, a.MaxResults)
			totalInWindow = len(emails)
		default:
			return nil, fmt.Errorf("unsupported gmail auth_type %q", creds.AuthType)
		}
		if err != nil {
			return nil, err
		}
		res := map[string]any{
			"emails":          emails,
			"count":           len(emails),
			"total_in_window": totalInWindow,
		}
		if len(emails) == 0 && totalInWindow > 0 && strings.TrimSpace(a.Query) != "" {
			res["hint"] = fmt.Sprintf("Query matched 0 of %d emails in this date range. Retry once with query=\"\" to inspect recent subjects and senders directly.", totalInWindow)
		}
		return res, nil

	case "gmail_read_emails":
		var a struct {
			MessageIDs []string `json:"message_ids"`
		}
		if err := json.Unmarshal(args, &a); err != nil {
			return nil, fmt.Errorf("invalid arguments: %w", err)
		}
		seen := make(map[string]bool, len(a.MessageIDs))
		ids := make([]string, 0, maxBatchReadCount)
		for _, raw := range a.MessageIDs {
			id := strings.TrimSpace(raw)
			if id == "" || seen[id] {
				continue
			}
			seen[id] = true
			ids = append(ids, id)
			if len(ids) >= maxBatchReadCount {
				break
			}
		}
		if len(ids) == 0 {
			return nil, errors.New("message_ids must contain at least 1 message_id")
		}
		switch creds.AuthType {
		case "app_password":
			return g.imapReadEmails(ctx, creds, ids)
		case "oauth2":
			return g.oauthReadEmails(ctx, creds, ids)
		default:
			return nil, fmt.Errorf("unsupported gmail auth_type %q", creds.AuthType)
		}

	case "gmail_read_email":
		var a struct {
			MessageID string `json:"message_id"`
		}
		if err := json.Unmarshal(args, &a); err != nil || strings.TrimSpace(a.MessageID) == "" {
			return nil, errors.New("message_id is required")
		}
		switch creds.AuthType {
		case "app_password":
			return g.imapReadEmail(ctx, creds, strings.TrimSpace(a.MessageID))
		case "oauth2":
			return g.oauthReadEmail(ctx, creds, strings.TrimSpace(a.MessageID), maxEmailBodyBytes)
		default:
			return nil, fmt.Errorf("unsupported gmail auth_type %q", creds.AuthType)
		}

	default:
		return nil, fmt.Errorf("unknown gmail tool %q", toolName)
	}
}

// --- IMAP App Password (Read-Only EXAMINE) ---

func normalizeAppPassword(raw string) string {
	return strings.ReplaceAll(strings.TrimSpace(raw), " ", "")
}

func (g *GmailProvider) dialAndExamine(creds Credentials) (*imapclient.Client, error) {
	email := strings.TrimSpace(creds.Email)
	pw := normalizeAppPassword(creds.AppPassword)
	if email == "" || pw == "" {
		return nil, errors.New("gmail email and app_password are required")
	}
	host := strings.TrimSpace(creds.IMAPHost)
	if host == "" {
		host = defaultIMAPHost
	}
	if !strings.Contains(host, ":") {
		host += ":993"
	}
	mailbox := strings.TrimSpace(creds.Mailbox)
	if mailbox == "" {
		mailbox = defaultMailbox
	}
	opts := &imapclient.Options{
		WordDecoder: &mime.WordDecoder{},
	}
	c, err := imapclient.DialTLS(host, opts)
	if err != nil {
		return nil, fmt.Errorf("imap connect %s: %w", host, err)
	}
	if err := c.Login(email, pw).Wait(); err != nil {
		_ = c.Close()
		return nil, fmt.Errorf("imap login failed: %w", err)
	}
	// Strictly read-only EXAMINE (never alters \Seen flags or mailbox state)
	if _, err := c.Select(mailbox, &imap.SelectOptions{ReadOnly: true}).Wait(); err != nil {
		_ = c.Logout().Wait()
		_ = c.Close()
		return nil, fmt.Errorf("imap examine %s failed: %w", mailbox, err)
	}
	return c, nil
}

func (g *GmailProvider) imapSearchEmails(ctx context.Context, creds Credentials, query string, afterT, beforeT *time.Time, maxResults int) ([]EmailSummary, int, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	c, err := g.dialAndExamine(creds)
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		_ = c.Logout().Wait()
		_ = c.Close()
	}()

	criteria := &imap.SearchCriteria{}
	if afterT != nil {
		// Pad by 48h to absorb IMAP date-only server timezone differences, then exact-filter below.
		criteria.Since = afterT.Add(-48 * time.Hour)
	} else {
		criteria.Since = time.Now().Add(-30 * 24 * time.Hour)
	}
	if beforeT != nil {
		criteria.Before = beforeT.Add(48 * time.Hour)
	}

	searchData, err := c.UIDSearch(criteria, nil).Wait()
	if err != nil {
		return nil, 0, fmt.Errorf("imap uid search failed: %w", err)
	}
	uids := searchData.AllUIDs()
	if len(uids) == 0 {
		return []EmailSummary{}, 0, nil
	}
	sort.Slice(uids, func(i, j int) bool { return uids[i] > uids[j] })
	if len(uids) > 200 {
		uids = uids[:200]
	}

	var uidSet imap.UIDSet
	uidSet.AddNum(uids...)
	msgs, err := c.Fetch(uidSet, &imap.FetchOptions{
		UID:          true,
		Envelope:     true,
		InternalDate: true,
	}).Collect()
	if err != nil {
		return nil, 0, fmt.Errorf("imap fetch headers failed: %w", err)
	}

	// Sort newest first
	sort.Slice(msgs, func(i, j int) bool {
		ti := msgTimestamp(msgs[i])
		tj := msgTimestamp(msgs[j])
		if !ti.Equal(tj) {
			return ti.After(tj)
		}
		return msgs[i].UID > msgs[j].UID
	})

	totalInWindow := 0
	out := make([]EmailSummary, 0, maxResults)
	for _, m := range msgs {
		ts := msgTimestamp(m)
		if afterT != nil && ts.Before(*afterT) {
			continue
		}
		if beforeT != nil && ts.After(*beforeT) {
			continue
		}
		totalInWindow++
		from := ""
		subject := ""
		if m.Envelope != nil {
			subject = m.Envelope.Subject
			if len(m.Envelope.From) > 0 {
				a := m.Envelope.From[0]
				if a.Name != "" {
					from = fmt.Sprintf("%s <%s>", a.Name, a.Addr())
				} else {
					from = a.Addr()
				}
			}
		}
		if !MatchesEmailQuery(query, from, subject, "") {
			continue
		}
		if len(out) < maxResults {
			out = append(out, EmailSummary{
				MessageID: fmt.Sprintf("uid-%d", m.UID),
				Date:      ts.UTC().Format(time.RFC3339),
				From:      from,
				Subject:   subject,
				Snippet:   subject,
			})
		}
	}
	return out, totalInWindow, nil
}

func msgTimestamp(m *imapclient.FetchMessageBuffer) time.Time {
	if !m.InternalDate.IsZero() {
		return m.InternalDate
	}
	if m.Envelope != nil && !m.Envelope.Date.IsZero() {
		return m.Envelope.Date
	}
	return time.Time{}
}

func (g *GmailProvider) imapReadEmail(ctx context.Context, creds Credentials, messageID string) (EmailDetail, error) {
	if err := ctx.Err(); err != nil {
		return EmailDetail{}, err
	}
	uid, err := parseIMAPUID(messageID)
	if err != nil {
		return EmailDetail{}, err
	}
	c, err := g.dialAndExamine(creds)
	if err != nil {
		return EmailDetail{}, err
	}
	defer func() {
		_ = c.Logout().Wait()
		_ = c.Close()
	}()

	bodySec := imap.FetchItemBodySection{Peek: true}
	var uidSet imap.UIDSet
	uidSet.AddNum(uid)
	msgs, err := c.Fetch(uidSet, &imap.FetchOptions{
		UID:          true,
		Envelope:     true,
		InternalDate: true,
		BodySection:  []*imap.FetchItemBodySection{&bodySec},
	}).Collect()
	if err != nil {
		return EmailDetail{}, fmt.Errorf("imap fetch body failed: %w", err)
	}
	if len(msgs) == 0 {
		return EmailDetail{}, fmt.Errorf("message %q not found", messageID)
	}
	return decodeFetchedIMAPMessage(msgs[0], &bodySec, messageID, maxEmailBodyBytes), nil
}

func (g *GmailProvider) imapReadEmails(ctx context.Context, creds Credentials, messageIDs []string) (map[string]any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var errs []string
	var uidSet imap.UIDSet
	orderedIDs := make([]string, 0, len(messageIDs))
	uidToID := make(map[imap.UID]string, len(messageIDs))
	for _, msgID := range messageIDs {
		uid, err := parseIMAPUID(msgID)
		if err != nil {
			errs = append(errs, err.Error())
			continue
		}
		uidSet.AddNum(uid)
		orderedIDs = append(orderedIDs, msgID)
		uidToID[uid] = msgID
	}
	if len(orderedIDs) == 0 {
		return nil, errors.New(strings.Join(errs, "; "))
	}

	c, err := g.dialAndExamine(creds)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = c.Logout().Wait()
		_ = c.Close()
	}()

	bodySec := imap.FetchItemBodySection{Peek: true}
	msgs, err := c.Fetch(uidSet, &imap.FetchOptions{
		UID:          true,
		Envelope:     true,
		InternalDate: true,
		BodySection:  []*imap.FetchItemBodySection{&bodySec},
	}).Collect()
	if err != nil {
		return nil, fmt.Errorf("imap batch fetch failed: %w", err)
	}

	byUID := make(map[imap.UID]*imapclient.FetchMessageBuffer, len(msgs))
	for _, m := range msgs {
		byUID[m.UID] = m
	}

	details := make([]EmailDetail, 0, len(msgs))
	for _, msgID := range orderedIDs {
		uid, _ := parseIMAPUID(msgID)
		m, ok := byUID[uid]
		if !ok {
			errs = append(errs, fmt.Sprintf("message %q not found", msgID))
			continue
		}
		details = append(details, decodeFetchedIMAPMessage(m, &bodySec, msgID, maxBatchEmailBodyBytes))
	}

	res := map[string]any{
		"emails": details,
		"count":  len(details),
	}
	if len(errs) > 0 {
		res["errors"] = errs
	}
	return res, nil
}

func parseIMAPUID(messageID string) (imap.UID, error) {
	rawUID := strings.TrimPrefix(strings.TrimSpace(messageID), "uid-")
	uidNum, err := strconv.ParseUint(rawUID, 10, 32)
	if err != nil || uidNum == 0 {
		return 0, fmt.Errorf("invalid IMAP message_id %q (expected uid-<number>)", messageID)
	}
	return imap.UID(uidNum), nil
}

func decodeFetchedIMAPMessage(m *imapclient.FetchMessageBuffer, bodySec *imap.FetchItemBodySection, messageID string, maxBytes int) EmailDetail {
	rawBytes := m.FindBodySection(bodySec)
	parsed, err := ParseRFC822Email(rawBytes)
	if err != nil {
		from, subject := "", ""
		if m.Envelope != nil {
			subject = m.Envelope.Subject
			if len(m.Envelope.From) > 0 {
				from = m.Envelope.From[0].Addr()
			}
		}
		text, trunc := TruncateUTF8(StripHTML(string(rawBytes)), maxBytes)
		return EmailDetail{
			MessageID: messageID,
			Date:      msgTimestamp(m).UTC().Format(time.RFC3339),
			From:      from,
			Subject:   subject,
			BodyText:  text,
			Truncated: trunc,
		}
	}
	parsed.MessageID = messageID
	if parsed.Date == "" {
		parsed.Date = msgTimestamp(m).UTC().Format(time.RFC3339)
	}
	if maxBytes > 0 && len(parsed.BodyText) > maxBytes {
		text, trunc := TruncateUTF8(parsed.BodyText, maxBytes)
		parsed.BodyText = text
		parsed.Truncated = trunc || parsed.Truncated
	}
	return parsed
}

// --- Gmail OAuth2 REST API (gmail.readonly) ---

func (g *GmailProvider) pace(ctx context.Context) error {
	if g.cfg.PaceInterval <= 0 {
		return nil
	}
	g.paceMu.Lock()
	wait := time.Until(g.lastReqAt.Add(g.cfg.PaceInterval))
	if wait > 0 {
		g.lastReqAt = g.lastReqAt.Add(g.cfg.PaceInterval)
	} else {
		g.lastReqAt = time.Now()
	}
	g.paceMu.Unlock()

	if wait > 0 {
		t := time.NewTimer(wait)
		defer t.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-t.C:
		}
	}
	return nil
}

func (g *GmailProvider) doGmailGET(ctx context.Context, accessToken, path string, query url.Values, out any) error {
	base := strings.TrimRight(g.cfg.APIBaseURL, "/")
	fullURL := base + path
	if len(query) > 0 {
		fullURL += "?" + query.Encode()
	}

	var lastErr error
	for attempt := 0; attempt < 4; attempt++ {
		if err := g.pace(ctx); err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, fullURL, nil)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+accessToken)
		resp, err := g.httpClient.Do(req)
		if err != nil {
			lastErr = err
		} else {
			raw, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if resp.StatusCode < 300 {
				if out != nil {
					return json.Unmarshal(raw, out)
				}
				return nil
			}
			lastErr = fmt.Errorf("gmail API HTTP %d: %s", resp.StatusCode, string(raw))
			if resp.StatusCode != http.StatusTooManyRequests && resp.StatusCode < 500 {
				return lastErr
			}
		}
		backoff := time.Duration(250*(attempt+1)) * time.Millisecond
		if g.cfg.PaceInterval < 0 {
			backoff = 5 * time.Millisecond
		}
		timer := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	return lastErr
}

func (g *GmailProvider) oauthSearchEmails(ctx context.Context, creds Credentials, query string, afterT, beforeT *time.Time, maxResults int) ([]EmailSummary, error) {
	if strings.TrimSpace(creds.AccessToken) == "" {
		return nil, errors.New("missing gmail oauth2 access_token")
	}
	qParts := make([]string, 0, 3)
	if strings.TrimSpace(query) != "" {
		qParts = append(qParts, strings.TrimSpace(query))
	}
	if afterT != nil {
		qParts = append(qParts, fmt.Sprintf("after:%d", afterT.Unix()))
	}
	if beforeT != nil {
		qParts = append(qParts, fmt.Sprintf("before:%d", beforeT.Unix()))
	}

	params := url.Values{
		"maxResults": {strconv.Itoa(maxResults)},
	}
	if len(qParts) > 0 {
		params.Set("q", strings.Join(qParts, " "))
	}

	var listResp struct {
		Messages []struct {
			ID string `json:"id"`
		} `json:"messages"`
	}
	if err := g.doGmailGET(ctx, creds.AccessToken, "/messages", params, &listResp); err != nil {
		return nil, err
	}

	out := make([]EmailSummary, 0, len(listResp.Messages))
	for _, item := range listResp.Messages {
		if item.ID == "" {
			continue
		}
		var msgResp struct {
			ID           string `json:"id"`
			Snippet      string `json:"snippet"`
			InternalDate string `json:"internalDate"`
			Payload      struct {
				Headers []struct {
					Name  string `json:"name"`
					Value string `json:"value"`
				} `json:"headers"`
			} `json:"payload"`
		}
		q := url.Values{"format": {"metadata"}}
		q.Add("metadataHeaders", "From")
		q.Add("metadataHeaders", "Subject")
		q.Add("metadataHeaders", "Date")
		if err := g.doGmailGET(ctx, creds.AccessToken, "/messages/"+url.PathEscape(item.ID), q, &msgResp); err != nil {
			return nil, err
		}
		var from, subj, hdrDate string
		for _, h := range msgResp.Payload.Headers {
			switch strings.ToLower(h.Name) {
			case "from":
				from = h.Value
			case "subject":
				subj = h.Value
			case "date":
				hdrDate = h.Value
			}
		}
		isoDate := hdrDate
		if ms, err := strconv.ParseInt(msgResp.InternalDate, 10, 64); err == nil && ms > 0 {
			isoDate = time.UnixMilli(ms).UTC().Format(time.RFC3339)
		} else if parsedT, err := mail.ParseDate(hdrDate); err == nil {
			isoDate = parsedT.UTC().Format(time.RFC3339)
		}
		out = append(out, EmailSummary{
			MessageID: msgResp.ID,
			Date:      isoDate,
			From:      from,
			Subject:   subj,
			Snippet:   html.UnescapeString(msgResp.Snippet),
		})
	}
	return out, nil
}

type gmailPayloadPart struct {
	MimeType string `json:"mimeType"`
	Headers  []struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	} `json:"headers"`
	Body struct {
		Data string `json:"data"`
	} `json:"body"`
	Parts []gmailPayloadPart `json:"parts"`
}

func (g *GmailProvider) oauthReadEmail(ctx context.Context, creds Credentials, messageID string, maxBytes int) (EmailDetail, error) {
	if strings.TrimSpace(creds.AccessToken) == "" {
		return EmailDetail{}, errors.New("missing gmail oauth2 access_token")
	}
	if maxBytes <= 0 {
		maxBytes = maxEmailBodyBytes
	}
	var msgResp struct {
		ID           string           `json:"id"`
		Snippet      string           `json:"snippet"`
		InternalDate string           `json:"internalDate"`
		Payload      gmailPayloadPart `json:"payload"`
	}
	if err := g.doGmailGET(ctx, creds.AccessToken, "/messages/"+url.PathEscape(messageID), url.Values{"format": {"full"}}, &msgResp); err != nil {
		return EmailDetail{}, err
	}
	var from, to, subj, hdrDate string
	for _, h := range msgResp.Payload.Headers {
		switch strings.ToLower(h.Name) {
		case "from":
			from = h.Value
		case "to":
			to = h.Value
		case "subject":
			subj = h.Value
		case "date":
			hdrDate = h.Value
		}
	}
	isoDate := hdrDate
	if ms, err := strconv.ParseInt(msgResp.InternalDate, 10, 64); err == nil && ms > 0 {
		isoDate = time.UnixMilli(ms).UTC().Format(time.RFC3339)
	} else if parsedT, err := mail.ParseDate(hdrDate); err == nil {
		isoDate = parsedT.UTC().Format(time.RFC3339)
	}

	plainBody, htmlBody := extractGmailPayloadText(msgResp.Payload)
	chosen := chooseEmailBody(plainBody, htmlBody, msgResp.Snippet)
	bodyText, trunc := TruncateUTF8(chosen, maxBytes)
	return EmailDetail{
		MessageID: msgResp.ID,
		Date:      isoDate,
		From:      from,
		To:        to,
		Subject:   subj,
		BodyText:  bodyText,
		Truncated: trunc,
	}, nil
}

func (g *GmailProvider) oauthReadEmails(ctx context.Context, creds Credentials, messageIDs []string) (map[string]any, error) {
	details := make([]EmailDetail, 0, len(messageIDs))
	var errs []string
	for _, id := range messageIDs {
		d, err := g.oauthReadEmail(ctx, creds, id, maxBatchEmailBodyBytes)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", id, err))
			continue
		}
		details = append(details, d)
	}
	res := map[string]any{
		"emails": details,
		"count":  len(details),
	}
	if len(errs) > 0 {
		res["errors"] = errs
	}
	return res, nil
}

func payloadHeader(p gmailPayloadPart, name string) string {
	for _, h := range p.Headers {
		if strings.EqualFold(h.Name, name) {
			return h.Value
		}
	}
	return ""
}

func extractGmailPayloadText(p gmailPayloadPart) (plain string, htmlText string) {
	if isAttachmentDisposition(payloadHeader(p, "Content-Disposition")) {
		return "", ""
	}
	mt := strings.ToLower(strings.TrimSpace(p.MimeType))
	if semi := strings.IndexByte(mt, ';'); semi >= 0 {
		mt = strings.TrimSpace(mt[:semi])
	}
	if p.Body.Data != "" {
		if b, err := decodeBase64URL(p.Body.Data); err == nil {
			switch mt {
			case "text/plain":
				plain = mergePartText(plain, string(b))
			case "text/html":
				htmlText = mergePartText(htmlText, string(b))
			}
		}
	}
	for _, sub := range p.Parts {
		sp, sh := extractGmailPayloadText(sub)
		plain = mergePartText(plain, sp)
		htmlText = mergePartText(htmlText, sh)
	}
	return plain, htmlText
}

func decodeBase64URL(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	if b, err := base64.RawURLEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	return base64.URLEncoding.DecodeString(s)
}

// --- RFC822 MIME Parsing, HTML Stripping, and Query Matching Helpers ---

// ParseRFC822Email extracts clean headers and plain-text body (capped at 4 KB) from a raw RFC822 email.
func ParseRFC822Email(raw []byte) (EmailDetail, error) {
	msg, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		return EmailDetail{}, err
	}
	dec := mime.WordDecoder{}
	decodeHdr := func(v string) string {
		if d, err := dec.DecodeHeader(v); err == nil {
			return d
		}
		return v
	}
	isoDate := ""
	if dt, err := msg.Header.Date(); err == nil {
		isoDate = dt.UTC().Format(time.RFC3339)
	}
	plain, htmlText := extractMIMEPart(msg.Header.Get("Content-Type"), msg.Header.Get("Content-Transfer-Encoding"), msg.Body)
	chosen := chooseEmailBody(plain, htmlText, "")
	bodyText, trunc := TruncateUTF8(chosen, maxEmailBodyBytes)
	return EmailDetail{
		Date:      isoDate,
		From:      decodeHdr(msg.Header.Get("From")),
		To:        decodeHdr(msg.Header.Get("To")),
		Subject:   decodeHdr(msg.Header.Get("Subject")),
		BodyText:  bodyText,
		Truncated: trunc,
	}, nil
}

func extractMIMEPart(contentType, transferEncoding string, body io.Reader) (plain string, htmlText string) {
	if contentType == "" {
		contentType = "text/plain; charset=utf-8"
	}
	mt, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		raw, _ := io.ReadAll(io.LimitReader(body, 256*1024))
		return decodeTransfer(raw, transferEncoding), ""
	}
	mt = strings.ToLower(mt)
	if strings.HasPrefix(mt, "multipart/") {
		boundary := params["boundary"]
		if boundary == "" {
			return "", ""
		}
		mr := multipart.NewReader(body, boundary)
		for {
			part, err := mr.NextRawPart()
			if err != nil {
				break
			}
			if isAttachmentDisposition(part.Header.Get("Content-Disposition")) {
				_ = part.Close()
				continue
			}
			sp, sh := extractMIMEPart(part.Header.Get("Content-Type"), part.Header.Get("Content-Transfer-Encoding"), part)
			_ = part.Close()
			plain = mergePartText(plain, sp)
			htmlText = mergePartText(htmlText, sh)
		}
		return plain, htmlText
	}

	raw, _ := io.ReadAll(io.LimitReader(body, 1024*1024))
	decoded := decodeTransfer(raw, transferEncoding)
	switch mt {
	case "text/plain":
		return decoded, ""
	case "text/html":
		return "", decoded
	default:
		return "", ""
	}
}

func isAttachmentDisposition(cd string) bool {
	trimmed := strings.TrimSpace(cd)
	if trimmed == "" {
		return false
	}
	if disp, _, err := mime.ParseMediaType(trimmed); err == nil {
		return strings.EqualFold(disp, "attachment")
	}
	return strings.HasPrefix(strings.ToLower(trimmed), "attachment")
}

func mergePartText(existing, incoming string) string {
	exTrim := strings.TrimSpace(existing)
	inTrim := strings.TrimSpace(incoming)
	if inTrim == "" {
		return existing
	}
	if exTrim == "" || exTrim == inTrim {
		return incoming
	}
	exAN := countAlphaNum(exTrim)
	inAN := countAlphaNum(inTrim)
	if exAN < 10 && inAN >= 10 {
		return incoming
	}
	if inAN < 10 && exAN >= 10 {
		return existing
	}
	return exTrim + "\n" + inTrim
}

func chooseEmailBody(plain, htmlText, snippet string) string {
	plainClean := strings.TrimSpace(invisibleTextReplacer.Replace(plain))
	if plainClean != "" && looksLikeHTML(plainClean) {
		plainClean = StripHTML(plainClean)
	}
	htmlClean := ""
	if strings.TrimSpace(htmlText) != "" {
		htmlClean = StripHTML(htmlText)
	}

	chosen := plainClean
	if htmlClean != "" {
		pAN := countAlphaNum(plainClean)
		hAN := countAlphaNum(htmlClean)
		preferHTML := plainClean == "" ||
			(pAN < 10 && hAN > pAN) ||
			(len(plainClean) < 160 && len(htmlClean) >= len(plainClean)*2 && hAN >= 40) ||
			(len(plainClean) < 300 && len(htmlClean) >= len(plainClean)*3 && hAN > pAN*2) ||
			(!containsDigit(plainClean) && containsDigit(htmlClean) && len(htmlClean) > len(plainClean)+40)
		if preferHTML {
			chosen = htmlClean
		}
	}

	snippetClean := strings.TrimSpace(invisibleTextReplacer.Replace(html.UnescapeString(snippet)))
	if snippetClean != "" {
		cAN := countAlphaNum(chosen)
		sAN := countAlphaNum(snippetClean)
		if chosen == "" || (cAN < 10 && sAN > cAN) {
			chosen = snippetClean
		}
	}
	return chosen
}

func countAlphaNum(s string) int {
	n := 0
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			n++
		}
	}
	return n
}

func containsDigit(s string) bool {
	for _, r := range s {
		if unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

func looksLikeHTML(s string) bool {
	lower := strings.ToLower(s)
	if strings.Contains(lower, "<html") ||
		strings.Contains(lower, "<!doctype") ||
		strings.Contains(lower, "<body") ||
		strings.Contains(lower, "<table") {
		return true
	}
	if strings.Contains(lower, "<div") && strings.Contains(lower, "</div>") {
		return true
	}
	if (strings.Contains(lower, "<p>") || strings.Contains(lower, "<p ")) && strings.Contains(lower, "</p>") {
		return true
	}
	return false
}

func decodeTransfer(raw []byte, enc string) string {
	switch strings.ToLower(strings.TrimSpace(enc)) {
	case "base64":
		cleaned := strings.Map(func(r rune) rune {
			if r == '\r' || r == '\n' || r == ' ' || r == '\t' {
				return -1
			}
			return r
		}, string(raw))
		if b, err := base64.StdEncoding.DecodeString(cleaned); err == nil {
			return string(b)
		}
		if b, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(cleaned, "=")); err == nil {
			return string(b)
		}
	case "quoted-printable":
		if b, err := io.ReadAll(quotedprintable.NewReader(bytes.NewReader(raw))); err == nil {
			return string(b)
		}
		return decodeQuotedPrintableLenient(raw)
	}
	return string(raw)
}

func decodeQuotedPrintableLenient(raw []byte) string {
	var buf bytes.Buffer
	buf.Grow(len(raw))
	for i := 0; i < len(raw); {
		if raw[i] == '=' {
			if i+2 < len(raw) && raw[i+1] == '\r' && raw[i+2] == '\n' {
				i += 3
				continue
			}
			if i+1 < len(raw) && (raw[i+1] == '\n' || raw[i+1] == '\r') {
				i += 2
				continue
			}
			if i+2 < len(raw) {
				if hi, ok1 := fromHexDigit(raw[i+1]); ok1 {
					if lo, ok2 := fromHexDigit(raw[i+2]); ok2 {
						buf.WriteByte((hi << 4) | lo)
						i += 3
						continue
					}
				}
			}
			buf.WriteByte('=')
			i++
			continue
		}
		buf.WriteByte(raw[i])
		i++
	}
	return buf.String()
}

func fromHexDigit(b byte) (byte, bool) {
	switch {
	case b >= '0' && b <= '9':
		return b - '0', true
	case b >= 'A' && b <= 'F':
		return b - 'A' + 10, true
	case b >= 'a' && b <= 'f':
		return b - 'a' + 10, true
	default:
		return 0, false
	}
}

var invisibleTextReplacer = strings.NewReplacer(
	"\u00a0", " ",
	"\u200b", "",
	"\u200c", "",
	"\u200d", "",
	"\ufeff", "",
)

var (
	reStyleBlock  = regexp.MustCompile(`(?is)<style[^>]*>.*?</style>`)
	reScriptBlock = regexp.MustCompile(`(?is)<script[^>]*>.*?</script>`)
	reHeadBlock   = regexp.MustCompile(`(?is)<head[^>]*>.*?</head>`)
	reHTMLComment = regexp.MustCompile(`(?s)<!--.*?-->`)
	reBreakTag    = regexp.MustCompile(`(?is)<(?:br|p|/p|div|/div|tr|/tr|li|/li|h[1-6]|/h[1-6])\b[^>]*>`)
	reHTMLTag     = regexp.MustCompile(`(?s)<[^>]+>`)
	reSpaces      = regexp.MustCompile(`[ \t\r\f\v]+`)
	reMultiNL     = regexp.MustCompile(`\n{3,}`)
)

// StripHTML converts HTML email content into compact readable plain text.
func StripHTML(raw string) string {
	s := reStyleBlock.ReplaceAllString(raw, " ")
	s = reScriptBlock.ReplaceAllString(s, " ")
	s = reHeadBlock.ReplaceAllString(s, " ")
	s = reHTMLComment.ReplaceAllString(s, " ")
	s = reBreakTag.ReplaceAllString(s, "\n")
	s = reHTMLTag.ReplaceAllString(s, " ")
	s = invisibleTextReplacer.Replace(html.UnescapeString(s))
	lines := strings.Split(s, "\n")
	kept := make([]string, 0, len(lines))
	for _, line := range lines {
		clean := strings.TrimSpace(reSpaces.ReplaceAllString(line, " "))
		if clean != "" {
			kept = append(kept, clean)
		}
	}
	out := strings.Join(kept, "\n")
	return strings.TrimSpace(reMultiNL.ReplaceAllString(out, "\n\n"))
}

// TruncateUTF8 caps s to at most maxBytes bytes without splitting a multi-byte UTF-8 rune.
func TruncateUTF8(s string, maxBytes int) (string, bool) {
	if len(s) <= maxBytes {
		return s, false
	}
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return strings.TrimSpace(s[:cut]), true
}

func parseFlexibleTime(raw string, endOfDay bool) (time.Time, error) {
	s := strings.TrimSpace(raw)
	if len(s) == 10 {
		d, err := time.Parse("2006-01-02", s)
		if err != nil {
			return time.Time{}, err
		}
		if endOfDay {
			return d.Add(23*time.Hour + 59*time.Minute + 59*time.Second), nil
		}
		return d, nil
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, nil
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t, nil
	}
	return time.Time{}, fmt.Errorf("expected RFC3339 or YYYY-MM-DD, got %q", raw)
}

// MatchesEmailQuery evaluates Gmail-style boolean queries (OR, AND, parentheses, from:, subject:, -negation, quotes)
// while ignoring non-text Gmail operators (after:, before:, newer_than:, in:, is:, label:, category:, has:, filename:).
func MatchesEmailQuery(query, from, subject, snippet string) bool {
	q := strings.TrimSpace(query)
	if q == "" {
		return true
	}
	tokens := lexGmailQuery(q)
	if len(tokens) == 0 {
		return true
	}
	p := &gmailQueryParser{tokens: tokens}
	node := p.parseOr()
	if node == nil {
		return true
	}
	return node.eval("", strings.ToLower(from), strings.ToLower(subject), strings.ToLower(from+" "+subject+" "+snippet))
}

type qTokKind int

const (
	qTokWord qTokKind = iota
	qTokQuoted
	qTokLParen
	qTokRParen
	qTokLBrace
	qTokRBrace
	qTokOR
	qTokAND
	qTokMinus
)

type qToken struct {
	kind qTokKind
	val  string
}

func lexGmailQuery(s string) []qToken {
	var out []qToken
	i := 0
	for i < len(s) {
		ch := s[i]
		if ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' {
			i++
			continue
		}
		switch ch {
		case '(':
			out = append(out, qToken{kind: qTokLParen, val: "("})
			i++
		case ')':
			out = append(out, qToken{kind: qTokRParen, val: ")"})
			i++
		case '{':
			out = append(out, qToken{kind: qTokLBrace, val: "{"})
			i++
		case '}':
			out = append(out, qToken{kind: qTokRBrace, val: "}"})
			i++
		case '"':
			i++
			start := i
			for i < len(s) && s[i] != '"' {
				i++
			}
			out = append(out, qToken{kind: qTokQuoted, val: s[start:i]})
			if i < len(s) && s[i] == '"' {
				i++
			}
		case '-':
			out = append(out, qToken{kind: qTokMinus, val: "-"})
			i++
		default:
			start := i
			for i < len(s) {
				c := s[i]
				if c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '(' || c == ')' || c == '{' || c == '}' || c == '"' {
					break
				}
				i++
				if c == ':' {
					// Stop at colon so `from:(a OR b)` and `from:"Bank BCA"` split cleanly into prefix + operand.
					break
				}
			}
			word := s[start:i]
			switch {
			case word == "OR" || strings.EqualFold(word, "OR"):
				out = append(out, qToken{kind: qTokOR, val: word})
			case word == "AND" || strings.EqualFold(word, "AND"):
				out = append(out, qToken{kind: qTokAND, val: word})
			default:
				out = append(out, qToken{kind: qTokWord, val: word})
			}
		}
	}
	return out
}

type qNodeKind int

const (
	qNodeTrue qNodeKind = iota
	qNodeTerm
	qNodeAnd
	qNodeOr
	qNodeNot
	qNodeScope
)

type queryNode struct {
	kind  qNodeKind
	text  string
	scope string
	left  *queryNode
	right *queryNode
}

func (n *queryNode) eval(inheritedScope, fromLow, subjLow, allLow string) bool {
	if n == nil {
		return true
	}
	switch n.kind {
	case qNodeTrue:
		return true
	case qNodeNot:
		return !n.left.eval(inheritedScope, fromLow, subjLow, allLow)
	case qNodeAnd:
		return n.left.eval(inheritedScope, fromLow, subjLow, allLow) && n.right.eval(inheritedScope, fromLow, subjLow, allLow)
	case qNodeOr:
		return n.left.eval(inheritedScope, fromLow, subjLow, allLow) || n.right.eval(inheritedScope, fromLow, subjLow, allLow)
	case qNodeScope:
		return n.left.eval(n.scope, fromLow, subjLow, allLow)
	case qNodeTerm:
		needle := strings.ToLower(strings.TrimSpace(n.text))
		if needle == "" {
			return true
		}
		switch inheritedScope {
		case "from":
			return strings.Contains(fromLow, needle)
		case "subject":
			return strings.Contains(subjLow, needle)
		default:
			return strings.Contains(allLow, needle)
		}
	default:
		return true
	}
}

type gmailQueryParser struct {
	tokens []qToken
	pos    int
}

func (p *gmailQueryParser) peek() (qToken, bool) {
	if p.pos >= len(p.tokens) {
		return qToken{}, false
	}
	return p.tokens[p.pos], true
}

func (p *gmailQueryParser) next() (qToken, bool) {
	if p.pos >= len(p.tokens) {
		return qToken{}, false
	}
	t := p.tokens[p.pos]
	p.pos++
	return t, true
}

func isIgnoredGmailOperator(prefix string) bool {
	switch strings.ToLower(prefix) {
	case "after:", "before:", "newer_than:", "older_than:", "in:", "is:", "label:", "category:", "has:", "filename:", "to:", "cc:", "bcc:", "deliveredto:", "list:", "size:", "larger:", "smaller:":
		return true
	default:
		return false
	}
}

func (p *gmailQueryParser) parseOr() *queryNode {
	left := p.parseAnd()
	for {
		tok, ok := p.peek()
		if !ok || tok.kind != qTokOR {
			break
		}
		p.next()
		right := p.parseAnd()
		if right == nil {
			break
		}
		if left == nil {
			left = right
		} else {
			left = &queryNode{kind: qNodeOr, left: left, right: right}
		}
	}
	return left
}

func (p *gmailQueryParser) parseAnd() *queryNode {
	var left *queryNode
	for {
		tok, ok := p.peek()
		if !ok || tok.kind == qTokRParen || tok.kind == qTokRBrace || tok.kind == qTokOR {
			break
		}
		if tok.kind == qTokAND {
			p.next()
			continue
		}
		right := p.parseFactor()
		if right == nil {
			break
		}
		if left == nil {
			left = right
		} else {
			left = &queryNode{kind: qNodeAnd, left: left, right: right}
		}
	}
	return left
}

func (p *gmailQueryParser) parseBraceOr() *queryNode {
	var left *queryNode
	for {
		tok, ok := p.peek()
		if !ok || tok.kind == qTokRBrace {
			break
		}
		if tok.kind == qTokOR || tok.kind == qTokAND {
			p.next()
			continue
		}
		right := p.parseFactor()
		if right == nil {
			break
		}
		if left == nil {
			left = right
		} else {
			left = &queryNode{kind: qNodeOr, left: left, right: right}
		}
	}
	return left
}

func (p *gmailQueryParser) parseFactor() *queryNode {
	tok, ok := p.peek()
	if !ok {
		return nil
	}
	if tok.kind == qTokMinus {
		p.next()
		sub := p.parseFactor()
		if sub == nil || sub.kind == qNodeTrue {
			return &queryNode{kind: qNodeTrue}
		}
		return &queryNode{kind: qNodeNot, left: sub}
	}
	if tok.kind == qTokLParen {
		p.next()
		inner := p.parseOr()
		if closeTok, ok := p.peek(); ok && closeTok.kind == qTokRParen {
			p.next()
		}
		if inner == nil {
			return &queryNode{kind: qNodeTrue}
		}
		return inner
	}
	if tok.kind == qTokLBrace {
		p.next()
		inner := p.parseBraceOr()
		if closeTok, ok := p.peek(); ok && closeTok.kind == qTokRBrace {
			p.next()
		}
		if inner == nil {
			return &queryNode{kind: qNodeTrue}
		}
		return inner
	}
	if tok.kind == qTokQuoted {
		p.next()
		return &queryNode{kind: qNodeTerm, text: tok.val}
	}
	if tok.kind == qTokWord {
		p.next()
		low := strings.ToLower(tok.val)
		if isIgnoredGmailOperator(low) {
			if nextTok, ok := p.peek(); ok && nextTok.kind != qTokRParen && nextTok.kind != qTokRBrace && nextTok.kind != qTokOR && nextTok.kind != qTokAND {
				_ = p.parseFactor()
			}
			return &queryNode{kind: qNodeTrue}
		}
		if low == "from:" || low == "subject:" {
			scope := strings.TrimSuffix(low, ":")
			sub := p.parseFactor()
			if sub == nil {
				return &queryNode{kind: qNodeTrue}
			}
			return &queryNode{kind: qNodeScope, scope: scope, left: sub}
		}
		return &queryNode{kind: qNodeTerm, text: tok.val}
	}
	p.next()
	return &queryNode{kind: qNodeTrue}
}
