# OIDC Client Golang

[English](README.md) | **简体中文**

基于 [Gin](https://github.com/gin-gonic/gin) 的 OpenID Connect (OIDC) 认证中间件，为 Go Web 应用提供简单易用的 OAuth2 / OIDC 身份验证能力。

[![Go Reference](https://pkg.go.dev/badge/github.com/wyicwx/oidc-client-golang.svg)](https://pkg.go.dev/github.com/wyicwx/oidc-client-golang)
[![License: MITNC](https://img.shields.io/badge/License-MITNC--1.1-blue.svg)](LICENSE)

## 功能特性

- ✅ **完整的 OIDC 授权码流程**：授权、回调、ID Token 验证、用户信息提取
- ✅ **Provider 资源缓存**：按 `IssuerURL + ClientID` 缓存 Provider，避免每次请求重新发现端点
- ✅ **存储抽象**：通过 `Storage` 接口接入任意后端，内置协程安全的 `SyncMapStorage`
- ✅ **双 Cookie 模式**：普通 Session ID 或签名 JWT Cookie
- ✅ **Bearer Token 认证**：API 客户端可通过 `Authorization: Bearer <jwt>` 头访问
- ✅ **Token 自动刷新**：access token 过期时自动使用 refresh_token 续期
- ✅ **PKCE 支持**：面向 iOS / Android 等原生客户端的 PKCE 授权
- ✅ **CSRF 防护**：随机 `state` 参数，一次性使用，5 分钟过期
- ✅ **浏览器 / API 自动区分**：浏览器请求重定向，API 请求返回 JSON
- ✅ **可扩展**：自定义错误处理、重定向处理、上下文处理

## 安装

```bash
go get github.com/wyicwx/oidc-client-golang
```

要求 Go 1.25+。

## 快速开始

```go
package main

import (
    "net/http"
    "time"

    oidcclientgolang "github.com/wyicwx/oidc-client-golang"
    "github.com/gin-gonic/gin"
    go_cache "github.com/patrickmn/go-cache"
)

func main() {
    r := gin.Default()

    config := &oidcclientgolang.Config{
        // Cookie 配置
        CookieName:      "oidc-auth",
        CookieMaxAge:    24 * 60 * 60, // 24 小时（秒）
        CookieJwtStyle:  true,
        CookieJwtSecret: "your-secret-key",
        CookieSecure:    false, // 生产环境请设为 true
        CookieHttpOnly:  true,
        CookieSameSite:  http.SameSiteLaxMode,

        // OIDC Provider 配置
        IssuerURL:    "https://your-oidc-provider.com",
        ClientID:     "your-client-id",
        ClientSecret: "your-client-secret",
        RedirectURL:  "http://localhost:8080/oidc/callback",
        Scopes:       []string{"openid", "profile", "email"},

        // 回调路径
        AuthCallbackPath: "/oidc/callback",
    }

    // 存储后端：这里使用 go-cache，也可以用内置的 oidcclientgolang.NewSyncMapStorage()
    cache := go_cache.New(5*time.Minute, 10*time.Minute)

    // 仅保护需要认证的路由
    auth := r.Group("/")
    auth.Use(oidcclientgolang.Middleware(config, cache))
    {
        auth.GET("/protected", func(c *gin.Context) {
            user := c.MustGet("user").(*oidcclientgolang.SessionData)
            sessionID := c.MustGet("session_id").(string)
            c.JSON(http.StatusOK, gin.H{"sub": user.Sub, "session_id": sessionID})
        })
    }

    r.Run(":8080")
}
```

完整可运行示例见 [examples/examples.go](examples/examples.go)。

## 配置

### Config

```go
type Config struct {
    // Cookie
    CookieName      string        // 默认 "oidc-auth"
    CookieMaxAge    int           // 有效期（秒），默认 24 小时
    CookieJwtStyle  bool          // Cookie 值是否为签名 JWT
    CookieJwtSecret string        // JWT 签名密钥，CookieJwtStyle 时必需
    CookieSecure    bool          // 仅 HTTPS 传输
    CookieHttpOnly  bool          // 禁止 JavaScript 访问
    CookieSameSite  http.SameSite // SameSite 策略

    // OIDC Provider
    IssuerURL    string   // 必需
    ClientID     string   // 必需
    ClientSecret string   // 必需
    RedirectURL  string   // 必需，需与 Provider 端注册一致
    Scopes       []string // 默认 ["openid", "profile", "email"]

    // 回调
    AuthCallbackPath string // 默认 "/oidc/callback"

    // Bearer Token
    EnableBearerTokenAuth bool // 默认 false；需要同时开启 CookieJwtStyle

    // PKCE
    EnablePKCE bool // 默认 false

    // 存储
    StorageKeyPrefix string // 默认 "oidc:"

    // 可选处理器
    ErrorHandler    func(*gin.Context, *StatusError)             // 默认 DefaultErrorHandler
    RedirectHandler func(*gin.Context, string, bool)             // 默认 DefaultRedirectHandler
    ContextHandler  func(*gin.Context, *SessionData, string)     // 默认 DefaultContextHandler
}
```

### 存储接口

```go
type Storage interface {
    Get(k string) (any, bool)
    Set(k string, x any, d time.Duration)
    Delete(k string)
}
```

中间件用它保存 `state` 和会话数据，键格式为 `{StorageKeyPrefix}:state:{state}` 和 `{StorageKeyPrefix}:session:{sessionID}`。任何满足该接口的实现都可以使用，例如 [go-cache](https://github.com/patrickmn/go-cache)、Redis 等。项目内置了基于 `sync.Map` 的实现：

```go
storage := oidcclientgolang.NewSyncMapStorage()
```

> 注意：中间件会通过 JSON 序列化/反序列化读取会话数据，因此存储后端需能保存结构化对象（或其 JSON 表示）。

### 处理器

```go
// 错误处理：默认返回 JSON {"message": "..."} 和对应状态码
func DefaultErrorHandler(c *gin.Context, err *StatusError)

// 重定向处理：浏览器请求 302 到 url，否则返回 401 JSON {"result": url}
func DefaultRedirectHandler(c *gin.Context, url string, isDocumentRequest bool)

// 上下文处理：将用户信息和会话 ID 写入 gin.Context
func DefaultContextHandler(c *gin.Context, sessionData *SessionData, sessionID string)
```

自定义示例：

```go
config.RedirectHandler = func(c *gin.Context, url string, isDocumentRequest bool) {
    if isDocumentRequest {
        c.Redirect(http.StatusFound, url)
    } else {
        c.JSON(http.StatusUnauthorized, gin.H{
            "error":     "authentication_required",
            "login_url": url,
        })
    }
    c.Abort()
}
```

### 请求类型判断

```go
// Accept 头不含 application/json 即视为浏览器文档请求
func IsDocumentRequest(c *gin.Context) bool
```

## 获取用户信息

认证通过后，`ContextHandler` 会把 `*SessionData` 写入 `"user"`，把会话 ID 写入 `"session_id"`：

```go
type SessionData struct {
    Sub      string        `json:"sub"`      // 用户唯一标识
    Name     string        `json:"name"`     // 姓名
    Email    string        `json:"email"`    // 邮箱
    Nickname string        `json:"nickname"` // 昵称
    IssuedAt int64         `json:"issuedAt"` // 会话创建时间（Unix 秒）
    Token    *oauth2.Token `json:"token"`    // OAuth2 token（含 refresh_token）
}
```

```go
auth.GET("/profile", func(c *gin.Context) {
    user := c.MustGet("user").(*oidcclientgolang.SessionData)
    c.JSON(http.StatusOK, gin.H{
        "sub":      user.Sub,
        "name":     user.Name,
        "email":    user.Email,
        "nickname": user.Nickname,
        "issued_at": user.IssuedAt,
    })
})
```

## Bearer Token 认证

启用后，API 客户端可使用与 Cookie 相同的 JWT 作为 Bearer token：

```go
config := &oidcclientgolang.Config{
    // ... 其他配置
    CookieJwtStyle:        true,
    CookieJwtSecret:       "your-secret-key",
    EnableBearerTokenAuth: true,
}
```

```go
req, _ := http.NewRequest("GET", "http://localhost:8080/api/user", nil)
req.Header.Set("Authorization", "Bearer "+jwtToken)
```

- Bearer token 和 Cookie 可以同时启用，任一有效即通过
- Bearer token 验证失败时静默回退到 Cookie 认证
- Bearer token 的获取方式与 Cookie 一致：完成一次 OIDC 流程后，从 `CookieName` Cookie 中取出 JWT 值

## Token 自动刷新

会话中保存了完整的 `oauth2.Token`。每次请求时，中间件会检查其有效期：

- token 有效 → 直接放行
- token 已过期且含 `refresh_token` → 自动向 Provider 刷新，并回写会话（按 `CookieMaxAge` 续期）
- token 已过期且无 `refresh_token` → 返回 `401`
- `Token` 为 nil（纯会话）→ 直接放行

要使用此功能，请在 Provider 端确保授权请求包含 `offline_access` scope（部分 Provider 需要显式声明才会签发 refresh_token）。

## PKCE（原生客户端）

iOS / Android 等原生客户端可使用 PKCE 完成授权：

```go
config := &oidcclientgolang.Config{
    // ... 其他配置
    EnablePKCE: true,
}
```

流程：

1. 客户端生成 `code_verifier`（43–128 字符，`[A-Za-z0-9-._~]`）
2. 客户端计算 `code_challenge = BASE64URL(SHA256(code_verifier))`
3. 客户端携带 `code_challenge` 和 `code_challenge_method=S256` 发起授权请求
4. 授权完成后，客户端请求 `{AuthCallbackPath}?code=...&code_verifier=...&redirect_uri=...`
5. 中间件使用 `code_verifier`（和 `redirect_uri`）完成 token 交换，并设置 Cookie

说明：

- **动态检测**：仅当 `EnablePKCE=true` 且回调请求带 `code_verifier` 时才进入 PKCE 模式，否则走普通流程
- **`state` 可选**：PKCE 模式下不校验 `state` 缓存（state 由客户端自行生成），但仍建议客户端自行校验以防 CSRF
- **`redirect_uri`**：PKCE 模式下从回调参数读取并传给 Provider，非 PKCE 模式始终使用 `Config.RedirectURL`
- 服务端会校验 `code_verifier` 的长度和字符集（RFC 7636）

## 认证流程

```text
  |浏览器                    |中间件                       |Provider |
  |                          |                             |         |
  | GET /protected           |                             |         |
  |------------------------> |                             |         |
  |                          | 无有效 Cookie/Bearer        |         |
  | 302 -> 授权 URL(+state)  |                             |         |
  |<------------------------ |                             |         |
  |                          |                             |         |
  | GET /authorize           |                             |         |
  |----------------------------------------------------------------->|
  | 302 -> callback?code     |                             |         |
  |-----------------------------------------------------------------<|
  |                          |                             |         |
  | GET /oidc/callback       |                             |         |
  |------------------------> | 校验 state / code_verifier  |         |
  |                          | POST /token (code)          |         |
  |                          |---------------------------> |         |
  |                          | id_token + access_token     |         |
  |                          |<--------------------------- |         |
  |                          | 验证 ID Token, 建立会话     |         |
  | 302 -> 原始页面 + Cookie |                             |         |
  |<------------------------ |                             |         |
```

1. 用户访问受保护资源
2. 中间件依次检查 Bearer token、Cookie 中的会话；均无效则生成 `state` 存入 Storage 并重定向到授权页
3. 用户在 Provider 完成认证，Provider 回调 `AuthCallbackPath`
4. 中间件校验 `state`（或 PKCE 的 `code_verifier`），交换 token，验证 ID Token
5. 创建会话写入 Storage，设置 Cookie，重定向回原始页面
6. 后续请求直接通过会话校验；access token 过期时自动刷新

## API 概览

```go
// 创建中间件
func Middleware(config *Config, storage Storage) gin.HandlerFunc

// 带状态码的错误
func NewStatusError(code int, err error) *StatusError

// 判断是否为浏览器文档请求
func IsDocumentRequest(c *gin.Context) bool

// 内置存储
func NewSyncMapStorage() *SyncMapStorage
```

## 测试

```bash
go test -v ./...
go test -v -run TestMiddlewareCachesProvider
go test -v -cover ./...
```

| 文件 | 覆盖内容 |
|---|---|
| `middleware_test.go` | Provider 缓存 |
| `bearer_auth_test.go` | Bearer token 认证与配置校验 |
| `pkce_callback_test.go` | `code_verifier` 格式校验 |
| `pkce_callback_integration_test.go` | PKCE 回调集成流程 |
| `refresh_test.go` | Token 自动刷新 |

## 架构设计

- **Provider 缓存**：全局 `sync.Map`，键为 `IssuerURL + ":" + ClientID`，值包含 `Provider`、`IDTokenVerifier`、`oauth2.Config`
- **会话管理**：会话 ID 为 `md5(sub:timestamp)`，会话数据以 `CookieMaxAge` 为 TTL 保存在 Storage
- **协程安全**：Provider 缓存与 `SyncMapStorage` 均基于 `sync.Map`，无显式锁

## 依赖项

- [github.com/coreos/go-oidc](https://github.com/coreos/go-oidc) — OIDC 核心
- [github.com/gin-gonic/gin](https://github.com/gin-gonic/gin) — Web 框架
- [golang.org/x/oauth2](https://golang.org/x/oauth2) — OAuth2 客户端
- [github.com/golang-jwt/jwt/v5](https://github.com/golang-jwt/jwt) — JWT 签名与验证

## 贡献

欢迎提交 Issue 和 Pull Request。

## 许可证

[MIT + No Capture License (MITNC-1.1)](LICENSE) — SPDX：`LicenseRef-MITNC-1.1`。

MITNC 是 **source-available**（源码可见）许可证，并非 OSI 认证的开源许可证：条款基本与 MIT 一致，但额外**排除**了"捕获"（capture）本作品的实体（例如在公开第三方作品上训练通用/基础 AI 模型、却不向公众开放同等能力的组织）。被排除方不得使用本仓库的任何授权。完整条款见 [LICENSE](LICENSE)。

Copyright © 2026 wyicwx。
