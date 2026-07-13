package oidcclientgolang

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net/http"
	"sync"

	"github.com/coreos/go-oidc"
	"github.com/gin-gonic/gin"
	"golang.org/x/oauth2"
)

// 全局 provider 资源缓存：IssuerURL → *ProviderResources
var providerCache sync.Map

// ProviderResources Provider 相关资源（Provider、Verifier、OAuth2Config）
type ProviderResources struct {
	Provider     *oidc.Provider
	Verifier     *oidc.IDTokenVerifier
	OAuth2Config *oauth2.Config
}

// oidcClient OIDC 客户端
type oidcClient struct {
	ctx       context.Context
	config    *Config
	resources *ProviderResources
}

// getOrCreateProviderResources 获取或创建 Provider 资源
func getOrCreateProviderResources(config *Config) (*ProviderResources, error) {
	// 使用 IssuerURL + ClientID 作为缓存 key，确保不同配置有不同的缓存
	cacheKey := config.IssuerURL + ":" + config.ClientID

	// 先尝试从缓存获取
	if cached, ok := providerCache.Load(cacheKey); ok {
		return cached.(*ProviderResources), nil
	}

	// 缓存不存在，创建新的
	ctx := context.Background()

	// 创建 Provider
	provider, err := oidc.NewProvider(ctx, config.IssuerURL)
	if err != nil {
		return nil, fmt.Errorf("failed to create provider: %w", err)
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

	resources := &ProviderResources{
		Provider:     provider,
		Verifier:     verifier,
		OAuth2Config: oauth2cfg,
	}

	// 存入缓存（如果已经有其他 goroutine 创建了，使用已有的）
	actual, loaded := providerCache.LoadOrStore(cacheKey, resources)
	if loaded {
		// 已经有其他 goroutine 创建了，使用已有的
		return actual.(*ProviderResources), nil
	}

	return resources, nil
}

// newOidcClient 创建 OIDC 客户端（使用缓存的资源）
func newOidcClient(c *gin.Context, config *Config) (*oidcClient, error) {
	resources, err := getOrCreateProviderResources(config)
	if err != nil {
		return nil, err
	}

	return &oidcClient{
		ctx:       c.Request.Context(),
		config:    config,
		resources: resources,
	}, nil
}

// GetConfig 获取 OIDC 客户端配置
func (oc *oidcClient) GetConfig() *Config {
	return oc.config
}

// GenerateState 生成随机 state 参数（防 CSRF）
func (oc *oidcClient) GenerateState() (string, error) {
	b := make([]byte, 32)
	_, err := rand.Read(b)
	if err != nil {
		return "", err
	}
	return base64.URLEncoding.EncodeToString(b), nil
}

// GetAuthorizeUrl 获取授权 URL
func (oc *oidcClient) GetAuthorizeUrl(state string, opts ...oauth2.AuthCodeOption) string {
	return oc.resources.OAuth2Config.AuthCodeURL(state, opts...)
}

// ExchangeToken 交换授权码获取 token (支持 PKCE)
func (oc *oidcClient) ExchangeToken(code string, codeVerifier string, redirectURI string) (*oauth2.Token, error) {
	var opts []oauth2.AuthCodeOption

	// 如果提供了 code_verifier，使用 PKCE 交换
	if codeVerifier != "" {
		opts = append(opts, oauth2.SetAuthURLParam("code_verifier", codeVerifier))
		// PKCE 模式下传递 redirect_uri（从 callback URL 参数获取）
		if redirectURI != "" {
			opts = append(opts, oauth2.SetAuthURLParam("redirect_uri", redirectURI))
		}
	}

	token, err := oc.resources.OAuth2Config.Exchange(oc.ctx, code, opts...)
	if err != nil {
		return nil, NewStatusError(http.StatusBadRequest, fmt.Errorf("failed to exchange token: %w", err))
	}
	return token, nil
}

// RefreshToken 使用 refresh_token 刷新 access token。
// 传入的 token 已过期时，oauth2 的 TokenSource 会自动用其 RefreshToken
// 向 Provider 的 token endpoint 换取新的 token。
func (oc *oidcClient) RefreshToken(token *oauth2.Token) (*oauth2.Token, error) {
	newToken, err := oc.resources.OAuth2Config.TokenSource(oc.ctx, token).Token()
	if err != nil {
		return nil, NewStatusError(http.StatusUnauthorized, fmt.Errorf("failed to refresh token: %w", err))
	}
	return newToken, nil
}

// VerifyIDToken 验证 ID Token
func (oc *oidcClient) VerifyIDToken(rawIDToken string) (*oidc.IDToken, error) {
	idToken, err := oc.resources.Verifier.Verify(oc.ctx, rawIDToken)
	if err != nil {
		return nil, NewStatusError(http.StatusUnauthorized, fmt.Errorf("failed to verify ID token: %w", err))
	}
	return idToken, nil
}

// GetUserInfo 从 ID Token 中提取用户信息
type UserInfo struct {
	Sub      string `json:"sub"`
	Name     string `json:"name"`
	Email    string `json:"email"`
	Nickname string `json:"nickname"`
}

// GetUserInfo 从 ID Token 中提取用户信息
func (oc *oidcClient) GetUserInfo(idToken *oidc.IDToken) (*UserInfo, error) {
	var userInfo UserInfo
	if err := idToken.Claims(&userInfo); err != nil {
		return nil, NewStatusError(http.StatusInternalServerError, fmt.Errorf("failed to parse claims: %w", err))
	}
	return &userInfo, nil
}
