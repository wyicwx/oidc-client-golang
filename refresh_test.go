package oidcclientgolang

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/oauth2"
)

// newMockOIDCProvider 启动一个模拟 OIDC provider：
//   - /.well-known/openid-configuration 返回 discovery 文档
//   - /token 支持 refresh_token 换取新 token
//
// 返回该 provider 的 issuer URL。token endpoint 通过 refreshCount 返回刷新次数。
func newMockOIDCProvider(t *testing.T, refreshCount *int) string {
	t.Helper()
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer":                                server.URL,
			"authorization_endpoint":                server.URL + "/auth",
			"token_endpoint":                        server.URL + "/token",
			"jwks_uri":                              server.URL + "/jwks",
			"response_types_supported":              []string{"code"},
			"subject_types_supported":               []string{"public"},
			"id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})

	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		if refreshCount != nil {
			*refreshCount++
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token":  "new-access-token",
			"token_type":    "Bearer",
			"expires_in":    3600,
			"refresh_token": "rotated-refresh-token",
		})
	})

	return server.URL
}

// TestNilTokenDoesNotTriggerRefresh 纯会话（Token==nil）不应被当作过期，应直接放行。
func TestNilTokenDoesNotTriggerRefresh(t *testing.T) {
	gin.SetMode(gin.TestMode)
	issuerURL := newMockOIDCProvider(t, nil)

	config := &Config{
		IssuerURL:        issuerURL,
		ClientID:         "test-client",
		ClientSecret:     "test-secret",
		RedirectURL:      "http://localhost:8080/oidc/callback",
		CookieName:       "oidc-auth",
		CookieMaxAge:     86400,
		AuthCallbackPath: "/oidc/callback",
		StorageKeyPrefix: "oidc:",
	}
	config.SetDefaults()

	storage := NewSyncMapStorage()

	// Token 为 nil 的纯会话
	sessionID := "nil-token-session"
	storage.Set(config.StorageKeyPrefix+":session:"+sessionID, &SessionData{
		Sub:  "user-nil",
		Name: "Nil Token User",
	}, time.Hour)

	router := gin.New()
	router.Use(Middleware(config, storage))
	router.GET("/protected", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	req := httptest.NewRequest("GET", "/protected", nil)
	req.AddCookie(&http.Cookie{Name: config.CookieName, Value: sessionID})
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("nil token 纯会话期望 200，得到 %d，body=%s", w.Code, w.Body.String())
	}
}

// TestExpiredTokenWithoutRefreshTokenReturns401 token 过期且无 refresh_token 时应调用 ErrorHandler 返回 401。
func TestExpiredTokenWithoutRefreshTokenReturns401(t *testing.T) {
	gin.SetMode(gin.TestMode)
	issuerURL := newMockOIDCProvider(t, nil)

	config := &Config{
		IssuerURL:        issuerURL,
		ClientID:         "test-client",
		ClientSecret:     "test-secret",
		RedirectURL:      "http://localhost:8080/oidc/callback",
		CookieName:       "oidc-auth",
		CookieMaxAge:     86400,
		AuthCallbackPath: "/oidc/callback",
		StorageKeyPrefix: "oidc:",
	}
	config.SetDefaults()

	storage := NewSyncMapStorage()

	// 已过期、无 refresh_token
	expiredToken := &oauth2.Token{
		AccessToken: "old-access-token",
		TokenType:   "Bearer",
		Expiry:      time.Now().Add(-time.Hour),
	}

	sessionID := "expired-no-refresh"
	storage.Set(config.StorageKeyPrefix+":session:"+sessionID, &SessionData{
		Sub:   "user-expired",
		Token: expiredToken,
	}, time.Hour)

	router := gin.New()
	router.Use(Middleware(config, storage))
	router.GET("/protected", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	req := httptest.NewRequest("GET", "/protected", nil)
	req.AddCookie(&http.Cookie{Name: config.CookieName, Value: sessionID})
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("过期且无 refresh_token 期望 401，得到 %d，body=%s", w.Code, w.Body.String())
	}
}

// TestExpiredTokenWithRefreshTokenRefreshesSuccessfully token 过期且有 refresh_token 时应自动刷新，返回 200，且 storage 中 token 已更新。
func TestExpiredTokenWithRefreshTokenRefreshesSuccessfully(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var refreshCount int
	issuerURL := newMockOIDCProvider(t, &refreshCount)

	config := &Config{
		IssuerURL:        issuerURL,
		ClientID:         "test-client",
		ClientSecret:     "test-secret",
		RedirectURL:      "http://localhost:8080/oidc/callback",
		CookieName:       "oidc-auth",
		CookieMaxAge:     86400,
		AuthCallbackPath: "/oidc/callback",
		StorageKeyPrefix: "oidc:",
	}
	config.SetDefaults()

	storage := NewSyncMapStorage()

	// 已过期、带 refresh_token
	expiredToken := &oauth2.Token{
		AccessToken:  "old-access-token",
		RefreshToken: "valid-refresh-token",
		TokenType:    "Bearer",
		Expiry:       time.Now().Add(-time.Hour),
	}

	sessionID := "expired-with-refresh"
	storage.Set(config.StorageKeyPrefix+":session:"+sessionID, &SessionData{
		Sub:      "user-refresh",
		Name:     "Refresh User",
		IssuedAt: time.Now().Add(-2 * time.Hour).Unix(),
		Token:    expiredToken,
	}, time.Hour)

	router := gin.New()
	router.Use(Middleware(config, storage))
	router.GET("/protected", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	req := httptest.NewRequest("GET", "/protected", nil)
	req.AddCookie(&http.Cookie{Name: config.CookieName, Value: sessionID})
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("刷新成功期望 200，得到 %d，body=%s", w.Code, w.Body.String())
	}
	if refreshCount != 1 {
		t.Errorf("期望刷新 1 次，实际 %d 次", refreshCount)
	}

	// 验证 storage 中的 token 已更新为新的 access_token
	raw, ok := storage.Get(config.StorageKeyPrefix + ":session:" + sessionID)
	if !ok {
		t.Fatal("session 不应被删除")
	}
	updated := &SessionData{}
	if err := jsonCopy(raw, updated); err != nil {
		t.Fatalf("解析 session 失败: %v", err)
	}
	if updated.Token.AccessToken != "new-access-token" {
		t.Errorf("期望 access_token 更新为 new-access-token，得到 %s", updated.Token.AccessToken)
	}
	if updated.Token.RefreshToken != "rotated-refresh-token" {
		t.Errorf("期望 refresh_token 轮换为 rotated-refresh-token，得到 %s", updated.Token.RefreshToken)
	}
}
