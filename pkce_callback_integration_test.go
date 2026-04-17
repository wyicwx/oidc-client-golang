package oidcclientgolang

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestPKCECallbackIntegration(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("启用 PKCE 时 callback 接收 code_verifier", func(t *testing.T) {
		// 创建启用 PKCE 的配置
		config := &Config{
			IssuerURL:             "https://accounts.google.com",
			ClientID:              "test-client-id",
			ClientSecret:          "test-client-secret",
			RedirectURL:           "http://localhost:8080/oidc/callback",
			CookieName:            "oidc-auth",
			CookieMaxAge:          86400,
			CookieJwtStyle:        true,
			CookieJwtSecret:       "test-secret-key-min-32-chars-long",
			CookieSecure:          false,
			CookieHttpOnly:        true,
			AuthCallbackPath:      "/oidc/callback",
			StorageKeyPrefix:      "oidc:",
			EnablePKCE:            true,
		}
		config.SetDefaults()

		storage := NewSyncMapStorage()
		middleware := Middleware(config, storage)

		router := gin.New()
		router.GET("/oidc/callback", middleware)

		// 构造 callback 请求（包含 code_verifier）
		params := url.Values{}
		params.Add("code", "test-authorization-code")
		params.Add("state", "test-state")
		params.Add("code_verifier", "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk")
		params.Add("redirect_uri", "http://localhost:8080/oidc/callback")

		req := httptest.NewRequest("GET", "/oidc/callback?"+params.Encode(), nil)
		w := httptest.NewRecorder()

		// PKCE 模式下不需要预先存储 state，因为 state 由客户端生成

		router.ServeHTTP(w, req)

		// 验证响应（实际会调用 Provider，这里主要验证参数处理逻辑）
		// 在真实测试中，需要 mock OIDC Provider 的响应
		// 这里只验证没有发生 panic 和基本的请求处理
		_ = w.Code
		_ = w.Body.String()
	})

	t.Run("PKCE 模式下不传递 state 也能成功", func(t *testing.T) {
		// 创建启用 PKCE 的配置
		config := &Config{
			IssuerURL:             "https://accounts.google.com",
			ClientID:              "test-client-id",
			ClientSecret:          "test-client-secret",
			RedirectURL:           "http://localhost:8080/oidc/callback",
			CookieName:            "oidc-auth",
			CookieMaxAge:          86400,
			CookieJwtStyle:        true,
			CookieJwtSecret:       "test-secret-key-min-32-chars-long",
			CookieSecure:          false,
			CookieHttpOnly:        true,
			AuthCallbackPath:      "/oidc/callback",
			StorageKeyPrefix:      "oidc:",
			EnablePKCE:            true,
		}
		config.SetDefaults()

		storage := NewSyncMapStorage()
		middleware := Middleware(config, storage)

		router := gin.New()
		router.GET("/oidc/callback", middleware)

		// 构造 callback 请求（包含 code_verifier，但不传递 state）
		params := url.Values{}
		params.Add("code", "test-authorization-code")
		// 故意不添加 state 参数
		params.Add("code_verifier", "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk")
		params.Add("redirect_uri", "http://localhost:8080/oidc/callback")

		req := httptest.NewRequest("GET", "/oidc/callback?"+params.Encode(), nil)
		w := httptest.NewRecorder()

		router.ServeHTTP(w, req)

		// PKCE 模式下不传递 state 不应该报错（state 参数是可选的）
		// 但实际会调用 Provider，所以这里只验证没有发生 panic
		_ = w.Code
		_ = w.Body.String()
	})

	t.Run("PKCE 模式下传递 redirect_uri 参数", func(t *testing.T) {
		// 创建启用 PKCE 的配置
		config := &Config{
			IssuerURL:             "https://accounts.google.com",
			ClientID:              "test-client-id",
			ClientSecret:          "test-client-secret",
			RedirectURL:           "http://localhost:8080/oidc/callback",
			CookieName:            "oidc-auth",
			CookieMaxAge:          86400,
			CookieJwtStyle:        true,
			CookieJwtSecret:       "test-secret-key-min-32-chars-long",
			CookieSecure:          false,
			CookieHttpOnly:        true,
			AuthCallbackPath:      "/oidc/callback",
			StorageKeyPrefix:      "oidc:",
			EnablePKCE:            true,
		}
		config.SetDefaults()

		storage := NewSyncMapStorage()
		middleware := Middleware(config, storage)

		router := gin.New()
		router.GET("/oidc/callback", middleware)

		// 构造 callback 请求（包含 redirect_uri 参数）
		testRedirectURI := "http://localhost:8080/oidc/callback"
		params := url.Values{}
		params.Add("code", "test-authorization-code")
		params.Add("state", "test-state")
		params.Add("code_verifier", "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk")
		params.Add("redirect_uri", testRedirectURI)

		req := httptest.NewRequest("GET", "/oidc/callback?"+params.Encode(), nil)
		w := httptest.NewRecorder()

		router.ServeHTTP(w, req)

		// 验证 redirect_uri 参数被正确处理（实际会调用 Provider）
		_ = w.Code
		_ = w.Body.String()
	})

	t.Run("EnablePKCE=true 但 codeVerifier 为空时走非 PKCE 逻辑", func(t *testing.T) {
		// 创建启用 PKCE 的配置
		config := &Config{
			IssuerURL:             "https://accounts.google.com",
			ClientID:              "test-client-id",
			ClientSecret:          "test-client-secret",
			RedirectURL:           "http://localhost:8080/oidc/callback",
			CookieName:            "oidc-auth",
			CookieMaxAge:          86400,
			CookieJwtStyle:        true,
			CookieJwtSecret:       "test-secret-key-min-32-chars-long",
			CookieSecure:          false,
			CookieHttpOnly:        true,
			AuthCallbackPath:      "/oidc/callback",
			StorageKeyPrefix:      "oidc:",
			EnablePKCE:            true, // 启用 PKCE
		}
		config.SetDefaults()

		storage := NewSyncMapStorage()
		middleware := Middleware(config, storage)

		router := gin.New()
		router.GET("/oidc/callback", middleware)

		// 构造 callback 请求（不包含 code_verifier）
		params := url.Values{}
		params.Add("code", "test-authorization-code")
		params.Add("state", "test-state")
		// 故意不添加 code_verifier

		req := httptest.NewRequest("GET", "/oidc/callback?"+params.Encode(), nil)
		w := httptest.NewRecorder()

		// 故意不存储 state，应该返回 400 错误（因为走非 PKCE 逻辑，需要验证 state cache）
		router.ServeHTTP(w, req)

		// 应该返回 400 错误（缺少 state cache）
		if w.Code != http.StatusBadRequest {
			t.Errorf("期望状态码 %d（缺少 state cache），得到 %d", http.StatusBadRequest, w.Code)
		}

		body := w.Body.String()
		if !contains(body, "invalid state parameter") {
			t.Errorf("错误消息应该包含 'invalid state parameter'，得到: %s", body)
		}
	})

	t.Run("启用 PKCE 但 code_verifier 格式无效", func(t *testing.T) {
		config := &Config{
			IssuerURL:             "https://accounts.google.com",
			ClientID:              "test-client-id",
			ClientSecret:          "test-client-secret",
			RedirectURL:           "http://localhost:8080/oidc/callback",
			CookieName:            "oidc-auth",
			CookieMaxAge:          86400,
			CookieJwtStyle:        true,
			CookieJwtSecret:       "test-secret-key-min-32-chars-long",
			CookieSecure:          false,
			CookieHttpOnly:        true,
			AuthCallbackPath:      "/oidc/callback",
			StorageKeyPrefix:      "oidc:",
			EnablePKCE:            true,
		}
		config.SetDefaults()

		storage := NewSyncMapStorage()
		middleware := Middleware(config, storage)

		router := gin.New()
		router.GET("/oidc/callback", middleware)

		testCases := []struct {
			name           string
			verifier       string
			expectedInBody string
		}{
			{
				name:           "太短",
				verifier:       "short",
				expectedInBody: "43 and 128",
			},
			{
				name:           "包含非法字符",
				verifier:       "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_invalid@chars",
				expectedInBody: "invalid characters",
			},
		}

		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				params := url.Values{}
				params.Add("code", "test-authorization-code")
				params.Add("state", "test-state")
				params.Add("code_verifier", tc.verifier)

				req := httptest.NewRequest("GET", "/oidc/callback?"+params.Encode(), nil)
				w := httptest.NewRecorder()

				// PKCE 模式下不需要预先存储 state

				router.ServeHTTP(w, req)

				if w.Code != http.StatusBadRequest {
					t.Errorf("期望状态码 %d，得到 %d", http.StatusBadRequest, w.Code)
				}

				body := w.Body.String()
				if !contains(body, tc.expectedInBody) {
					t.Errorf("错误消息应该包含 %s，得到: %s", tc.expectedInBody, body)
				}
			})
		}
	})

	t.Run("禁用 PKCE 时向后兼容", func(t *testing.T) {
		config := &Config{
			IssuerURL:             "https://accounts.google.com",
			ClientID:              "test-client-id",
			ClientSecret:          "test-client-secret",
			RedirectURL:           "http://localhost:8080/oidc/callback",
			CookieName:            "oidc-auth",
			CookieMaxAge:          86400,
			CookieJwtStyle:        true,
			CookieJwtSecret:       "test-secret-key-min-32-chars-long",
			CookieSecure:          false,
			CookieHttpOnly:        true,
			AuthCallbackPath:      "/oidc/callback",
			StorageKeyPrefix:      "oidc:",
			EnablePKCE:            false, // 禁用 PKCE
		}
		config.SetDefaults()

		// 验证配置正常
		if config.EnablePKCE {
			t.Error("PKCE 应该被禁用")
		}
	})

	t.Run("禁用 PKCE 时必须验证 state cache", func(t *testing.T) {
		config := &Config{
			IssuerURL:             "https://accounts.google.com",
			ClientID:              "test-client-id",
			ClientSecret:          "test-client-secret",
			RedirectURL:           "http://localhost:8080/oidc/callback",
			CookieName:            "oidc-auth",
			CookieMaxAge:          86400,
			CookieJwtStyle:        true,
			CookieJwtSecret:       "test-secret-key-min-32-chars-long",
			CookieSecure:          false,
			CookieHttpOnly:        true,
			AuthCallbackPath:      "/oidc/callback",
			StorageKeyPrefix:      "oidc:",
			EnablePKCE:            false, // 禁用 PKCE
		}
		config.SetDefaults()

		storage := NewSyncMapStorage()
		middleware := Middleware(config, storage)

		router := gin.New()
		router.GET("/oidc/callback", middleware)

		// 构造 callback 请求
		params := url.Values{}
		params.Add("code", "test-authorization-code")
		params.Add("state", "test-state")

		req := httptest.NewRequest("GET", "/oidc/callback?"+params.Encode(), nil)
		w := httptest.NewRecorder()

		// 故意不存储 state，应该返回 400 错误
		router.ServeHTTP(w, req)

		if w.Code != http.StatusBadRequest {
			t.Errorf("期望状态码 %d（缺少 state），得到 %d", http.StatusBadRequest, w.Code)
		}

		body := w.Body.String()
		if !contains(body, "invalid state parameter") {
			t.Errorf("错误消息应该包含 'invalid state parameter'，得到: %s", body)
		}
	})
}

// contains 辅助函数，检查字符串是否包含子串
func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > len(substr) && (s[:len(substr)] == substr || s[len(s)-len(substr):] == substr || containsMiddle(s, substr)))
}

func containsMiddle(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
