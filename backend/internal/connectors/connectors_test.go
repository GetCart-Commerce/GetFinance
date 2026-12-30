package connectors_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/auth"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/connectors"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/db"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/ledger"
)

func setupConnectorsDB(t *testing.T) (*pgxpool.Pool, *auth.Service, *ledger.Service) {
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
	_, _ = adminPool.Exec(ctx, `CREATE DATABASE getfinance_test_connectors`)
	adminPool.Close()

	pkgDSN := strings.Replace(adminDSN, "/getfinance_test", "/getfinance_test_connectors", 1)
	if pkgDSN == adminDSN {
		pkgDSN = adminDSN
	}
	pool, err := db.Open(ctx, pkgDSN)
	if err != nil {
		t.Fatalf("connect connectors test postgres: %v", err)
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
		t.Fatalf("auth init: %v", err)
	}
	return pool, authSvc, ledger.NewService(pool)
}

func TestEncryptedStorageAndTenantIsolation(t *testing.T) {
	pool, authSvc, ledgerSvc := setupConnectorsDB(t)
	ctx := context.Background()

	alice, _, err := authSvc.RegisterUser(ctx, "alice-conn@example.com", "Alice", "strongpass123", ledgerSvc.ProvisionPersonalLedger)
	if err != nil {
		t.Fatal(err)
	}
	bob, _, err := authSvc.RegisterUser(ctx, "bob-conn@example.com", "Bob", "strongpass123", ledgerSvc.ProvisionPersonalLedger)
	if err != nil {
		t.Fatal(err)
	}
	aliceLedgers, _ := ledgerSvc.ListUserLedgers(ctx, alice.ID)
	bobLedgers, _ := ledgerSvc.ListUserLedgers(ctx, bob.ID)
	aliceLID := aliceLedgers[0].ID
	bobLID := bobLedgers[0].ID

	svc := connectors.NewService(pool, authSvc, connectors.NewDefaultRegistry(connectors.RegistryConfig{}))
	secretPW := "abcd efgh ijkl mnop"

	conn, err := svc.CreateOrUpdateConnection(ctx, alice.ID, aliceLID, connectors.CreateConnectionInput{
		Provider:     "gmail",
		AuthType:     "app_password",
		AccountLabel: "alice@gmail.com",
		Credentials: connectors.Credentials{
			Email:       "alice@gmail.com",
			AppPassword: secretPW,
		},
	})
	if err != nil {
		t.Fatalf("create connection: %v", err)
	}

	// Verify serialized Connection JSON never exposes password
	pubBytes, _ := json.Marshal(conn)
	if strings.Contains(string(pubBytes), "abcd") || strings.Contains(string(pubBytes), "mnop") {
		t.Fatalf("public connection JSON leaked secret: %s", string(pubBytes))
	}

	// Verify DB row stores AES-256-GCM ciphertext without plaintext password
	var encBytes []byte
	if err := pool.QueryRow(ctx, `SELECT encrypted_credentials FROM connections WHERE id = $1`, conn.ID).Scan(&encBytes); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(encBytes, []byte("abcd")) || bytes.Contains(encBytes, []byte("alice@gmail.com")) {
		t.Fatalf("encrypted_credentials contained plaintext data")
	}

	// Bob cannot list, get, or delete Alice's connection even if passing Alice's ledger ID
	bobConns, err := svc.ListConnections(ctx, bob.ID, aliceLID)
	if err != nil || len(bobConns) != 0 {
		t.Fatalf("expected 0 connections for Bob on Alice ledger, got %d (%v)", len(bobConns), err)
	}
	if _, err := svc.GetConnection(ctx, bob.ID, aliceLID, conn.ID); err == nil {
		t.Fatalf("expected error when Bob gets Alice connection")
	}
	if err := svc.DeleteConnection(ctx, bob.ID, bobLID, conn.ID); err == nil {
		t.Fatalf("expected error when Bob deletes Alice connection")
	}
}

