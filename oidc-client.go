package oidcclientgolang

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net/http"

	"github.com/coreos/go-oidc"
	"github.com/gin-gonic/gin"
	"golang.org/x/oauth2"
)

// oidcClient OIDC 客户端
type oidcClient struct {
	ctx       context.Context
	config    *OidcConfig
	provider  *oidc.Provider
	verifier  *oidc.IDTokenVerifier
	oauth2cfg *oauth2.Config
}

// newOidcClient 创建 OIDC 客户端
func newOidcClient(c *gin.Context, config *OidcConfig) (*oidcClient, error) {
	ctx := c.Request.Context()

	// 创建 Provider
	provider, err := oidc.NewProvider(ctx, config.IssuerURL)
	if err != nil {
		return nil, NewStatusError(http.StatusInternalServerError, fmt.Errorf("failed to create provider: %w", err))
	}

	// 创建 OAuth2 配置
	oauth2cfg := &oauth2.Config{
		ClientID:     config.ClientID,
		ClientSecret: config.ClientSecret,
		RedirectURL:  config.RedirectURL,
		Endpoint:     provider.Endpoint(),
		Scopes:       config.Scopes,
	}

	// 创建 ID Token 验证器
	verifier := provider.Verifier(&oidc.Config{
		ClientID: config.ClientID,
	})

	return &oidcClient{
		ctx:       ctx,
		config:    config,
		provider:  provider,
		verifier:  verifier,
		oauth2cfg: oauth2cfg,
	}, nil
}

// generateState 生成随机 state 参数（防 CSRF）
func (oc *oidcClient) generateState() (string, error) {
	b := make([]byte, 32)
	_, err := rand.Read(b)
	if err != nil {
		return "", err
	}
	return base64.URLEncoding.EncodeToString(b), nil
}

// GetAuthorizeUrl 获取授权 URL
func (oc *oidcClient) GetAuthorizeUrl(state string) string {
	return oc.oauth2cfg.AuthCodeURL(state)
}

// ExchangeToken 交换授权码获取 token
func (oc *oidcClient) ExchangeToken(code string) (*oauth2.Token, error) {
	token, err := oc.oauth2cfg.Exchange(oc.ctx, code)
	if err != nil {
		return nil, NewStatusError(http.StatusBadRequest, fmt.Errorf("failed to exchange token: %w", err))
	}
	return token, nil
}

// VerifyIDToken 验证 ID Token
func (oc *oidcClient) VerifyIDToken(rawIDToken string) (*oidc.IDToken, error) {
	idToken, err := oc.verifier.Verify(oc.ctx, rawIDToken)
	if err != nil {
		return nil, NewStatusError(http.StatusUnauthorized, fmt.Errorf("failed to verify ID token: %w", err))
	}
	return idToken, nil
}

// GetUserInfo 从 ID Token 中提取用户信息
type UserInfo struct {
	Sub               string `json:"sub"`
	Name              string `json:"name"`
	Email             string `json:"email"`
	PreferredUsername string `json:"preferred_username"`
	Picture           string `json:"picture"`
}

// GetUserInfo 从 ID Token 中提取用户信息
func (oc *oidcClient) GetUserInfo(idToken *oidc.IDToken) (*UserInfo, error) {
	var userInfo UserInfo
	if err := idToken.Claims(&userInfo); err != nil {
		return nil, NewStatusError(http.StatusInternalServerError, fmt.Errorf("failed to parse claims: %w", err))
	}
	return &userInfo, nil
}
