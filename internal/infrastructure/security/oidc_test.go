package security

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/ha1baraOnly/komga-next/internal/config"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

type oidcTestProvider struct {
	server         *httptest.Server
	privateKey     *rsa.PrivateKey
	kid            string
	clientID       string
	tokenClaims    map[string]any
	userInfoClaims map[string]any

	lastTokenRedirectURI string
}

func newOIDCTestProvider(t *testing.T, clientID string, tokenClaims, userInfoClaims map[string]any) *oidcTestProvider {
	t.Helper()
	pk, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	p := &oidcTestProvider{
		privateKey:     pk,
		kid:            "test-key",
		clientID:       clientID,
		tokenClaims:    tokenClaims,
		userInfoClaims: userInfoClaims,
	}

	mux := http.NewServeMux()
	p.server = httptest.NewServer(mux)
	issuer := p.server.URL

	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer":                 issuer,
			"authorization_endpoint": issuer + "/authorize",
			"token_endpoint":         issuer + "/token",
			"jwks_uri":               issuer + "/keys",
			"userinfo_endpoint":      issuer + "/userinfo",
		})
	})
	mux.HandleFunc("/keys", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{p.jwk()}})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Fatalf("parse form: %v", err)
		}
		if got := r.FormValue("code"); got == "" {
			t.Fatalf("missing code in token request")
		}
		p.lastTokenRedirectURI = r.FormValue("redirect_uri")
		idToken, err := p.signIDToken(issuer)
		if err != nil {
			t.Fatalf("sign id token: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "access-token",
			"token_type":   "Bearer",
			"expires_in":   3600,
			"id_token":     idToken,
		})
	})
	mux.HandleFunc("/userinfo", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(p.userInfoClaims)
	})
	mux.HandleFunc("/authorize", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	return p
}

func (p *oidcTestProvider) Close() { p.server.Close() }

func (p *oidcTestProvider) signIDToken(issuer string) (string, error) {
	now := time.Now()
	claims := jwt.MapClaims{
		"iss": issuer,
		"sub": "subject-1",
		"aud": p.clientID,
		"exp": now.Add(time.Hour).Unix(),
		"iat": now.Unix(),
	}
	for k, v := range p.tokenClaims {
		claims[k] = v
	}
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = p.kid
	return token.SignedString(p.privateKey)
}

func (p *oidcTestProvider) jwk() map[string]any {
	pub := p.privateKey.PublicKey
	return map[string]any{
		"kty": "RSA",
		"alg": "RS256",
		"use": "sig",
		"kid": p.kid,
		"n":   base64.RawURLEncoding.EncodeToString(pub.N.Bytes()),
		"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes()),
	}
}

func TestOIDCManager_ListProviders(t *testing.T) {
	mgr := NewOIDCManager(config.OIDCProviderConfig{}, "secret", nil)
	if got := mgr.ListProviders(); len(got) != 0 {
		t.Fatalf("expected no providers, got %+v", got)
	}

	mgr = NewOIDCManager(config.OIDCProviderConfig{
		Name:           "Authelia",
		RegistrationID: "authelia",
		IssuerURI:      "https://auth.example.com",
		ClientID:       "client-id",
		ClientSecret:   "client-secret",
		RedirectURI:    "https://app.example.com/login/oauth2/code/authelia",
		Scopes:         []string{"openid", "profile", "email"},
	}, "secret", nil)
	providers := mgr.ListProviders()
	if len(providers) != 1 || providers[0].RegistrationID != "authelia" {
		t.Fatalf("unexpected providers: %+v", providers)
	}
}

func TestOIDCManager_AuthorizationURLAndAuthenticate_FromIDToken(t *testing.T) {
	provider := newOIDCTestProvider(t, "client-id", map[string]any{
		"email":          "reader@example.com",
		"email_verified": true,
		"name":           "Reader",
	}, nil)
	defer provider.Close()

	mgr := NewOIDCManager(config.OIDCProviderConfig{
		Name:           "Authelia",
		RegistrationID: "authelia",
		IssuerURI:      provider.server.URL,
		ClientID:       "client-id",
		ClientSecret:   "client-secret",
		RedirectURI:    "https://komga.example.com/login/oauth2/code/authelia",
		Scopes:         []string{"openid", "profile", "email"},
	}, "secret", provider.server.Client())

	redirectURI := "https://komga.external.example.com/login/oauth2/code/authelia"
	authURL, err := mgr.AuthorizationURL(context.Background(), "authelia", redirectURI)
	if err != nil {
		t.Fatalf("AuthorizationURL error: %v", err)
	}
	if !strings.HasPrefix(authURL, provider.server.URL+"/authorize") {
		t.Fatalf("authURL=%s", authURL)
	}
	parsed, err := url.Parse(authURL)
	if err != nil {
		t.Fatalf("parse auth url: %v", err)
	}
	state := parsed.Query().Get("state")
	if state == "" {
		t.Fatal("expected state query param")
	}
	if got := parsed.Query().Get("redirect_uri"); got != redirectURI {
		t.Fatalf("redirect_uri=%q", got)
	}
	identity, err := mgr.Authenticate(context.Background(), "authelia", state, "code-ok", redirectURI)
	if err != nil {
		t.Fatalf("Authenticate error: %v", err)
	}
	if identity.Email != "reader@example.com" {
		t.Fatalf("email=%q", identity.Email)
	}
	if identity.EmailVerified == nil || !*identity.EmailVerified {
		t.Fatalf("email verified=%v", identity.EmailVerified)
	}
	if provider.lastTokenRedirectURI != redirectURI {
		t.Fatalf("token redirect_uri=%q", provider.lastTokenRedirectURI)
	}
}

