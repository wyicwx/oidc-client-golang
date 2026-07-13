package oidcclientgolang

import (
	"crypto/md5"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	jwt "github.com/golang-jwt/jwt/v5"
	"golang.org/x/oauth2"
)

const (
	// stateCacheExpire state 参数缓存过期时间（5分钟）
	stateCacheExpire = 5 * time.Minute
)

// Middleware 创建 OIDC 认证中间件
func Middleware(config *Config, storage Storage) gin.HandlerFunc {
	// 设置默认值
	config.SetDefaults()

	return func(c *gin.Context) {
		path := c.Request.URL.Path

		oidcClient, err := newOidcClient(c, config)
		if err != nil {
			config.ErrorHandler(c, NewStatusError(http.StatusInternalServerError, fmt.Errorf("failed to create OIDC client: %w", err)))
			return
		}

		if path == config.AuthCallbackPath {
			// 处理回调
			handleCallback(c, oidcClient, storage)
		} else {
			// 验证认证
			validateAuthentication(c, oidcClient, storage)
		}
	}
}

// handleCallback 处理 OIDC 回调
func handleCallback(c *gin.Context, oidcClient *oidcClient, storage Storage) {
	config := oidcClient.GetConfig()

	// 获取参数
	code := c.Query("code")
	state := c.Query("state")
	codeVerifier := c.Query("code_verifier") // 新增：接收 code_verifier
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

	// 判断是否使用 PKCE 校验逻辑：必须同时满足 EnablePKCE=true 且 codeVerifier 非空
	isPKCEMode := config.EnablePKCE && codeVerifier != ""

	var redirectURI string
	if isPKCEMode {
		// PKCE 模式下的验证

		// 验证 code_verifier 长度（RFC 7636 要求 43-128 字符）
		if len(codeVerifier) < 43 || len(codeVerifier) > 128 {
			config.ErrorHandler(c, NewStatusError(http.StatusBadRequest, fmt.Errorf("code_verifier length must be between 43 and 128 characters, got %d", len(codeVerifier))))
			return
		}

		// 验证 code_verifier 字符集（只包含字母、数字、'-'、'.'、'_'、'~'）
		if !isValidCodeVerifier(codeVerifier) {
			config.ErrorHandler(c, NewStatusError(http.StatusBadRequest, fmt.Errorf("code_verifier contains invalid characters")))
			return
		}

		// PKCE 模式下获取 redirect_uri 参数（从 callback URL 参数获取）
		redirectURI = c.Query("redirect_uri")

		// PKCE 模式下 state 参数是可选的（不验证缓存）
		// 不做任何 state 验证，直接跳过

	} else {
		// 非 PKCE 模式：必须验证 state（防 CSRF）
		if state == "" {
			config.ErrorHandler(c, NewStatusError(http.StatusBadRequest, fmt.Errorf("missing state parameter")))
			return
		}

		// 验证 state cache
		stateKey := config.StorageKeyPrefix + ":state:" + state
		cachedState, found := storage.Get(stateKey)
		if !found || cachedState != state {
			config.ErrorHandler(c, NewStatusError(http.StatusBadRequest, fmt.Errorf("invalid state parameter")))
			return
		}
		// 删除已使用的 state
		storage.Delete(stateKey)
	}

	// 交换授权码获取 token
	// PKCE 模式：传递 code_verifier 和 redirect_uri
	// 非 PKCE 模式：传递空字符串作为 code_verifier 和 redirect_uri
	token, err := oidcClient.ExchangeToken(code, codeVerifier, redirectURI)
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
	sessionData := &SessionData{
		Sub:      userInfo.Sub,
		Name:     userInfo.Name,
		Email:    userInfo.Email,
		Nickname: userInfo.Nickname,
		IssuedAt: time.Now().Unix(),
		Token:    token,
	}

	sessionCacheExpire := time.Duration(config.CookieMaxAge) * time.Second
	storage.Set(config.StorageKeyPrefix+":session:"+sessionID, sessionData, sessionCacheExpire)

	// 设置 Cookie
	setAuthCookie(c, config, sessionID)

	// 重定向到原始页面或首页
	redirectURL := c.Query("redirect")
	if redirectURL == "" {
		redirectURL = "/"
	}

	config.RedirectHandler(c, redirectURL, IsDocumentRequest(c))
}

