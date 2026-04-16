# OIDC Client Golang

一个基于 Gin 框架的 OpenID Connect (OIDC) 认证中间件，为 Go 应用提供简单易用的 OAuth2/OIDC 身份验证功能。

## 功能特性

- ✅ **完整的 OIDC 流程支持**：授权码流程、ID Token 验证、用户信息提取
- ✅ **Provider 资源缓存**：使用 `sync.Map` 缓存 OIDC Provider，避免重复创建，提升性能
- ✅ **灵活的存储抽象**：通过 `Storage` 接口支持多种存储后端
- ✅ **双 Cookie 模式**：支持普通 Session ID 和 JWT 加密 Cookie
- ✅ **Bearer Token 认证**：支持通过 Authorization 头发送 JWT token 进行认证
- ✅ **CSRF 防护**：使用随机 state 参数防止 CSRF 攻击
- ✅ **智能请求处理**：自动识别浏览器请求和 API 请求，返回适当的响应
- ✅ **可扩展设计**：支持自定义错误处理器和重定向处理器
- ✅ **协程安全**：所有核心组件均为协程安全实现

## 安装

```bash
go get git.nas.hexwoo.com/hexwoo/oidc-client-golang
```

## 快速开始

### 基本使用

```go
package main

import (
    "net/http"
    "time"

    oidcclientgolang "git.nas.hexwoo.com/hexwoo/oidc-client-golang"
    "github.com/gin-gonic/gin"
    go_cache "github.com/patrickmn/go-cache"
)

func main() {
    r := gin.Default()

    // 配置 OIDC 客户端
    config := &oidcclientgolang.Config{
        CookieName:      "oidc-auth",
        CookieMaxAge:    24 * 60 * 60,
        CookieJwtStyle:  true,
        CookieJwtSecret: "your-secret-key",
        CookieSecure:    false,
        CookieHttpOnly:  true,
        CookieSameSite:  http.SameSiteLaxMode,

        IssuerURL:    "https://your-oidc-provider.com",
        ClientID:     "your-client-id",
        ClientSecret: "your-client-secret",
        RedirectURL:  "http://localhost:8080/oidc/callback",
        Scopes:       []string{"openid", "profile", "email"},

        AuthCallbackPath: "/oidc/callback",
    }

    // 创建缓存实例
    cache := go_cache.New(5*time.Minute, 10*time.Minute)

    // 应用中间件
    r.Use(oidcclientgolang.Middleware(config, cache))

    // 受保护的路由
    r.GET("/protected", func(c *gin.Context) {
        user, _ := c.Get("user")
        c.JSON(200, gin.H{"user": user})
    })

    r.Run(":8080")
}
```

## 配置说明

### Config 结构体

```go
type Config struct {
    // Cookie 配置
    CookieName      string        // Cookie 名称，默认 "oidc-auth"
    CookieMaxAge    int           // Cookie 最大年龄（秒），默认 24 小时
    CookieJwtStyle  bool          // 是否使用 JWT 格式 Cookie
    CookieJwtSecret string        // JWT 签名密钥（必需）
    CookieSecure    bool          // 是否仅 HTTPS 传输
    CookieHttpOnly  bool          // 是否禁止 JavaScript 访问
    CookieSameSite  http.SameSite // SameSite 策略

    // OIDC 配置
    IssuerURL    string   // OIDC Provider URL（必需）
    ClientID     string   // 客户端 ID（必需）
    ClientSecret string   // 客户端密钥（必需）
    RedirectURL  string   // 回调 URL（必需）
    Scopes       []string // OAuth2 作用域，默认 ["openid", "profile", "email"]

    // 回调配置
    AuthCallbackPath string // 回调路径，默认 "/oidc/callback"

    // Bearer Token 配置
    EnableBearerTokenAuth bool // 是否启用 Bearer token 认证，默认 false

    // 缓存配置
    StorageKeyPrefix string // 存储键前缀，默认 "oidc:"

    // 处理器（可选）
    ErrorHandler    func(*gin.Context, *StatusError)     // 自定义错误处理器
    RedirectHandler func(*gin.Context, string, bool)     // 自定义重定向处理器
}
```

### 存储接口

```go
type Storage interface {
    Get(k string) (any, bool)        // 获取键值
    Set(k string, x any, d time.Duration) // 设置键值和过期时间
    Delete(k string)                 // 删除键值
}
```

项目提供了基于 `sync.Map` 的默认实现：

```go
storage := oidcclientgolang.NewSyncMapStorage()
```

## 使用示例

### 自定义处理器

```go
// 自定义错误处理器
func customErrorHandler(c *gin.Context, err *oidcclientgolang.StatusError) {
    c.JSON(err.Code(), gin.H{
        "error": err.Error(),
        "code":  err.Code(),
    })
    c.Abort()
}

// 自定义重定向处理器
func customRedirectHandler(c *gin.Context, url string, isDocumentRequest bool) {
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

config := &oidcclientgolang.Config{
    // ... 其他配置
    ErrorHandler:    customErrorHandler,
    RedirectHandler: customRedirectHandler,
}
```

### 获取用户信息

```go
r.GET("/profile", func(c *gin.Context) {
    userInterface, exists := c.Get("user")
    if !exists {
        c.JSON(401, gin.H{"error": "未认证"})
        return
    }

    user := userInterface.(map[string]interface{})
    c.JSON(200, gin.H{
        "sub":      user["sub"],               // 用户唯一标识
        "name":     user["name"],              // 用户姓名
        "email":    user["email"],             // 用户邮箱
        "username": user["username"],          // 用户名
        "issued_at": user["issued_at"],        // 会话创建时间
    })
})
```