func TestOIDCManager_Authenticate_FallsBackToUserInfo(t *testing.T) {
	provider := newOIDCTestProvider(t, "client-id", map[string]any{
		"name": "Reader",
	}, map[string]any{
		"email":          "userinfo@example.com",
		"email_verified": true,
		"name":           "Reader From UserInfo",
	})
	defer provider.Close()

	mgr := NewOIDCManager(config.OIDCProviderConfig{
		Name:           "Authelia",
		RegistrationID: "authelia",
		IssuerURI:      provider.server.URL,
		ClientID:       "client-id",
		ClientSecret:   "client-secret",
		RedirectURI:    "https://komga.example.com/login/oauth2/code/authelia",
		Scopes:         []string{"openid", "profile", "email"},
		UseUserInfo:    true,
	}, "secret", provider.server.Client())

	authURL, err := mgr.AuthorizationURL(context.Background(), "authelia", "")
	if err != nil {
		t.Fatalf("AuthorizationURL error: %v", err)
	}
	parsed, _ := url.Parse(authURL)
	identity, err := mgr.Authenticate(context.Background(), "authelia", parsed.Query().Get("state"), "code-ok", "")
	if err != nil {
		t.Fatalf("Authenticate error: %v", err)
	}
	if identity.Email != "userinfo@example.com" {
		t.Fatalf("email=%q", identity.Email)
	}
	if identity.EmailVerified == nil || !*identity.EmailVerified {
		t.Fatalf("email verified=%v", identity.EmailVerified)
	}
	if identity.Name != "Reader" {
		t.Fatalf("expected existing ID token name to win, got %q", identity.Name)
	}
}

func TestOIDCManager_Authenticate_Returns_ERR1028_WhenNoEmail(t *testing.T) {
	provider := newOIDCTestProvider(t, "client-id", map[string]any{}, map[string]any{})
	defer provider.Close()

	mgr := NewOIDCManager(config.OIDCProviderConfig{
		Name:           "Authelia",
		RegistrationID: "authelia",
		IssuerURI:      provider.server.URL,
		ClientID:       "client-id",
		ClientSecret:   "client-secret",
		RedirectURI:    "https://komga.example.com/login/oauth2/code/authelia",
		Scopes:         []string{"openid", "profile", "email"},
		UseUserInfo:    true,
	}, "secret", provider.server.Client())

	authURL, err := mgr.AuthorizationURL(context.Background(), "authelia", "")
	if err != nil {
		t.Fatalf("AuthorizationURL error: %v", err)
	}
	parsed, _ := url.Parse(authURL)
	_, err = mgr.Authenticate(context.Background(), "authelia", parsed.Query().Get("state"), "code-ok", "")
	if err == nil {
		t.Fatal("expected missing email error")
	}
	var codedErr *model.CodedException
	if !errors.As(err, &codedErr) || codedErr.Code != "ERR_1028" {
		t.Fatalf("unexpected error: %#v", err)
	}
}

func TestOIDCManager_Authenticate_RejectsInvalidState(t *testing.T) {
	provider := newOIDCTestProvider(t, "client-id", map[string]any{"email": "reader@example.com"}, nil)
	defer provider.Close()

	mgr := NewOIDCManager(config.OIDCProviderConfig{
		Name:           "Authelia",
		RegistrationID: "authelia",
		IssuerURI:      provider.server.URL,
		ClientID:       "client-id",
		ClientSecret:   "client-secret",
		RedirectURI:    "https://komga.example.com/login/oauth2/code/authelia",
		Scopes:         []string{"openid", "profile", "email"},
	}, "secret", provider.server.Client())

	_, err := mgr.Authenticate(context.Background(), "authelia", "bad-state", "code-ok", "")
	if err == nil {
		t.Fatal("expected invalid state error")
	}
	var codedErr *model.CodedException
	if !errors.As(err, &codedErr) || codedErr.Code != "invalid_oauth2_state" {
		t.Fatalf("unexpected error: %#v", err)
	}
}