// isValidCodeVerifier 验证 code_verifier 格式
func isValidCodeVerifier(verifier string) bool {
	if verifier == "" {
		return false
	}

	// RFC 7636: code_verifier 只能包含字母、数字、'-'、'.'、'_'、'~'
	for _, c := range verifier {
		isAlphaNum := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
		if !isAlphaNum && c != '-' && c != '.' && c != '_' && c != '~' {
			return false
		}
	}

	return true
}

// validateAuthentication 验证认证
func validateAuthentication(c *gin.Context, oidcClient *oidcClient, storage Storage) {
	config := oidcClient.GetConfig()
	var sessionID string
	var err error

	// 尝试 Bearer token 认证（如果启用）
	if config.EnableBearerTokenAuth {
		if authHeader := c.GetHeader("Authorization"); authHeader != "" {
			// 提取 Bearer token
			if jwtToken := strings.TrimPrefix(authHeader, "Bearer "); jwtToken != authHeader {
				// 验证 JWT token
				if sid, jwtErr := verifyJWT(jwtToken, config.CookieJwtSecret); jwtErr == nil {
					sessionID = sid
				}
				// 如果 JWT 验证失败，静默失败，尝试 Cookie 认证
			}
		}
	}

	// 回退到 Cookie 认证
	if sessionID == "" {
		cookie, cookieErr := c.Cookie(config.CookieName)
		if cookieErr != nil || cookie == "" {
			redirectToLogin(c, oidcClient, storage)
			return
		}

		// 验证 Cookie（如果是 JWT 模式）
		if config.CookieJwtStyle {
			// 验证 JWT
			sessionID, err = verifyJWT(cookie, config.CookieJwtSecret)
			if err != nil {
				// JWT 验证失败，清理无效的 cookie
				clearAuthCookie(c, config)
				redirectToLogin(c, oidcClient, storage)
				return
			}
		} else {
			sessionID = cookie
		}
	}

	// 检查会话是否在 cache 中
	session, found := storage.Get(config.StorageKeyPrefix + ":session:" + sessionID)

	if !found {
		// session 不存在，清理无效的 cookie
		clearAuthCookie(c, config)
		redirectToLogin(c, oidcClient, storage)
		return
	}

	sessionData := &SessionData{}
	if err := jsonCopy(session, sessionData); err != nil {
		config.ErrorHandler(c, NewStatusError(http.StatusInternalServerError, fmt.Errorf("failed to decode session data: %w", err)))
		return
	}

	// 仅当存在 oauth2 token 且已过期时才尝试刷新。
	// Token 为 nil 表示纯会话（如 Bearer/JWT 场景），不涉及 token 过期，直接放行。
	if sessionData.Token != nil && !sessionData.Token.Valid() {
		// 无 refresh_token 无法刷新，交由 ErrorHandler 处理
		if sessionData.Token.RefreshToken == "" {
			config.ErrorHandler(c, NewStatusError(http.StatusUnauthorized, fmt.Errorf("token is expired and no refresh token available")))
			return
		}

		// 用 refresh_token 刷新 token
		newToken, err := oidcClient.RefreshToken(sessionData.Token)
		if err != nil {
			config.ErrorHandler(c, err.(*StatusError))
			return
		}

		// 刷新成功：更新会话数据并回写 storage（按 CookieMaxAge 续期）
		sessionData.Token = newToken
		sessionData.IssuedAt = time.Now().Unix()
		sessionCacheExpire := time.Duration(config.CookieMaxAge) * time.Second
		storage.Set(config.StorageKeyPrefix+":session:"+sessionID, sessionData, sessionCacheExpire)
	}

	// 将用户信息存入 context
	config.ContextHandler(c, sessionData, sessionID)

	c.Next()
}

