package oidcclientgolang

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	jwt "github.com/golang-jwt/jwt/v5"
)

// TestBearerTokenAuthentication 测试 Bearer token 认证功能
func TestBearerTokenAuthentication(t *testing.T) {
	// 设置 Gin 为测试模式
	gin.SetMode(gin.TestMode)

	// 创建测试配置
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
		EnableBearerTokenAuth: true,
	}
	config.SetDefaults()

	// 创建存储
	storage := NewSyncMapStorage()

	// 创建中间件
	middleware := Middleware(config, storage)

	// 创建测试路由
	router := gin.New()
	router.Use(middleware)
	router.GET("/protected", func(c *gin.Context) {
		user, exists := c.Get("user")
		if !exists {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "未认证"})
			return
		}
		c.JSON(http.StatusOK, user)
	})

	t.Run("Bearer token 有效时认证成功", func(t *testing.T) {
		// 创建测试 JWT token
		sessionID := "test-session-id-123"
		claims := jwt.MapClaims{
			"session_id": sessionID,
			"exp":        time.Now().Add(time.Hour).Unix(),
			"iat":        time.Now().Unix(),
		}
		token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
		jwtToken, err := token.SignedString([]byte(config.CookieJwtSecret))
		if err != nil {
			t.Fatalf("创建 JWT token 失败: %v", err)
		}

		// 存储会话数据
		sessionData := map[string]interface{}{
			"sub":      "user123",
			"name":     "Test User",
			"email":    "test@example.com",
			"username": "testuser",
		}
		storage.Set(config.StorageKeyPrefix+":session:"+sessionID, sessionData, time.Hour)

		// 创建请求
		req := httptest.NewRequest("GET", "/protected", nil)
		req.Header.Set("Authorization", "Bearer "+jwtToken)
		w := httptest.NewRecorder()

		// 执行请求
		router.ServeHTTP(w, req)

		// 验证结果
		if w.Code != http.StatusOK {
			t.Errorf("期望状态码 %d，得到 %d", http.StatusOK, w.Code)
		}

		// 清理
		storage.Delete(config.StorageKeyPrefix + ":session:" + sessionID)
	})

	t.Run("Bearer token 无效时回退到 Cookie", func(t *testing.T) {
		// 创建测试会话和 JWT
		sessionID := "test-session-id-cookie"
		claims := jwt.MapClaims{
			"session_id": sessionID,
			"exp":        time.Now().Add(time.Hour).Unix(),
			"iat":        time.Now().Unix(),
		}
		token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
		jwtToken, err := token.SignedString([]byte(config.CookieJwtSecret))
		if err != nil {
			t.Fatalf("创建 JWT token 失败: %v", err)
		}

		// 存储会话数据
		sessionData := map[string]interface{}{
			"sub":  "user456",
			"name": "Cookie User",
		}
		storage.Set(config.StorageKeyPrefix+":session:"+sessionID, sessionData, time.Hour)

		// 创建请求 - 无效的 Bearer token，有效的 Cookie
		req := httptest.NewRequest("GET", "/protected", nil)
		req.Header.Set("Authorization", "Bearer invalid-token")
		req.AddCookie(&http.Cookie{
			Name:  config.CookieName,
			Value: jwtToken,
		})
		w := httptest.NewRecorder()

		// 执行请求
		router.ServeHTTP(w, req)

		// 验证结果 - 应该通过 Cookie 认证成功
		if w.Code != http.StatusOK {
			t.Errorf("期望状态码 %d，得到 %d", http.StatusOK, w.Code)
		}

		// 清理
		storage.Delete(config.StorageKeyPrefix + ":session:" + sessionID)
	})

	t.Run("禁用 Bearer token 时不检查 Authorization 头", func(t *testing.T) {
		// 创建禁用 Bearer token 的配置
		disabledConfig := &Config{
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
			EnableBearerTokenAuth: false, // 禁用
		}
		disabledConfig.SetDefaults()

		// 创建中间件和路由
		disabledMiddleware := Middleware(disabledConfig, storage)
		disabledRouter := gin.New()
		disabledRouter.Use(disabledMiddleware)
		disabledRouter.GET("/protected", func(c *gin.Context) {
			user, exists := c.Get("user")
			if !exists {
				c.JSON(http.StatusUnauthorized, gin.H{"error": "未认证"})
				return
			}
			c.JSON(http.StatusOK, user)
		})

		// 创建有效的 JWT token
		sessionID := "test-session-disabled"
		claims := jwt.MapClaims{
			"session_id": sessionID,
			"exp":        time.Now().Add(time.Hour).Unix(),
			"iat":        time.Now().Unix(),
		}
		token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
		jwtToken, err := token.SignedString([]byte(disabledConfig.CookieJwtSecret))
		if err != nil {
			t.Fatalf("创建 JWT token 失败: %v", err)
		}

		// 存储会话数据
		sessionData := map[string]interface{}{
			"sub": "user789",
		}
		storage.Set(disabledConfig.StorageKeyPrefix+":session:"+sessionID, sessionData, time.Hour)

		// 创建请求 - 只有 Bearer token，没有 Cookie
		req := httptest.NewRequest("GET", "/protected", nil)
		req.Header.Set("Authorization", "Bearer "+jwtToken)
		w := httptest.NewRecorder()

		// 执行请求
		disabledRouter.ServeHTTP(w, req)

		// 验证结果 - 应该认证失败（因为 Bearer token 被忽略，且没有 Cookie）
		if w.Code == http.StatusOK {
			t.Error("期望认证失败，但成功了")
		}

		// 清理
		storage.Delete(disabledConfig.StorageKeyPrefix + ":session:" + sessionID)
	})

	t.Run("Bearer token 和 Cookie 任一即可", func(t *testing.T) {
		// 测试场景：只提供 Bearer token，不提供 Cookie
		sessionID := "test-session-bearer-only"
		claims := jwt.MapClaims{
			"session_id": sessionID,
			"exp":        time.Now().Add(time.Hour).Unix(),
			"iat":        time.Now().Unix(),
		}
		token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
		jwtToken, err := token.SignedString([]byte(config.CookieJwtSecret))
		if err != nil {
			t.Fatalf("创建 JWT token 失败: %v", err)
		}

		// 存储会话数据
		sessionData := map[string]interface{}{
			"sub":  "user-bearer",
			"name": "Bearer Only User",
		}
		storage.Set(config.StorageKeyPrefix+":session:"+sessionID, sessionData, time.Hour)

		// 创建请求 - 只有 Bearer token
		req := httptest.NewRequest("GET", "/protected", nil)
		req.Header.Set("Authorization", "Bearer "+jwtToken)
		w := httptest.NewRecorder()

		// 执行请求
		router.ServeHTTP(w, req)

		// 验证结果
		if w.Code != http.StatusOK {
			t.Errorf("期望状态码 %d，得到 %d", http.StatusOK, w.Code)
		}

		// 清理
		storage.Delete(config.StorageKeyPrefix + ":session:" + sessionID)
	})
}

