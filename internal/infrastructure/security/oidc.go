package security

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/golang-jwt/jwt/v5"
	"github.com/ha1baraOnly/komga-next/internal/config"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"golang.org/x/oauth2"
)

const (
	defaultOIDCStateTTL = 10 * time.Minute
)

// OIDCProviderInfo 提供给 WebUI 的 OIDC provider 元数据。
type OIDCProviderInfo struct {
	Name           string
	RegistrationID string
}

// OIDCIdentity 表示外部 OIDC provider 返回的身份信息。
type OIDCIdentity struct {
	Email         string
	EmailVerified *bool
	Name          string
}

// OIDCAuthenticator 定义 handler 依赖的 OIDC 行为。
type OIDCAuthenticator interface {
	ListProviders() []OIDCProviderInfo
	AuthorizationURL(ctx context.Context, registrationID, redirectURI string) (string, error)
	Authenticate(ctx context.Context, registrationID, state, code, redirectURI string) (*OIDCIdentity, error)
}

type oidcProviderRuntime struct {
	provider *oidc.Provider
	verifier *oidc.IDTokenVerifier
	config   *oauth2.Config
}

type oidcStateClaims struct {
	RegistrationID string `json:"registration_id"`
	jwt.RegisteredClaims
}

type oidcStateSigner struct {
	secret []byte
	issuer string
	ttl    time.Duration
}

func newOIDCStateSigner(secret, issuer string, ttl time.Duration) *oidcStateSigner {
	if ttl <= 0 {
		ttl = defaultOIDCStateTTL
	}
	return &oidcStateSigner{
		secret: []byte(secret),
		issuer: issuer,
		ttl:    ttl,
	}
}

func (s *oidcStateSigner) Sign(registrationID string) (string, error) {
	now := time.Now()
	claims := oidcStateClaims{
		RegistrationID: registrationID,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    s.issuer,
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(s.ttl)),
			Subject:   registrationID,
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(s.secret)
}

func (s *oidcStateSigner) Verify(tokenString, registrationID string) error {
	if tokenString == "" {
		return model.NewCodedException("missing OAuth2 state", "invalid_oauth2_state")
	}

	token, err := jwt.ParseWithClaims(tokenString, &oidcStateClaims{}, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %s", token.Method.Alg())
		}
		return s.secret, nil
	})
	if err != nil {
		return model.NewCodedExceptionWithCause(err, "invalid_oauth2_state")
	}

	claims, ok := token.Claims.(*oidcStateClaims)
	if !ok || !token.Valid {
		return model.NewCodedException("invalid OAuth2 state claims", "invalid_oauth2_state")
	}
	if claims.RegistrationID != registrationID {
		return model.NewCodedException("OAuth2 state/provider mismatch", "invalid_oauth2_state")
	}
	return nil
}

// OIDCManager 管理单个配置化 OIDC provider 的发现、鉴权链接和回调认证。
type OIDCManager struct {
	cfg         config.OIDCProviderConfig
	stateSigner *oidcStateSigner
	httpClient  *http.Client

	mu      sync.Mutex
	runtime *oidcProviderRuntime
}

// NewOIDCManager 创建 OIDC 管理器。
func NewOIDCManager(cfg config.OIDCProviderConfig, stateSecret string, httpClient *http.Client) *OIDCManager {
	return &OIDCManager{
		cfg:         cfg,
		stateSigner: newOIDCStateSigner(stateSecret, "komga-next-oidc-state", defaultOIDCStateTTL),
		httpClient:  httpClient,
	}
}

// ListProviders 返回当前已启用的 provider 列表。
func (m *OIDCManager) ListProviders() []OIDCProviderInfo {
	if !m.cfg.Enabled() {
		return []OIDCProviderInfo{}
	}
	return []OIDCProviderInfo{{
		Name:           m.cfg.Name,
		RegistrationID: m.cfg.RegistrationID,
	}}
}

// AuthorizationURL 生成登录跳转地址。
func (m *OIDCManager) AuthorizationURL(ctx context.Context, registrationID, redirectURI string) (string, error) {
	if err := m.ensureProvider(registrationID); err != nil {
		return "", err
	}
	state, err := m.stateSigner.Sign(registrationID)
	if err != nil {
		return "", model.NewCodedExceptionWithCause(err, "oidc_state_sign_failed")
	}
	runtime, err := m.getRuntime(ctx)
	if err != nil {
		return "", err
	}
	return m.oauth2Config(runtime, redirectURI).AuthCodeURL(state), nil
}

