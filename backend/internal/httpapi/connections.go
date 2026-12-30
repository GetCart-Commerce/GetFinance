package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/auth"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/connectors"
)

const connOAuthStateCookie = "gf_conn_oauth_state"

func (s *Server) handleConnectorsCatalog(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.authorizeLedger(w, r, "viewer", "read"); !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"providers": s.connSvc.Catalog(),
	})
}

func (s *Server) handleListConnections(w http.ResponseWriter, r *http.Request) {
	lid, ok := s.authorizeLedger(w, r, "viewer", "read")
	if !ok {
		return
	}
	items, err := s.connSvc.ListConnections(r.Context(), currentUser(r).ID, lid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"connections": items})
}

func (s *Server) handleCreateConnection(w http.ResponseWriter, r *http.Request) {
	lid, ok := s.authorizeLedger(w, r, "editor", "write")
	if !ok {
		return
	}
	var in struct {
		Provider     string                 `json:"provider"`
		AuthType     string                 `json:"auth_type"`
		AccountLabel string                 `json:"account_label"`
		Credentials  connectors.Credentials `json:"credentials"`
		Scopes       []string               `json:"scopes"`
		Config       map[string]any         `json:"config"`
		TestOnSave   *bool                  `json:"test_on_save"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}

	providerID := connectors.NormalizeProviderID(in.Provider)
	prov, exists := s.connSvc.Registry().Get(providerID)
	if !exists {
		writeError(w, http.StatusBadRequest, "unknown connector provider")
		return
	}

	authType := strings.ToLower(strings.TrimSpace(in.AuthType))
	if authType == "" {
		authType = prov.Metadata().AuthType
	}

	if authType == "oauth2" {
		if currentAPIKey(r) != nil {
			writeError(w, http.StatusForbidden, "OAuth2 connection setup requires an interactive browser session")
			return
		}
		oauthProv, ok := prov.(connectors.OAuthProvider)
		if !ok || !oauthProv.OAuthConfigured() {
			writeError(w, http.StatusNotImplemented, "OAuth2 is not configured on this server for "+prov.Metadata().DisplayName)
			return
		}
		nonce, err := auth.RandomToken(16)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to generate oauth state")
			return
		}
		state := nonce + ":" + lid.String()
		http.SetCookie(w, &http.Cookie{
			Name:     connOAuthStateCookie,
			Value:    state,
			Path:     "/",
			HttpOnly: true,
			Secure:   s.cfg.CookieSecure,
			SameSite: http.SameSiteLaxMode,
			MaxAge:   600,
		})
		redirectURI := strings.TrimRight(s.cfg.AppURL, "/") + "/api/v1/connectors/oauth/" + providerID + "/callback"
		authURL, err := oauthProv.BuildAuthURL(redirectURI, state)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"auth_url": authURL,
			"provider": providerID,
		})
		return
	}

	testOnSave := false
	if in.TestOnSave != nil {
		testOnSave = *in.TestOnSave
	}
	conn, err := s.connSvc.CreateOrUpdateConnection(r.Context(), currentUser(r).ID, lid, connectors.CreateConnectionInput{
		Provider:     providerID,
		AuthType:     authType,
		AccountLabel: in.AccountLabel,
		Credentials:  in.Credentials,
		Scopes:       in.Scopes,
		Config:       in.Config,
		TestOnSave:   testOnSave,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"connection": conn})
}

func (s *Server) handleConnectorOAuthCallback(w http.ResponseWriter, r *http.Request) {
	providerID := connectors.NormalizeProviderID(chi.URLParam(r, "provider"))
	prov, ok := s.connSvc.Registry().Get(providerID)
	if !ok {
		writeError(w, http.StatusNotFound, "unknown connector provider")
		return
	}
	oauthProv, ok := prov.(connectors.OAuthProvider)
	if !ok || !oauthProv.OAuthConfigured() {
		writeError(w, http.StatusNotImplemented, "OAuth2 is not configured for "+providerID)
		return
	}

	stCookie, err := r.Cookie(connOAuthStateCookie)
	gotState := r.URL.Query().Get("state")
	if err != nil || stCookie.Value == "" || stCookie.Value != gotState {
		writeError(w, http.StatusBadRequest, "invalid connector oauth state")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: connOAuthStateCookie, Value: "", Path: "/", HttpOnly: true, MaxAge: -1})

	parts := strings.SplitN(gotState, ":", 2)
	if len(parts) != 2 {
		writeError(w, http.StatusBadRequest, "malformed oauth state")
		return
	}
	lid, err := uuid.Parse(parts[1])
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid ledger id in oauth state")
		return
	}
	u := currentUser(r)
	if _, err := s.ledgerSvc.RequireRole(r.Context(), lid, u.ID, "editor"); err != nil {
		writeError(w, http.StatusForbidden, "access denied for ledger")
		return
	}

	code := r.URL.Query().Get("code")
	if strings.TrimSpace(code) == "" {
		writeError(w, http.StatusBadRequest, "missing authorization code")
		return
	}
	redirectURI := strings.TrimRight(s.cfg.AppURL, "/") + "/api/v1/connectors/oauth/" + providerID + "/callback"
	label, creds, scopes, err := oauthProv.ExchangeCode(r.Context(), code, redirectURI)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	if _, err := s.connSvc.CreateOrUpdateConnection(r.Context(), u.ID, lid, connectors.CreateConnectionInput{
		Provider:     providerID,
		AuthType:     "oauth2",
		AccountLabel: label,
		Credentials:  creds,
		Scopes:       scopes,
	}); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	http.Redirect(w, r, "/?tab=connections&connected="+providerID, http.StatusFound)
}

func (s *Server) handleTestConnection(w http.ResponseWriter, r *http.Request) {
	lid, ok := s.authorizeLedger(w, r, "editor", "write")
	if !ok {
		return
	}
	cid, err := uuid.Parse(chi.URLParam(r, "connID"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid connection id")
		return
	}
	conn, err := s.connSvc.TestConnection(r.Context(), currentUser(r).ID, lid, cid)
	if err != nil {
		if errors.Is(err, connectors.ErrConnectionNotFound) {
			writeError(w, http.StatusNotFound, "connection not found")
			return
		}
		writeJSON(w, http.StatusBadGateway, map[string]any{"connection": conn, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"connection": conn})
}

func (s *Server) handleDeleteConnection(w http.ResponseWriter, r *http.Request) {
	lid, ok := s.authorizeLedger(w, r, "editor", "write")
	if !ok {
		return
	}
	cid, err := uuid.Parse(chi.URLParam(r, "connID"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid connection id")
		return
	}
	if err := s.connSvc.DeleteConnection(r.Context(), currentUser(r).ID, lid, cid); err != nil {
		if errors.Is(err, connectors.ErrConnectionNotFound) {
			writeError(w, http.StatusNotFound, "connection not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}