// redirectToLogin 重定向到登录页
func redirectToLogin(c *gin.Context, oidcClient *oidcClient, storage Storage) {
	config := oidcClient.GetConfig()

	// 生成安全的 state 参数
	state, err := oidcClient.GenerateState()
	if err != nil {
		config.ErrorHandler(c, NewStatusError(http.StatusInternalServerError, fmt.Errorf("failed to generate state: %w", err)))
		return
	}

	// 存储 state 到 cache
	stateKey := config.StorageKeyPrefix + ":state:" + state
	storage.Set(stateKey, state, stateCacheExpire)

	oauthOpts := make([]oauth2.AuthCodeOption, 0)
	// 添加重定向参数
	currentURL := c.Request.URL.String()
	if currentURL != "" && currentURL != config.AuthCallbackPath {
		oauthOpts = append(oauthOpts, oauth2.SetAuthURLParam("redirect", currentURL))
	}

	// 构建授权 URL
	authURL := oidcClient.GetAuthorizeUrl(state, oauthOpts...)

	config.RedirectHandler(c, authURL, IsDocumentRequest(c))
}

// setAuthCookie 设置认证 Cookie
func setAuthCookie(c *gin.Context, config *Config, sessionID string) {
	var cookieValue string

	if config.CookieJwtStyle {
		// 创建 JWT claims
		claims := jwt.MapClaims{
			"session_id": sessionID,
			"exp":        time.Now().Add(time.Second * time.Duration(config.CookieMaxAge)).Unix(),
			"iat":        time.Now().Unix(),
		}

		// 创建 JWT token
		token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)

		// 生成签名 token
		tokenString, err := token.SignedString([]byte(config.CookieJwtSecret))
		if err != nil {
			config.ErrorHandler(c, NewStatusError(http.StatusInternalServerError, fmt.Errorf("failed to generate jwt: %w", err)))
			return
		}

		cookieValue = tokenString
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

// clearAuthCookie 清除认证 Cookie
func clearAuthCookie(c *gin.Context, config *Config) {
	c.SetSameSite(config.CookieSameSite)
	// 通过设置 MaxAge 为 -1 来删除 cookie
	c.SetCookie(
		config.CookieName,
		"",
		-1, // MaxAge 为 -1 表示立即删除 cookie
		"/",
		"",
		config.CookieSecure,
		config.CookieHttpOnly,
	)
}

// verifyJWT 验证 JWT（使用标准 JWT 库）
func verifyJWT(tokenString string, secret string) (string, error) {
	// 解析 JWT
	token, err := jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
		// 验证签名算法
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return []byte(secret), nil
	})

	if err != nil {
		return "", fmt.Errorf("failed to parse jwt: %w", err)
	}

	// 验证 token 并提取 claims
	if claims, ok := token.Claims.(jwt.MapClaims); ok && token.Valid {
		// 检查过期时间
		if exp, ok := claims["exp"].(float64); ok {
			if time.Now().Unix() > int64(exp) {
				return "", fmt.Errorf("jwt expired")
			}
		}

		// 获取 session_id
		sessionID, ok := claims["session_id"].(string)
		if !ok {
			return "", fmt.Errorf("invalid jwt payload")
		}

		return sessionID, nil
	}

	return "", fmt.Errorf("invalid jwt token")
}

// generateSessionID 生成会话 ID
func generateSessionID(sub string) string {
	// 使用 MD5 哈希 sub 和时间戳生成会话 ID
	data := fmt.Sprintf("%s:%d", sub, time.Now().Unix())

	return fmt.Sprintf("%x", md5.Sum([]byte(data)))
}

// jsonCopy 深拷贝 any 类型的值到目标结构体
func jsonCopy(src any, dst any) error {
	// 1. 将 any 序列化为 json bytes
	bytes, err := json.Marshal(src)
	if err != nil {
		return err
	}
	// 2. 将 bytes 反序列化到目标结构体
	return json.Unmarshal(bytes, dst)
}