// Authenticate 处理 callback 参数并返回 provider 身份信息。
func (m *OIDCManager) Authenticate(ctx context.Context, registrationID, state, code, redirectURI string) (*OIDCIdentity, error) {
	if err := m.ensureProvider(registrationID); err != nil {
		return nil, err
	}
	if err := m.stateSigner.Verify(state, registrationID); err != nil {
		return nil, err
	}
	if code == "" {
		return nil, model.NewCodedException("missing authorization code", "invalid_oauth2_code")
	}

	runtime, err := m.getRuntime(ctx)
	if err != nil {
		return nil, err
	}

	ctx = m.withHTTPClient(ctx)
	token, err := m.oauth2Config(runtime, redirectURI).Exchange(ctx, code)
	if err != nil {
		return nil, model.NewCodedExceptionWithCause(err, "oidc_exchange_failed")
	}

	rawIDToken, ok := token.Extra("id_token").(string)
	if !ok || rawIDToken == "" {
		return nil, model.NewCodedException("missing id_token in token response", "oidc_missing_id_token")
	}

	idToken, err := runtime.verifier.Verify(ctx, rawIDToken)
	if err != nil {
		return nil, model.NewCodedExceptionWithCause(err, "oidc_verify_failed")
	}

	identity, err := extractOIDCIdentity(idToken)
	if err != nil {
		return nil, err
	}

	if m.cfg.UseUserInfo && (identity.Email == "" || identity.EmailVerified == nil || identity.Name == "") {
		identity = m.enrichIdentityFromUserInfo(ctx, runtime, token, identity)
	}

	if identity.Email == "" {
		return nil, model.NewCodedException("OpenID Connect login error: no email attribute", "ERR_1028")
	}

	return identity, nil
}

func (m *OIDCManager) ensureProvider(registrationID string) error {
	if !m.cfg.Enabled() {
		return model.NewCodedException("OAuth2 provider not configured", "provider_not_configured")
	}
	if registrationID != m.cfg.RegistrationID {
		return model.NewCodedException("OAuth2 provider not found", "provider_not_found")
	}
	return nil
}

func (m *OIDCManager) getRuntime(ctx context.Context) (*oidcProviderRuntime, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.runtime != nil {
		return m.runtime, nil
	}

	ctx = m.withHTTPClient(ctx)
	provider, err := oidc.NewProvider(ctx, m.cfg.IssuerURI)
	if err != nil {
		return nil, model.NewCodedExceptionWithCause(err, "oidc_provider_discovery_failed")
	}

	scopes := append([]string(nil), m.cfg.Scopes...)
	m.runtime = &oidcProviderRuntime{
		provider: provider,
		verifier: provider.Verifier(&oidc.Config{ClientID: m.cfg.ClientID}),
		config: &oauth2.Config{
			ClientID:     m.cfg.ClientID,
			ClientSecret: m.cfg.ClientSecret,
			Endpoint:     provider.Endpoint(),
			RedirectURL:  m.cfg.RedirectURI,
			Scopes:       scopes,
		},
	}
	return m.runtime, nil
}

func (m *OIDCManager) withHTTPClient(ctx context.Context) context.Context {
	if m.httpClient == nil {
		return ctx
	}
	ctx = oidc.ClientContext(ctx, m.httpClient)
	return context.WithValue(ctx, oauth2.HTTPClient, m.httpClient)
}

func (m *OIDCManager) oauth2Config(runtime *oidcProviderRuntime, redirectURI string) *oauth2.Config {
	cfgCopy := *runtime.config
	if redirectURI != "" {
		cfgCopy.RedirectURL = redirectURI
	}
	return &cfgCopy
}

type oidcIdentityClaims struct {
	Email         string `json:"email"`
	EmailVerified *bool  `json:"email_verified"`
	Name          string `json:"name"`
}

func extractOIDCIdentity(idToken *oidc.IDToken) (*OIDCIdentity, error) {
	var claims oidcIdentityClaims
	if err := idToken.Claims(&claims); err != nil {
		return nil, model.NewCodedExceptionWithCause(err, "oidc_claims_parse_failed")
	}
	return &OIDCIdentity{
		Email:         claims.Email,
		EmailVerified: claims.EmailVerified,
		Name:          claims.Name,
	}, nil
}

func (m *OIDCManager) enrichIdentityFromUserInfo(ctx context.Context, runtime *oidcProviderRuntime, token *oauth2.Token, identity *OIDCIdentity) *OIDCIdentity {
	userInfo, err := runtime.provider.UserInfo(ctx, oauth2.StaticTokenSource(token))
	if err != nil {
		return identity
	}
	var claims oidcIdentityClaims
	if err := userInfo.Claims(&claims); err != nil {
		return identity
	}
	if identity.Email == "" {
		identity.Email = claims.Email
	}
	if identity.EmailVerified == nil {
		identity.EmailVerified = claims.EmailVerified
	}
	if identity.Name == "" {
		identity.Name = claims.Name
	}
	return identity
}
