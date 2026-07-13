package oidcclientgolang

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"golang.org/x/oauth2"
)

// SessionData 会话数据
type SessionData struct {
	Sub      string        `json:"sub"`
	Name     string        `json:"name"`
	Email    string        `json:"email"`
	Nickname string        `json:"nickname"`
	IssuedAt int64         `json:"issuedAt"`
	Token    *oauth2.Token `json:"token"`
}

// Config OIDC 认证配置
type Config struct {
	// Cookie 配置
	CookieName      string
	CookieMaxAge    int
	CookieJwtStyle  bool
	CookieJwtSecret string
	CookieSecure    bool
	CookieHttpOnly  bool
	CookieSameSite  http.SameSite

	// OIDC 配置
	IssuerURL    string
	ClientID     string
	ClientSecret string
	RedirectURL  string
	Scopes       []string

	// 回调配置
	AuthCallbackPath string

	// Bearer Token 配置
	EnableBearerTokenAuth bool // 是否启用 Bearer token 认证（默认：false）

	// PKCE 配置
	EnablePKCE bool // 是否启用 PKCE 模式（默认：false）

	// 缓存配置
	StorageKeyPrefix string

	// 处理器
	ErrorHandler    func(*gin.Context, *StatusError)
	RedirectHandler func(*gin.Context, string, bool)
	ContextHandler  func(*gin.Context, *SessionData, string)
}

// StatusError 状态错误
type StatusError struct {
	code int
	err  error
}

// NewStatusError 创建状态错误
func NewStatusError(code int, err error) *StatusError {
	return &StatusError{code: code, err: err}
}

// Error 实现 error 接口
func (e *StatusError) Error() string {
	return e.err.Error()
}

// Code 返回状态码
func (e *StatusError) Code() int {
	return e.code
}

// SetDefaults 设置默认值
func (c *Config) SetDefaults() {
	if c.CookieName == "" {
		c.CookieName = "oidc-auth"
	}
	if c.CookieMaxAge == 0 {
		c.CookieMaxAge = 24 * 60 * 60 // 24 小时
	}
	if c.CookieJwtStyle {
		if c.CookieJwtSecret == "" {
			panic("oidc: CookieJwtSecret is required")
		}
	}
	// Bearer Token 认证依赖 JWT，必须启用 CookieJwtStyle
	if c.EnableBearerTokenAuth && !c.CookieJwtStyle {
		panic("oidc: EnableBearerTokenAuth requires CookieJwtStyle to be enabled")
	}
	if c.IssuerURL == "" {
		panic("oidc: IssuerURL is required")
	}
	if c.ClientID == "" {
		panic("oidc: ClientID is required")
	}
	if c.ClientSecret == "" {
		panic("oidc: ClientSecret is required")
	}
	if len(c.Scopes) == 0 {
		c.Scopes = []string{"openid", "profile", "email"}
	}
	if c.AuthCallbackPath == "" {
		c.AuthCallbackPath = "/oidc/callback"
	}
	if c.StorageKeyPrefix == "" {
		c.StorageKeyPrefix = "oidc:"
	}
	if c.ErrorHandler == nil {
		c.ErrorHandler = DefaultErrorHandler
	}
	if c.RedirectHandler == nil {
		c.RedirectHandler = DefaultRedirectHandler
	}
	if c.ContextHandler == nil {
		c.ContextHandler = DefaultContextHandler
	}
}

// DefaultErrorHandler 默认错误处理器
func DefaultErrorHandler(c *gin.Context, err *StatusError) {
	c.JSON(err.Code(), gin.H{
		"message": err.Error(),
	})
	c.Abort()
}

// DefaultRedirectHandler 默认重定向处理器
func DefaultRedirectHandler(c *gin.Context, url string, isDocumentRequest bool) {
	if isDocumentRequest {
		c.Redirect(http.StatusFound, url)
	} else {
		c.JSON(http.StatusUnauthorized, gin.H{
			"result": url,
		})
	}
	c.Abort()
}

// DefaultContextHandler 默认上下文处理器，将用户信息存入 gin context
func DefaultContextHandler(c *gin.Context, sessionData *SessionData, sessionID string) {
	c.Set("user", sessionData)
	c.Set("session_id", sessionID)
}

// IsDocumentRequest 判断是否为文档请求
func IsDocumentRequest(c *gin.Context) bool {
	// 检查 Accept 头
	accept := c.Request.Header.Get("Accept")
	return !strings.Contains(accept, "application/json")
}
