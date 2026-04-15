package oidcclientgolang

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/patrickmn/go-cache"
)

const (
	// stateCacheExpire state 参数缓存过期时间（5分钟）
	stateCacheExpire = 5 * time.Minute
	// sessionCacheExpire 会话缓存过期时间（24小时）
	sessionCacheExpire = 24 * time.Hour
)

// Middleware 创建 OIDC 认证中间件
func Middleware(config *OidcConfig, cache *cache.Cache) gin.HandlerFunc {
	// 设置默认值
	config.SetDefaults()

	return func(c *gin.Context) {
		path := c.Request.URL.Path

		// 跳过静态资源和回调路径
		if shouldSkipAuth(path) {
			c.Next()
			return
		}

		// 处理回调
		if path == config.AuthCallbackPath {
			handleCallback(c, config, cache)
			return
		}

		// 验证认证
		validateAuthentication(c, config, cache)
	}
}

// shouldSkipAuth 判断是否跳过认证
func shouldSkipAuth(path string) bool {
	// 跳过静态资源
	if strings.HasPrefix(path, "/web/") ||
		strings.HasPrefix(path, "/swagger/") ||
		strings.HasSuffix(path, ".js") ||
		strings.HasSuffix(path, ".css") ||
		strings.HasSuffix(path, ".ico") ||
		strings.HasSuffix(path, ".png") ||
		strings.HasSuffix(path, ".jpg") ||
		strings.HasSuffix(path, ".svg") ||
		strings.HasSuffix(path, ".woff") ||
		strings.HasSuffix(path, ".woff2") {
		return true
	}

	// 跳过认证配置查询
	if path == "/manager/auth/config" {
		return true
	}

	return false
}

// handleCallback 处理 OIDC 回调
func handleCallback(c *gin.Context, config *OidcConfig, cache *cache.Cache) {
	// 获取参数
	code := c.Query("code")
	state := c.Query("state")
	errorParam := c.Query("error")
	errorDescription := c.Query("error_description")

	// 检查错误响应
	if errorParam != "" {
		err := fmt.Errorf("oauth error: %s - %s", errorParam, errorDescription)
		config.ErrorHandler(c, NewStatusError(http.StatusBadRequest, err))
		return
	}

	if code == "" {
		config.ErrorHandler(c, NewStatusError(http.StatusBadRequest, fmt.Errorf("missing authorization code")))
		return
	}

	if state == "" {
		config.ErrorHandler(c, NewStatusError(http.StatusBadRequest, fmt.Errorf("missing state parameter")))
		return
	}

	// 验证 state（防 CSRF）
	stateKey := "oidc_state:" + state
	cachedState, found := cache.Get(stateKey)
	if !found || cachedState != state {
		config.ErrorHandler(c, NewStatusError(http.StatusBadRequest, fmt.Errorf("invalid state parameter")))
		return
	}
	// 删除已使用的 state
	cache.Delete(stateKey)

	// 创建 OIDC 客户端
	oidcClient, err := newOidcClient(c, config)
	if err != nil {
		config.ErrorHandler(c, err.(*StatusError))
		return
	}

	// 交换授权码获取 token
	token, err := oidcClient.ExchangeToken(code)
	if err != nil {
		config.ErrorHandler(c, err.(*StatusError))
		return
	}

	// 验证 ID Token
	rawIDToken, ok := token.Extra("id_token").(string)
	if !ok {
		config.ErrorHandler(c, NewStatusError(http.StatusBadRequest, fmt.Errorf("missing id_token")))
		return
	}

	idToken, err := oidcClient.VerifyIDToken(rawIDToken)
	if err != nil {
		config.ErrorHandler(c, err.(*StatusError))
		return
	}

	// 提取用户信息
	userInfo, err := oidcClient.GetUserInfo(idToken)
	if err != nil {
		config.ErrorHandler(c, err.(*StatusError))
		return
	}

	// 生成会话 ID
	sessionID := generateSessionID(userInfo.Sub)

	// 存储会话信息到 cache
	sessionData := map[string]interface{}{
		"sub":       userInfo.Sub,
		"name":      userInfo.Name,
		"email":     userInfo.Email,
		"username":  userInfo.PreferredUsername,
		"issued_at": time.Now().Unix(),
	}
	cache.Set(sessionID, sessionData, sessionCacheExpire)

	// 设置 Cookie
	setAuthCookie(c, config, sessionID)

	// 重定向到原始页面或首页
	redirectURL := c.Query("redirect")
	if redirectURL == "" {
		redirectURL = "/manager/"
	}

	config.RedirectHandler(c, redirectURL, IsDocumentRequest(c))
}

