package main

import (
	"fmt"
	"net/http"
	"time"

	oidcclientgolang "git.nas.hexwoo.com/hexwoo/oidc-client-golang"
	"github.com/gin-gonic/gin"
	go_cache "github.com/patrickmn/go-cache"
)

func main() {
	// 创建 Gin 引擎
	r := gin.Default()

	// 配置 OIDC 客户端
	// 注意：以下为示例配置，请在生产环境中替换为实际值
	config := &oidcclientgolang.OidcConfig{
		// Cookie 配置
		CookieName:      "oidc-auth-example",
		CookieMaxAge:    24 * 60 * 60,                              // 24小时
		CookieJwtStyle:  true,                                      // 启用 JWT Cookie 模式
		CookieJwtSecret: "example-secret-key-change-in-production", // 生产环境请更改此密钥
		CookieSecure:    false,                                     // 开发环境设为 false，生产环境设为 true (HTTPS)
		CookieHttpOnly:  true,
		CookieSameSite:  http.SameSiteLaxMode,

		// OIDC Provider 配置（请替换为实际的 OIDC Provider 配置）
		IssuerURL:    "https://oidc-provider.example.com",   // OIDC Provider 的 URL
		ClientID:     "your-client-id",                      // 客户端 ID
		ClientSecret: "your-client-secret",                  // 客户端密钥
		RedirectURL:  "http://localhost:8080/oidc/callback", // 回调 URL

		// OAuth2 Scopes
		Scopes: []string{"openid", "profile", "email"},

		// 回调路径配置
		AuthCallbackPath: "/oidc/callback",

		// 自定义重定向处理器（可选）
		RedirectHandler: customRedirectHandler,

		// 自定义错误处理器（可选）
		ErrorHandler: customErrorHandler,
	}

	// 创建缓存实例
	// 用于存储 state 和 session 数据
	// 清理间隔：5分钟，默认过期时间：10分钟
	cache := go_cache.New(5*time.Minute, 10*time.Minute)

	// 创建 OIDC 中间件
	oidcMiddleware := oidcclientgolang.Middleware(config, cache)

	// 公开路由 - 无需认证即可访问
	r.GET("/public", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"message": "这是公开资源，无需认证即可访问",
		})
	})

	// 受保护路由组 - 需要认证才能访问
	auth := r.Group("/")
	auth.Use(oidcMiddleware)
	{
		// 基础受保护路由
		auth.GET("/protected", func(c *gin.Context) {
			user, exists := c.Get("user")
			sessionID, _ := c.Get("session_id")

			if !exists {
				c.JSON(http.StatusUnauthorized, gin.H{
					"error": "未找到用户信息",
				})
				return
			}

			c.JSON(http.StatusOK, gin.H{
				"message":       "这是受保护的资源，需要认证才能访问",
				"authenticated": true,
				"session_id":    sessionID,
				"user":          user,
			})
		})

		// 用户资料路由 - 展示详细用户信息
		auth.GET("/profile", func(c *gin.Context) {
			userInterface, exists := c.Get("user")
			if !exists {
				c.JSON(http.StatusUnauthorized, gin.H{
					"error": "未找到用户信息",
				})
				return
			}

			user, ok := userInterface.(map[string]interface{})
			if !ok {
				c.JSON(http.StatusInternalServerError, gin.H{
					"error": "用户信息格式错误",
				})
				return
			}

			c.JSON(http.StatusOK, gin.H{
				"sub":       user["sub"],
				"name":      user["name"],
				"email":     user["email"],
				"username":  user["username"],
				"issued_at": user["issued_at"],
				"message":   "用户资料信息",
			})
		})

		// 会话信息路由
		auth.GET("/session", func(c *gin.Context) {
			sessionID, exists := c.Get("session_id")
			if !exists {
				c.JSON(http.StatusUnauthorized, gin.H{
					"error": "未找到会话信息",
				})
				return
			}

			c.JSON(http.StatusOK, gin.H{
				"session_id": sessionID,
				"message":    "当前会话信息",
			})
		})
	}

	// 启动服务器
	fmt.Println("服务器启动在 :8080")
	fmt.Println("公开路由: http://localhost:8080/public")
	fmt.Println("受保护路由: http://localhost:8080/protected")
	fmt.Println("用户资料: http://localhost:8080/profile")
	r.Run(":8080")
}

// customRedirectHandler 自定义重定向处理器
// 根据请求类型决定是重定向还是返回 JSON 响应
func customRedirectHandler(c *gin.Context, url string, isDocumentRequest bool) {
	if isDocumentRequest {
		// 浏览器请求，执行重定向
		c.Redirect(http.StatusFound, url)
	} else {
		// API 请求，返回 JSON 响应
		c.JSON(http.StatusUnauthorized, gin.H{
			"error":     "authentication_required",
			"message":   "需要认证才能访问此资源",
			"login_url": url,
		})
	}
	c.Abort()
}

// customErrorHandler 自定义错误处理器
// 统一处理认证过程中的错误
func customErrorHandler(c *gin.Context, err *oidcclientgolang.StatusError) {
	c.JSON(err.Code(), gin.H{
		"error": err.Error(),
		"code":  err.Code(),
	})
	c.Abort()
}