func TestCatalogActiveAndComingSoon(t *testing.T) {
	reg := connectors.NewDefaultRegistry(connectors.RegistryConfig{})
	cat := reg.Catalog()
	if len(cat) != 3 {
		t.Fatalf("expected 3 catalog providers, got %d", len(cat))
	}
	if cat[0].ID != "gmail" || cat[0].Status != "active" {
		t.Fatalf("expected gmail active first, got %+v", cat[0])
	}
	if cat[0].AuthMethods[1].AuthType != "oauth2" || cat[0].AuthMethods[1].Available {
		t.Fatalf("expected oauth2 unavailable without client credentials")
	}
	if cat[1].Status != "coming_soon" || cat[2].Status != "coming_soon" {
		t.Fatalf("expected placeholder providers coming_soon, got %+v %+v", cat[1], cat[2])
	}

	regWithOAuth := connectors.NewDefaultRegistry(connectors.RegistryConfig{
		GoogleClientID:     "cid",
		GoogleClientSecret: "csec",
	})
	cat2 := regWithOAuth.Catalog()
	if !cat2[0].AuthMethods[1].Available {
		t.Fatalf("expected oauth2 available when client ID & secret are set")
	}
}

func TestMockGmailOAuthSearchReadRefreshAndRateLimit(t *testing.T) {
	pool, authSvc, ledgerSvc := setupConnectorsDB(t)
	ctx := context.Background()

	user, _, err := authSvc.RegisterUser(ctx, "gmail-test@example.com", "User", "strongpass123", ledgerSvc.ProvisionPersonalLedger)
	if err != nil {
		t.Fatal(err)
	}
	ledgers, _ := ledgerSvc.ListUserLedgers(ctx, user.ID)
	lid := ledgers[0].ID

	var searchHits atomic.Int32
	var refreshHits atomic.Int32
	longPadding := strings.Repeat("Item line detail Rp 10.000. ", 250) // > 4KB to test truncation

	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		refreshHits.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "fresh-access-token",
			"token_type":   "Bearer",
			"expires_in":   3600,
		})
	})
	mux.HandleFunc("/gmail/profile", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fresh-access-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"emailAddress": "user@gmail.com"})
	})
	mux.HandleFunc("/gmail/messages", func(w http.ResponseWriter, r *http.Request) {
		// Simulate Gmail 429 rate-limit on first call to verify retry backoff
		if searchHits.Add(1) == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":"rateLimitExceeded"}`))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"messages": []map[string]string{{"id": "msg-bca-1"}},
		})
	})
	mux.HandleFunc("/gmail/messages/msg-bca-1", func(w http.ResponseWriter, r *http.Request) {
		format := r.URL.Query().Get("format")
		if format == "metadata" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":           "msg-bca-1",
				"snippet":      "Transaksi QRIS Kopi Kenangan Rp 45.000",
				"internalDate": "1765929600000",
				"payload": map[string]any{
					"headers": []map[string]string{
						{"name": "From", "value": "BCA <bca@bca.co.id>"},
						{"name": "Subject", "value": "Notifikasi Transaksi QRIS"},
					},
				},
			})
			return
		}
		htmlDoc := fmt.Sprintf("<html><head><style>body{color:red}</style></head><body><script>bad()</script><p>Pembayaran <b>Kopi Kenangan</b> Rp 45.000 berhasil.</p><p>%s</p></body></html>", longPadding)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":           "msg-bca-1",
			"internalDate": "1765929600000",
			"payload": map[string]any{
				"mimeType": "multipart/alternative",
				"headers": []map[string]string{
					{"name": "From", "value": "BCA <bca@bca.co.id>"},
					{"name": "Subject", "value": "Notifikasi Transaksi QRIS"},
				},
				"parts": []map[string]any{
					{
						"mimeType": "text/html",
						"body": map[string]string{
							"data": encodeBase64URLTest(htmlDoc),
						},
					},
				},
			},
		})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	reg := connectors.NewRegistry()
	reg.Register(connectors.NewGmailProvider(connectors.GmailConfig{
		ClientID:     "cid",
		ClientSecret: "csec",
		APIBaseURL:   srv.URL + "/gmail",
		TokenURL:     srv.URL + "/token",
		PaceInterval: -1, // speed up unit test
	}))
	svc := connectors.NewService(pool, authSvc, reg)

	// Store already-expired token so RefreshIfNeeded triggers automatically
	conn, err := svc.CreateOrUpdateConnection(ctx, user.ID, lid, connectors.CreateConnectionInput{
		Provider:     "gmail",
		AuthType:     "oauth2",
		AccountLabel: "user@gmail.com",
		Credentials: connectors.Credentials{
			Email:        "user@gmail.com",
			AccessToken:  "stale-token",
			RefreshToken: "refresh-123",
			ExpiresAt:    time.Now().Add(-10 * time.Minute),
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	tested, err := svc.TestConnection(ctx, user.ID, lid, conn.ID)
	if err != nil || tested.Status != "connected" {
		t.Fatalf("expected TestConnection to refresh and connect, got %+v err=%v", tested, err)
	}
	if refreshHits.Load() != 1 {
		t.Fatalf("expected 1 token refresh, got %d", refreshHits.Load())
	}

	// Search emails (exercises 429 retry)
	res, _, err := svc.ExecuteTool(ctx, user.ID, lid, nil, "gmail_search_emails", json.RawMessage(`{"query":"BCA","after_iso":"2026-12-15","max_results":10}`))
	if err != nil {
		t.Fatalf("gmail_search_emails failed: %v", err)
	}
	outMap := res.(map[string]any)
	if outMap["count"] != 1 {
		t.Fatalf("expected 1 email, got %+v", outMap)
	}

	// Read email (exercises HTML stripping + 4 KB cap)
	readRes, _, err := svc.ExecuteTool(ctx, user.ID, lid, nil, "gmail_read_email", json.RawMessage(`{"message_id":"msg-bca-1"}`))
	if err != nil {
		t.Fatalf("gmail_read_email failed: %v", err)
	}
	detail := readRes.(connectors.EmailDetail)
	if strings.Contains(detail.BodyText, "<style>") || strings.Contains(detail.BodyText, "bad()") || strings.Contains(detail.BodyText, "<b>") {
		t.Fatalf("HTML noise not stripped: %s", detail.BodyText)
	}
	if !strings.Contains(detail.BodyText, "Kopi Kenangan") {
		t.Fatalf("expected parsed merchant text, got: %s", detail.BodyText)
	}
	if !detail.Truncated || len(detail.BodyText) > 4096 {
		t.Fatalf("expected body capped at 4096 bytes with truncated=true, len=%d truncated=%v", len(detail.BodyText), detail.Truncated)
	}

	// Batch read emails (exercises gmail_read_emails + 2 KB batch cap)
	batchReadRes, _, err := svc.ExecuteTool(ctx, user.ID, lid, nil, "gmail_read_emails", json.RawMessage(`{"message_ids":["msg-bca-1","msg-bca-1"]}`))
	if err != nil {
		t.Fatalf("gmail_read_emails failed: %v", err)
	}
	batchMap := batchReadRes.(map[string]any)
	if batchMap["count"] != 1 {
		t.Fatalf("expected 1 deduplicated email in batch, got %+v", batchMap)
	}
	batchList := batchMap["emails"].([]connectors.EmailDetail)
	if len(batchList[0].BodyText) > 2048 || !batchList[0].Truncated {
		t.Fatalf("expected batch body capped at 2048 bytes, got len=%d truncated=%v", len(batchList[0].BodyText), batchList[0].Truncated)
	}
}

func TestRFC822AndQueryHelpers(t *testing.T) {
	raw := "From: GoPay <noreply@gopay.co.id>\r\n" +
		"Subject: Pembayaran Berhasil\r\n" +
		"Content-Type: text/html; charset=utf-8\r\n\r\n" +
		"<div>Total bayar <b>Rp 35.000</b> di Indomaret</div>"

	parsed, err := connectors.ParseRFC822Email([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(parsed.BodyText, "Total bayar Rp 35.000 di Indomaret") {
		t.Fatalf("unexpected body: %q", parsed.BodyText)
	}
	if !connectors.MatchesEmailQuery("BCA OR GoPay", "GoPay <noreply@gopay.co.id>", "Pembayaran", "") {
		t.Fatalf("expected OR query to match GoPay")
	}
	if connectors.MatchesEmailQuery("from:bca.co.id", "GoPay <noreply@gopay.co.id>", "Pembayaran", "") {
		t.Fatalf("did not expect from:bca.co.id to match GoPay")
	}
	// Complex Gmail queries: scoped parentheses, AND, newer_than:, after:, negation
	if !connectors.MatchesEmailQuery("from:(bca OR cimb) (transaksi OR payment) newer_than:7d -promo", "BCA <alert@bca.co.id>", "Notifikasi Transaksi QRIS", "") {
		t.Fatalf("expected scoped from:(...) + newer_than + -promo query to match BCA")
	}
	if connectors.MatchesEmailQuery("from:(bca OR cimb) (transaksi OR payment) newer_than:7d -promo", "BCA <alert@bca.co.id>", "Promo Transaksi BCA", "") {
		t.Fatalf("expected -promo negation to exclude Promo subject")
	}
	if !connectors.MatchesEmailQuery("BCA AND QRIS after:2026/12/10", "BCA <alert@bca.co.id>", "Pembayaran QRIS berhasil", "") {
		t.Fatalf("expected AND + after: operator query to match")
	}
	if connectors.MatchesEmailQuery("BCA AND QRIS", "BCA <alert@bca.co.id>", "Mutasi Rekening", "") {
		t.Fatalf("did not expect BCA AND QRIS to match without QRIS")
	}
	_ = uuid.Nil
}

func TestParseRFC822BCACreditCardDashPlainFallback(t *testing.T) {
	raw := strings.Join([]string{
		"From: Credit Card BCA <kartukreditbca@bca.co.id>",
		"Subject: Credit Card Transaction Notification",
		`Content-Type: multipart/mixed; boundary="outer_mix"`,
		"",
		"--outer_mix",
		`Content-Type: multipart/related; boundary="inner_rel"`,
		"",
		"--inner_rel",
		`Content-Type: multipart/alternative; boundary="inner_alt"`,
		"",
		"--inner_alt",
		"Content-Type: text/plain; charset=utf-8",
		"Content-Transfer-Encoding: 7bit",
		"",
		"-",
		"--inner_alt",
		"Content-Type: text/html;charset=utf-8",
		"Content-Transfer-Encoding: quoted-printable",
		"",
		"<html><head><style>.h{color:blue}</style></head><body><!-- MSO comment=20=",
		"hidden text --><table><tr><td class=3D\"lbl\">Nomor Kartu</td><td>:</td><td>=",
		"4111 XXXX XXXX 1234</td></tr><tr><td>Merchant&nbsp;</td><td>:</td><td>SA=",
		"MPLE COFFEE SHOP</td></tr><tr><td>Nominal Transaksi</td><td>:</td><td>Rp&n=",
		"bsp;125.000</td></tr></table></body></html>",
		"--inner_alt--",
		"--inner_rel--",
		"--outer_mix",
		"Content-Type: text/plain; charset=utf-8; name=\"note.txt\"",
		`Content-Disposition: attachment; filename="note.txt"`,
		"",
		"ATTACHMENT_IGNORE_ME",
		"--outer_mix--",
		"",
	}, "\r\n")

	parsed, err := connectors.ParseRFC822Email([]byte(raw))
	if err != nil {
		t.Fatalf("ParseRFC822Email failed: %v", err)
	}
	if parsed.BodyText == "-" {
		t.Fatalf("expected HTML fallback instead of '-' placeholder")
	}
	if !strings.Contains(parsed.BodyText, "SAMPLE COFFEE SHOP") || !strings.Contains(parsed.BodyText, "Rp 125.000") {
		t.Fatalf("expected merchant and amount in extracted body, got: %q", parsed.BodyText)
	}
	if strings.Contains(parsed.BodyText, "hidden text") || strings.Contains(parsed.BodyText, "ATTACHMENT_IGNORE_ME") {
		t.Fatalf("expected comments and attachments to be excluded, got: %q", parsed.BodyText)
	}
	if parsed.Truncated {
		t.Fatalf("did not expect small receipt body to be marked truncated")
	}
}

func TestParseRFC822StubAndMalformedQuotedPrintable(t *testing.T) {
	// Case A: Short stub text/plain ("Please view in HTML") + rich HTML table
	stubRaw := strings.Join([]string{
		"From: Bank Alert <alert@example.com>",
		"Subject: Transaction Alert",
		`Content-Type: multipart/alternative; boundary="stub_alt"`,
		"",
		"--stub_alt",
		"Content-Type: text/plain; charset=utf-8",
		"",
		"Please view this email in an HTML-compatible client.",
		"--stub_alt",
		"Content-Type: text/html; charset=utf-8",
		"",
		"<p>Dear Customer, thank you for using your card.</p><table><tr><td>Card Number</td><td>4111 XXXX XXXX 1234</td></tr><tr><td>Merchant</td><td>SYNTHETIC MART</td></tr><tr><td>Transaction Date</td><td>2026-12-17 19:54 WIB</td></tr><tr><td>Total</td><td>Rp 250.000</td></tr></table>",
		"--stub_alt--",
		"",
	}, "\r\n")
	stubParsed, err := connectors.ParseRFC822Email([]byte(stubRaw))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stubParsed.BodyText, "SYNTHETIC MART") || !strings.Contains(stubParsed.BodyText, "Rp 250.000") {
		t.Fatalf("expected HTML fallback for stub text/plain, got: %q", stubParsed.BodyText)
	}

	// Case B: Rich text/plain comparable to text/html preserves text/plain
	richPlainRaw := strings.Join([]string{
		"From: Store <receipt@example.com>",
		"Subject: Receipt",
		`Content-Type: multipart/alternative; boundary="rich_alt"`,
		"",
		"--rich_alt",
		"Content-Type: text/plain; charset=utf-8",
		"",
		"Plain merchant: BOOKSTORE ABC, Total: Rp 85.000, Date: 2026-12-17, Ref: 998877, Method: Debit Card, Status: Paid",
		"--rich_alt",
		"Content-Type: text/html; charset=utf-8",
		"",
		"<div>HTML merchant: BOOKSTORE ABC, Total: Rp 85.000, Date: 2026-12-17, Ref: 998877, Method: Debit Card, Status: Paid</div>",
		"--rich_alt--",
		"",
	}, "\r\n")
	richParsed, err := connectors.ParseRFC822Email([]byte(richPlainRaw))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(richParsed.BodyText, "Plain merchant: BOOKSTORE ABC") {
		t.Fatalf("expected rich text/plain to be preserved, got: %q", richParsed.BodyText)
	}

	// Case C: Malformed quoted-printable with unescaped '=' in URL alongside valid '=3D' and soft break
	qpRaw := strings.Join([]string{
		"From: Bank <alert@example.com>",
		"Subject: Alert",
		"Content-Type: text/html; charset=utf-8",
		"Content-Transfer-Encoding: quoted-printable",
		"",
		"<p class=3D\"box\">Merchant: BAKERY=20XYZ</p><p>Amount: Rp&nbsp;55.0=",
		"00</p><p>Link: https://example.com/?a=1&b=2</p>",
		"",
	}, "\r\n")
	qpParsed, err := connectors.ParseRFC822Email([]byte(qpRaw))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(qpParsed.BodyText, "BAKERY XYZ") || !strings.Contains(qpParsed.BodyText, "Rp 55.000") || !strings.Contains(qpParsed.BodyText, "https://example.com/?a=1&b=2") {
		t.Fatalf("expected lenient QP decoding to preserve details, got: %q", qpParsed.BodyText)
	}

	// Case D: Raw HTML sent inside text/plain part
	htmlInPlainRaw := strings.Join([]string{
		"From: Bank <alert@example.com>",
		"Subject: Transfer",
		"Content-Type: text/plain; charset=utf-8",
		"",
		"<html><body><p>Transfer <b>WARUNG SYN</b> Rp 15.000</p></body></html>",
		"",
	}, "\r\n")
	htmlInPlainParsed, err := connectors.ParseRFC822Email([]byte(htmlInPlainRaw))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(htmlInPlainParsed.BodyText, "<html>") || !strings.Contains(htmlInPlainParsed.BodyText, "WARUNG SYN") {
		t.Fatalf("expected HTML tags inside text/plain to be stripped, got: %q", htmlInPlainParsed.BodyText)
	}
}

func TestOAuthReadEmailDashPlainFallback(t *testing.T) {
	pool, authSvc, ledgerSvc := setupConnectorsDB(t)
	ctx := context.Background()

	user, _, err := authSvc.RegisterUser(ctx, "oauth-cc@example.com", "User", "strongpass123", ledgerSvc.ProvisionPersonalLedger)
	if err != nil {
		t.Fatal(err)
	}
	ledgers, _ := ledgerSvc.ListUserLedgers(ctx, user.ID)
	lid := ledgers[0].ID

	mux := http.NewServeMux()
	mux.HandleFunc("/gmail/messages/msg-bca-cc-1", func(w http.ResponseWriter, r *http.Request) {
		htmlDoc := `<html><body><!-- comment --><table><tr><td>Merchant</td><td>:</td><td>SYNTHETIC ROASTERY</td></tr><tr><td>Nominal</td><td>:</td><td>Rp&nbsp;125.000</td></tr></table></body></html>`
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":           "msg-bca-cc-1",
			"internalDate": "1765929600000",
			"payload": map[string]any{
				"mimeType": "multipart/related",
				"headers": []map[string]string{
					{"name": "From", "value": "kartukreditbca@bca.co.id"},
					{"name": "Subject", "value": "Credit Card Transaction Notification"},
				},
				"parts": []map[string]any{
					{
						"mimeType": "multipart/alternative",
						"parts": []map[string]any{
							{
								"mimeType": "text/plain",
								"body":     map[string]string{"data": encodeBase64URLTest("-")},
							},
							{
								"mimeType": "text/html",
								"body":     map[string]string{"data": encodeBase64URLTest(htmlDoc)},
							},
						},
					},
					{
						"mimeType": "text/plain",
						"headers": []map[string]string{
							{"name": "Content-Disposition", "value": `attachment; filename="ignored.txt"`},
						},
						"body": map[string]string{"data": encodeBase64URLTest("ATTACHMENT_IGNORE_ME")},
					},
				},
			},
		})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	reg := connectors.NewRegistry()
	reg.Register(connectors.NewGmailProvider(connectors.GmailConfig{
		ClientID:     "cid",
		ClientSecret: "csec",
		APIBaseURL:   srv.URL + "/gmail",
		TokenURL:     srv.URL + "/token",
		PaceInterval: -1,
	}))
	svc := connectors.NewService(pool, authSvc, reg)

	_, err = svc.CreateOrUpdateConnection(ctx, user.ID, lid, connectors.CreateConnectionInput{
		Provider:     "gmail",
		AuthType:     "oauth2",
		AccountLabel: "user@gmail.com",
		Credentials: connectors.Credentials{
			Email:       "user@gmail.com",
			AccessToken: "valid-token",
			ExpiresAt:   time.Now().Add(time.Hour),
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	res, _, err := svc.ExecuteTool(ctx, user.ID, lid, nil, "gmail_read_email", json.RawMessage(`{"message_id":"msg-bca-cc-1"}`))
	if err != nil {
		t.Fatalf("gmail_read_email failed: %v", err)
	}
	detail := res.(connectors.EmailDetail)
	if detail.BodyText == "-" {
		t.Fatalf("expected OAuth2 reader to fall back to HTML instead of '-'")
	}
	if !strings.Contains(detail.BodyText, "SYNTHETIC ROASTERY") || !strings.Contains(detail.BodyText, "Rp 125.000") {
		t.Fatalf("expected merchant and amount from HTML, got: %q", detail.BodyText)
	}
	if strings.Contains(detail.BodyText, "ATTACHMENT_IGNORE_ME") {
		t.Fatalf("expected attachment part to be skipped, got: %q", detail.BodyText)
	}
}

func encodeBase64URLTest(s string) string {
	// URL-safe base64 without padding, matching Gmail REST API
	const table = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	var b strings.Builder
	data := []byte(s)
	for i := 0; i < len(data); i += 3 {
		var val uint32
		rem := len(data) - i
		val |= uint32(data[i]) << 16
		if rem > 1 {
			val |= uint32(data[i+1]) << 8
		}
		if rem > 2 {
			val |= uint32(data[i+2])
		}
		b.WriteByte(table[(val>>18)&0x3f])
		b.WriteByte(table[(val>>12)&0x3f])
		if rem > 1 {
			b.WriteByte(table[(val>>6)&0x3f])
		}
		if rem > 2 {
			b.WriteByte(table[val&0x3f])
		}
	}
	return b.String()
}
