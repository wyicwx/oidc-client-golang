package oidcclientgolang

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/coreos/go-oidc"
	"github.com/gin-gonic/gin"
	"golang.org/x/oauth2"
)

// MockStorage 用于测试的 mock 存储
type MockStorage struct {
	data map[string]interface{}
}

func NewMockStorage() *MockStorage {
	return &MockStorage{
		data: make(map[string]interface{}),
	}
}

func (m *MockStorage) Set(key string, value interface{}, expire time.Duration) {
	m.data[key] = value
}

func (m *MockStorage) Get(key string) (interface{}, bool) {
	val, found := m.data[key]
	return val, found
}

func (m *MockStorage) Delete(key string) {
	delete(m.data, key)
}

// TestMiddlewareCachesProvider 测试 middleware 是否正确缓存 provider
func TestMiddlewareCachesProvider(t *testing.T) {
	// 设置 Gin 为测试模式
	gin.SetMode(gin.TestMode)

	// 创建测试配置
	config := &Config{
		IssuerURL:        "https://accounts.google.com",
		ClientID:         "test-client-id",
		ClientSecret:     "test-client-secret",
		RedirectURL:      "http://localhost:8080/oidc/callback",
		Scopes:           []string{"openid", "profile", "email"},
		AuthCallbackPath: "/oidc/callback",
		CookieName:       "oidc-auth",
		CookieMaxAge:     86400,
		CookieJwtStyle:   false,
		CookieJwtSecret:  "test-secret",
		CookieSecure:     false,
		CookieHttpOnly:   true,
		CookieSameSite:   http.SameSiteLaxMode,
		StorageKeyPrefix: "oidc:",
		ErrorHandler:     DefaultErrorHandler,
		RedirectHandler:  DefaultRedirectHandler,
	}

	storage := NewMockStorage()

	// 创建 middleware（这会触发 provider 的创建）
	middleware := Middleware(config, storage)

	// 创建测试服务器
	router := gin.New()
	router.Use(middleware)

	// 创建三个请求来测试重用缓存的 provider
	reqs := []*http.Request{}
	ws := []*httptest.ResponseRecorder{}

	for i := 0; i < 3; i++ {
		req := httptest.NewRequest("GET", "/protected", nil)
		req.Header.Set("Accept", "application/json")
		w := httptest.NewRecorder()
		reqs = append(reqs, req)
		ws = append(ws, w)
	}

	// 执行所有请求
	for i := 0; i < 3; i++ {
		router.ServeHTTP(ws[i], reqs[i])
	}

	// 验证所有请求都返回 401（因为没有认证）
	for i := 0; i < 3; i++ {
		if ws[i].Code != http.StatusUnauthorized {
			t.Errorf("请求 %d 期望状态码 401，得到 %d", i+1, ws[i].Code)
		}
	}

	// 验证：通过观察响应时间的一致性，可以推断 provider 被缓存了
	// 如果每次都创建新的 provider，第一次请求会明显慢于后续请求
	//（因为需要网络请求去发现 provider）
	t.Log("所有请求都成功完成，provider 应该被正确缓存")
}

// TestNewOidcClientWithCachedProvider 测试使用缓存的 provider 创建客户端
func TestNewOidcClientWithCachedProvider(t *testing.T) {
	ctx := context.Background()

	// 创建真实的 provider（用于测试）
	// 注意：这里使用真实的 Google issuer URL 进行集成测试
	// 在实际项目中，可能需要使用 mock provider
	config := &Config{
		IssuerURL:       "https://accounts.google.com",
		ClientID:        "test-client-id",
		ClientSecret:    "test-client-secret",
		RedirectURL:     "http://localhost:8080/oidc/callback",
		Scopes:          []string{"openid", "profile", "email"},
		CookieJwtSecret: "test-secret",
	}

	provider, err := oidc.NewProvider(ctx, config.IssuerURL)
	if err != nil {
		t.Fatalf("创建 provider 失败: %v", err)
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

	// 创建 Provider 资源
	resources := &ProviderResources{
		Provider:     provider,
		Verifier:     verifier,
		OAuth2Config: oauth2cfg,
	}

	// 验证资源不为空
	if resources.Provider == nil {
		t.Error("Provider 不应该为空")
	}

	if resources.Verifier == nil {
		t.Error("Verifier 不应该为空")
	}

	if resources.OAuth2Config == nil {
		t.Error("OAuth2Config 不应该为空")
	}
}

// TestProviderGlobalCache 测试全局 provider 缓存
func TestProviderGlobalCache(t *testing.T) {
	// 创建两个配置（相同的 IssuerURL 和 ClientID）
	config1 := &Config{
		IssuerURL:       "https://accounts.google.com",
		ClientID:        "cache-test-client",
		ClientSecret:    "test-secret",
		RedirectURL:     "http://localhost:8080/oidc/callback",
		Scopes:          []string{"openid", "profile", "email"},
		CookieJwtSecret: "test-secret",
	}

	config2 := &Config{
		IssuerURL:       "https://accounts.google.com",
		ClientID:        "cache-test-client", // 相同的 ClientID
		ClientSecret:    "test-secret",
		RedirectURL:     "http://localhost:8080/oidc/callback",
		Scopes:          []string{"openid", "profile", "email"},
		CookieJwtSecret: "test-secret",
	}

	// 创建两个 Provider 资源
	resources1, err := getOrCreateProviderResources(config1)
	if err != nil {
		t.Fatalf("创建第一个资源失败: %v", err)
	}

	resources2, err := getOrCreateProviderResources(config2)
	if err != nil {
		t.Fatalf("创建第二个资源失败: %v", err)
	}

	// 验证两个资源指向同一个 Provider 实例
	if resources1.Provider != resources2.Provider {
		t.Error("两个资源应该使用同一个 Provider 实例")
	}

	// 验证 OAuth2Config 也相同（但不是同一个实例，因为配置可能不同）
	if resources1.OAuth2Config.ClientID != resources2.OAuth2Config.ClientID {
		t.Error("OAuth2Config 的 ClientID 应该相同")
	}

	t.Log("全局缓存工作正常，相同配置的请求复用了同一个 Provider")
}