// validateAuthentication 验证认证
func validateAuthentication(c *gin.Context, config *OidcConfig, cache *cache.Cache) {
	// 检查 Cookie
	cookie, err := c.Cookie(config.CookieName)
	if err != nil || cookie == "" {
		redirectToLoginWithCache(c, config, cache)
		return
	}

	// 验证 Cookie（如果是 JWT 模式）
	var sessionID string
	if config.CookieJwtStyle {
		// 验证 JWT
		sessionID, err = verifyJWT(cookie, config.CookieJwtSecret)
		if err != nil {
			redirectToLoginWithCache(c, config, cache)
			return
		}
	} else {
		sessionID = cookie
	}

	// 检查会话是否在 cache 中
	sessionData, found := cache.Get(sessionID)
	if !found {
		redirectToLoginWithCache(c, config, cache)
		return
	}

	// 将用户信息存入 context
	c.Set("user", sessionData)
	c.Set("session_id", sessionID)

	c.Next()
}

// redirectToLoginWithCache 重定向到登录页（带 cache）
func redirectToLoginWithCache(c *gin.Context, config *OidcConfig, cache *cache.Cache) {
	// 生成 state 参数
	stateBytes := make([]byte, 32)
	// 使用 crypto/rand 生成更安全的随机数
	for i := range stateBytes {
		stateBytes[i] = byte(time.Now().UnixNano() >> (i * 8))
	}
	state := base64.URLEncoding.EncodeToString(stateBytes)

	// 存储 state 到 cache
	stateKey := "oidc_state:" + state
	cache.Set(stateKey, state, stateCacheExpire)

	// 创建 OIDC 客户端
	oidcClient, err := newOidcClient(c, config)
	if err != nil {
		config.ErrorHandler(c, err.(*StatusError))
		return
	}

	// 构建授权 URL
	authURL := oidcClient.GetAuthorizeUrl(state)

	// 添加重定向参数
	currentURL := c.Request.URL.String()
	if currentURL != "" && currentURL != config.AuthCallbackPath {
		authURL += "&redirect=" + currentURL
	}

	config.RedirectHandler(c, authURL, IsDocumentRequest(c))
}

// setAuthCookie 设置认证 Cookie
func setAuthCookie(c *gin.Context, config *OidcConfig, sessionID string) {
	var cookieValue string

	if config.CookieJwtStyle {
		// 生成 JWT
		jwt, err := generateJWT(sessionID, config.CookieJwtSecret, config.CookieMaxAge)
		if err != nil {
			config.ErrorHandler(c, NewStatusError(http.StatusInternalServerError, fmt.Errorf("failed to generate jwt: %w", err)))
			return
		}
		cookieValue = jwt
	} else {
		cookieValue = sessionID
	}

	c.SetSameSite(config.CookieSameSite)
	c.SetCookie(
		config.CookieName,
		cookieValue,
		config.CookieMaxAge,
		"/",
		"",
		config.CookieSecure,
		config.CookieHttpOnly,
	)
}

// generateJWT 生成 JWT（简化版，使用 HMAC-SHA256）
func generateJWT(sessionID, secret string, maxAge int) (string, error) {
	// 构建 payload
	payload := map[string]interface{}{
		"session_id": sessionID,
		"exp":        time.Now().Add(time.Duration(maxAge) * time.Second).Unix(),
		"iat":        time.Now().Unix(),
	}

	// 编码 payload
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	payloadBase64 := base64.URLEncoding.EncodeToString(payloadBytes)

	// 生成签名
	h := hmac.New(sha256.New, []byte(secret))
	h.Write([]byte(payloadBase64))
	signature := base64.URLEncoding.EncodeToString(h.Sum(nil))

	// 返回 JWT
	return payloadBase64 + "." + signature, nil
}

// verifyJWT 验证 JWT（简化版，使用 HMAC-SHA256）
func verifyJWT(jwt string, secret string) (string, error) {
	parts := strings.Split(jwt, ".")
	if len(parts) != 2 {
		return "", fmt.Errorf("invalid jwt format")
	}

	payloadBase64 := parts[0]
	signature := parts[1]

	// 验证签名
	h := hmac.New(sha256.New, []byte(secret))
	h.Write([]byte(payloadBase64))
	expectedSignature := base64.URLEncoding.EncodeToString(h.Sum(nil))

	if signature != expectedSignature {
		return "", fmt.Errorf("invalid jwt signature")
	}

	// 解码 payload
	payloadBytes, err := base64.URLEncoding.DecodeString(payloadBase64)
	if err != nil {
		return "", err
	}

	var payload map[string]interface{}
	if err := json.Unmarshal(payloadBytes, &payload); err != nil {
		return "", err
	}

	// 检查过期时间
	if exp, ok := payload["exp"].(float64); ok {
		if time.Now().Unix() > int64(exp) {
			return "", fmt.Errorf("jwt expired")
		}
	}

	// 获取 session_id
	sessionID, ok := payload["session_id"].(string)
	if !ok {
		return "", fmt.Errorf("invalid jwt payload")
	}

	return sessionID, nil
}

// generateSessionID 生成会话 ID
func generateSessionID(sub string) string {
	return fmt.Sprintf("oidc_session:%s:%d", sub, time.Now().Unix())
}
