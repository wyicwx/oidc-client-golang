# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## 项目概述

这是一个 Go 语言的 OIDC (OpenID Connect) 客户端库，为 Gin Web 框架提供 OAuth2/OIDC 认证中间件。

## 开发命令

```bash
# 运行测试
go test -v ./...

# 运行测试并查看覆盖率
go test -v -cover ./...

# 运行特定测试
go test -v -run TestMiddlewareCachesProvider

# 运行示例程序
go run examples/examples.go

# 代码格式化
go fmt ./...

# 代码检查
go vet ./...

# 构建模块
go build ./...

# 更新依赖
go mod tidy
go mod download
```

## 架构设计

### 核心组件

1. **oidc-client.go**: OIDC 客户端核心实现
   - `ProviderResources`: Provider 资源结构体，包含 Provider、Verifier、OAuth2Config
   - `oidcClient`: OIDC 客户端实例，提供认证流程的核心方法
   - 全局 `providerCache`: 使用 `sync.Map` 缓存 Provider 资源，避免重复创建

2. **config.go**: 配置和错误处理
   - `Config`: OIDC 认证配置结构体，包含 Cookie、OIDC、回调、Bearer token 等配置
   - `StatusError`: 带状态码的错误类型
   - 默认处理器：`DefaultErrorHandler`、`DefaultRedirectHandler`
   - 配置验证：`SetDefaults()` 方法验证配置依赖关系（如 Bearer token 认证需要启用 JWT）

3. **storage.go**: 存储抽象层
   - `Storage`: 存储接口，定义 Get/Set/Delete 方法
   - `SyncMapStorage`: 基于 `sync.Map` 的协程安全存储实现
   - 支持自动过期清理（每分钟执行一次 Prune）

4. **middleware.go**: Gin 中间件实现
   - `Middleware`: 主中间件函数，处理认证流程
   - `handleCallback`: 处理 OIDC 回调
   - `validateAuthentication`: 验证用户认证状态
   - 支持 JWT 和普通两种 Cookie 模式
   - 支持 Bearer token 认证（通过 Authorization 头）
   - Bearer token 和 Cookie 可以同时使用，任一有效即可

### 关键设计决策

1. **Provider 资源缓存机制**
   - 缓存 key 格式：`IssuerURL + ":" + ClientID`
   - 使用 `sync.Map` 实现协程安全的全局缓存
   - 避免每次请求都重新创建 Provider，提升性能
   - 相同配置的请求会复用同一个 Provider 实例

2. **State 参数防 CSRF**
   - 生成 32 字节随机 state，使用 Base64 编码
   - state 存储在 Storage 中，5 分钟过期
   - 回调时验证 state 参数，验证后立即删除

3. **会话管理**
   - 使用 `Storage` 接口抽象会话存储
   - Session ID 格式：`{sub}:{timestamp}`
   - Cookie 可以是普通 Session ID 或 JWT 格式
   - JWT 模式下，Cookie 包含 session_id、exp、iat claims

4. **请求类型判断**
   - `IsDocumentRequest`: 通过 Accept 头判断是否为浏览器请求
   - 浏览器请求：执行 HTTP 重定向
   - API 请求：返回 JSON 响应（包含认证 URL）

5. **Bearer Token 认证**
   - 当 `EnableBearerTokenAuth=true` 时，支持通过 `Authorization: Bearer <jwt_token>` 头进行认证
   - Bearer token 复用 Cookie 中的 JWT 机制，使用相同的签名和验证逻辑
   - 优先验证 Bearer token，无效时自动回退到 Cookie 认证
   - 需要启用 `CookieJwtStyle` 和设置 `CookieJwtSecret`

### 认证流程

1. 用户访问受保护资源
2. 中间件检查认证信息（按优先级）：
   - 如果启用了 Bearer token 认证，检查 `Authorization: Bearer <token>` 头
   - 如果 Bearer token 无效或未启用，检查 Cookie 中的会话信息
3. 如果未认证：
   - 生成随机 state，存储到缓存
   - 重定向到 OIDC Provider 授权页面
4. 用户授权后，Provider 回调到 `AuthCallbackPath`
5. 中间件验证 state，交换授权码获取 token
6. 验证 ID Token，提取用户信息
7. 创建会话，设置 Cookie，重定向到原始页面

### 依赖项

- `github.com/coreos/go-oidc`: OIDC 核心实现
- `github.com/gin-gonic/gin`: Web 框架
- `golang.org/x/oauth2`: OAuth2 客户端
- `github.com/golang-jwt/jwt/v5`: JWT 支持
- `github.com/patrickmn/go-cache`: 缓存实现（示例中使用）

## 重要配置说明

- `CookieJwtSecret`: 必须配置，用于 JWT 签名（Bearer token 认证也需要）
- `IssuerURL`: OIDC Provider 的 URL
- `ClientID`/`ClientSecret`: OAuth2 客户端凭证
- `RedirectURL`: 回调 URL，必须与 Provider 配置一致
- `AuthCallbackPath`: 回调路径，默认为 `/oidc/callback`
- `EnableBearerTokenAuth`: 是否启用 Bearer token 认证（默认：false）
  - 需要同时启用 `CookieJwtStyle`
  - 复用 `CookieJwtSecret` 进行 JWT 签名验证

## 扩展点

1. **自定义存储**: 实现 `Storage` 接口
2. **错误处理**: 配置 `Config.ErrorHandler`
3. **重定向处理**: 配置 `Config.RedirectHandler`
4. **Cookie 策略**: 配置 `CookieJwtStyle`、`CookieSecure`、`CookieHttpOnly` 等
5. **Bearer Token 认证**: 配置 `EnableBearerTokenAuth` 启用 API 客户端支持

## 测试说明

- `middleware_test.go`: 包含 provider 缓存相关的测试
- 测试使用真实的 Google Issuer URL 进行集成测试
- 使用 Gin 测试模式（`gin.SetMode(gin.TestMode)`）