### 使用不同存储后端

```go
// 使用 Redis 作为存储后端（示例）
type RedisStorage struct {
    client *redis.Client
}

func (r *RedisStorage) Get(k string) (any, bool) {
    val, err := r.client.Get(context.Background(), k).Result()
    if err != nil {
        return nil, false
    }
    return val, true
}

func (r *RedisStorage) Set(k string, x any, d time.Duration) {
    r.client.Set(context.Background(), k, x, d)
}

func (r *RedisStorage) Delete(k string) {
    r.client.Del(context.Background(), k)
}

// 使用 Redis 存储
redisStorage := &RedisStorage{client: redisClient}
r.Use(oidcclientgolang.Middleware(config, redisStorage))
```

### 使用 Bearer Token 认证

启用 Bearer token 认证后，客户端可以通过 `Authorization: Bearer <jwt_token>` 头进行认证：

```go
config := &oidcclientgolang.Config{
    // ... 其他配置
    CookieJwtStyle:       true,  // Bearer token 认证需要启用 JWT
    CookieJwtSecret:      "your-secret-key-min-32-chars",
    EnableBearerTokenAuth: true,  // 启用 Bearer token 认证
}
```

**API 客户端使用示例**：

```go
// 1. 首次登录获取 Cookie（通过浏览器或 OIDC 流程）
// 2. 从 Cookie 中提取 JWT token
// 3. 在后续 API 请求中使用 Bearer token

client := &http.Client{}
req, _ := http.NewRequest("GET", "http://localhost:8080/api/user", nil)
req.Header.Set("Authorization", "Bearer "+jwtToken)
resp, err := client.Do(req)
```

**重要说明**：
- Bearer token 认证需要启用 `CookieJwtStyle`
- Bearer token 和 Cookie 认证可以同时使用，任一有效即可
- 如果 Bearer token 无效，系统会自动回退到 Cookie 认证

## 认证流程

1. **用户访问受保护资源**
   - 中间件检查 Cookie 中的会话信息

2. **未认证处理**
   - 生成随机 state 参数（防 CSRF）
   - 将 state 存储到缓存（5 分钟过期）
   - 重定向到 OIDC Provider 授权页面

3. **用户授权**
   - 用户在 Provider 页面完成登录授权
   - Provider 携带授权码回调到应用

4. **回调处理**
   - 验证 state 参数
   - 使用授权码交换 access_token 和 id_token
   - 验证 ID Token 签名和有效性
   - 提取用户信息创建会话
   - 设置 Cookie 并重定向到原始页面

5. **后续请求**
   - 中间件检查 Bearer token 或 Cookie 中的会话信息
   - 如果启用了 Bearer token 认证，优先验证 Authorization 头
   - 如果 Bearer token 无效或未启用，回退到 Cookie 认证
   - 验证通过后，将用户信息存入 Gin Context
   - 允许访问受保护资源

## API 文档

### Middleware 函数

```go
func Middleware(config *Config, storage Storage) gin.HandlerFunc
```

创建 OIDC 认证中间件。

### 辅助函数

```go
func IsDocumentRequest(c *gin.Context) bool
```

判断请求是否为浏览器文档请求（通过 Accept 头判断）。

```go
func NewStatusError(code int, err error) *StatusError
```

创建带状态码的错误对象。

## 测试

```bash
# 运行所有测试
go test -v ./...

# 运行特定测试
go test -v -run TestMiddlewareCachesProvider

# 查看测试覆盖率
go test -v -cover ./...
```

## 架构设计

### Provider 资源缓存

项目使用全局 `sync.Map` 缓存 OIDC Provider 资源：

- **缓存键格式**: `IssuerURL + ":" + ClientID`
- **缓存内容**: Provider、Verifier、OAuth2Config
- **性能优势**: 避免每次请求都重新创建 Provider，减少网络开销

### 协程安全

- Provider 缓存使用 `sync.Map`，天然协程安全
- `SyncMapStorage` 基于 `sync.Map` 实现
- 所有状态管理均为无锁设计

### 扩展性

- **存储抽象**: 通过 `Storage` 接口支持任意存储后端
- **处理器定制**: 可自定义错误和重定向处理逻辑
- **Cookie 策略**: 支持多种 Cookie 安全配置

## 依赖项

- [github.com/coreos/go-oidc](https://github.com/coreos/go-oidc) - OIDC 核心实现
- [github.com/gin-gonic/gin](https://github.com/gin-gonic/gin) - Web 框架
- [golang.org/x/oauth2](https://golang.org/x/oauth2) - OAuth2 客户端
- [github.com/golang-jwt/jwt/v5](https://github.com/golang-jwt/jwt) - JWT 支持

## 许可证

本项目采用 MIT 许可证。

## 贡献

欢迎提交 Issue 和 Pull Request！

## 更新日志

### v1.1.0
- ✨ 新增 Bearer Token 认证支持
- 📝 完善文档和测试用例
- 🔧 优化配置验证逻辑

### v1.0.0
- 初始版本发布
- 完整的 OIDC 认证流程支持
- Provider 资源缓存机制
- 协程安全的存储实现
- JWT Cookie 支持