// TestBearerTokenConfiguration 测试 Bearer token 配置验证
func TestBearerTokenConfiguration(t *testing.T) {
	t.Run("启用 Bearer token 但未启用 JWT 时应该 panic", func(t *testing.T) {
		defer func() {
			if r := recover(); r == nil {
				t.Error("期望 panic，但没有发生")
			}
		}()

		config := &Config{
			IssuerURL:             "https://accounts.google.com",
			ClientID:              "test-client-id",
			ClientSecret:          "test-client-secret",
			RedirectURL:           "http://localhost:8080/oidc/callback",
			CookieJwtStyle:        false, // 未启用 JWT
			CookieJwtSecret:       "test-secret-key-min-32-chars-long",
			EnableBearerTokenAuth: true, // 启用 Bearer token
		}
		config.SetDefaults()
	})

	t.Run("启用 Bearer token 但未设置 Secret 时应该 panic", func(t *testing.T) {
		defer func() {
			if r := recover(); r == nil {
				t.Error("期望 panic，但没有发生")
			}
		}()

		config := &Config{
			IssuerURL:             "https://accounts.google.com",
			ClientID:              "test-client-id",
			ClientSecret:          "test-client-secret",
			RedirectURL:           "http://localhost:8080/oidc/callback",
			CookieJwtStyle:        true, // 启用 JWT
			CookieJwtSecret:       "",   // 未设置 Secret
			EnableBearerTokenAuth: true, // 启用 Bearer token
		}
		config.SetDefaults()
	})

	t.Run("正确的配置不应该 panic", func(t *testing.T) {
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("不应该 panic，但发生了: %v", r)
			}
		}()

		config := &Config{
			IssuerURL:             "https://accounts.google.com",
			ClientID:              "test-client-id",
			ClientSecret:          "test-client-secret",
			RedirectURL:           "http://localhost:8080/oidc/callback",
			CookieJwtStyle:        true,
			CookieJwtSecret:       "test-secret-key-min-32-chars-long",
			EnableBearerTokenAuth: true,
		}
		config.SetDefaults()
	})
}
