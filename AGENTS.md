# AGENTS.md

This file provides guidance to AI coding agents when working with code in this repository.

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
   - 会话数据为 `SessionData` 结构体（Sub/Name/Email/Nickname/IssuedAt/Token），经 JSON 序列化存入 Storage
   - Session ID 格式：`md5({sub}:{timestamp})`
   - Cookie 可以是普通 Session ID 或 JWT 格式
   - JWT 模式下，Cookie 包含 session_id、exp、iat claims
   - 认证通过后由 `Config.ContextHandler` 将 `*SessionData` 写入 `"user"`、会话 ID 写入 `"session_id"`

4. **请求类型判断**
   - `IsDocumentRequest`: 通过 Accept 头判断是否为浏览器请求
   - 浏览器请求：执行 HTTP 重定向
   - API 请求：返回 JSON 响应（包含认证 URL）

5. **Bearer Token 认证**
   - 当 `EnableBearerTokenAuth=true` 时，支持通过 `Authorization: Bearer <jwt_token>` 头进行认证
   - Bearer token 复用 Cookie 中的 JWT 机制，使用相同的签名和验证逻辑
   - 优先验证 Bearer token，无效时自动回退到 Cookie 认证
   - 需要启用 `CookieJwtStyle` 和设置 `CookieJwtSecret`

6. **PKCE 认证**
   - 当 `EnablePKCE=true` 且 callback 请求包含 `code_verifier` 参数时，使用 PKCE 模式
   - code_verifier 由客户端生成并通过 callback 参数传递
   - middleware 不负责生成和存储 code_verifier
   - 验证 code_verifier 长度（43-128 字符）和字符集（RFC 7636）
   - **PKCE 模式下 state 参数可选**：因为不验证 state cache
   - **redirect_uri 参数（仅 PKCE 模式）**：
     - 从 callback URL 参数中获取 redirect_uri
     - 只在 PKCE 模式下传递给 Provider 进行 token 交换
     - 非 PKCE 模式不修改 redirect_uri 行为

7. **Token 自动刷新**
   - 每次请求检查会话中的 `oauth2.Token` 是否过期（`Token.Valid()`）
   - 已过期且有 refresh_token：通过 `oidcClient.RefreshToken` 刷新，并按 `CookieMaxAge` 回写会话
   - 已过期且无 refresh_token：返回 401
   - `Token` 为 nil（纯会话）：直接放行
   - **config.RedirectURL**：继续用于 OAuth2 配置
   - 非 PKCE 模式仍然验证 state cache 以防止 CSRF 攻击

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
- `EnablePKCE`: 是否启用 PKCE 模式（默认：false）
  - 用于支持原生客户端（如 iOS、Android）的 PKCE 认证
  - **动态 PKCE 检测**：只有当 `EnablePKCE=true` 且 callback 请求包含 `code_verifier` 参数时才使用 PKCE 校验逻辑
  - code_verifier 由客户端生成并传递，middleware 不负责生成
  - code_verifier 长度必须在 43-128 字符之间（RFC 7636）
  - **PKCE 模式下 state 参数可选**（不验证 cache）
  - **PKCE 模式下支持 redirect_uri 参数**：从 callback URL 参数获取并传递给 Provider

## 扩展点

1. **自定义存储**: 实现 `Storage` 接口
2. **错误处理**: 配置 `Config.ErrorHandler`
3. **重定向处理**: 配置 `Config.RedirectHandler`
4. **Cookie 策略**: 配置 `CookieJwtStyle`、`CookieSecure`、`CookieHttpOnly` 等
5. **Bearer Token 认证**: 配置 `EnableBearerTokenAuth` 启用 API 客户端支持
6. **PKCE 认证**: 配置 `EnablePKCE` 启用原生客户端 PKCE 支持
7. **上下文处理**: 配置 `Config.ContextHandler` 自定义用户信息写入 gin.Context 的方式

## 原生客户端 PKCE 支持

对于 iOS、Android 等原生客户端，可以使用 PKCE 方式进行认证：

1. 客户端生成 code_verifier（43-128 字符，字母数字 + -._~）
2. 客户端计算 code_challenge = BASE64URL(SHA256(ASCII(code_verifier)))
3. 客户端使用 code_challenge 发起授权请求
4. 完成授权后，客户端将 code 和 code_verifier 一起发送到 callback
5. Middleware 使用 code_verifier 完成 token 交换

配置示例：
```go
config := &oidcclientgolang.Config{
    // ... 其他配置 ...
    EnablePKCE: true, // 启用 PKCE 支持
}
```

### iOS 客户端集成示例

```swift
import CryptoKit

// 1. 生成 code_verifier
func generateCodeVerifier() -> String {
    var bytes = [UInt8](repeating: 0, count: 32)
    _ = SecRandomCopyBytes(kSecRandomDefault, bytes.count, &bytes)
    return Data(bytes).base64URLEncodedString()
}

// 2. 生成 code_challenge
func generateCodeChallenge(verifier: String) -> String {
    let data = verifier.data(using: .utf8)!
    let hash = SHA256.hash(data: data)
    return Data(hash).base64URLEncodedString()
}

// 3. 生成 state（也由客户端生成）
func generateState() -> String {
    var bytes = [UInt8](repeating: 0, count: 32)
    _ = SecRandomCopyBytes(kSecRandomDefault, bytes.count, &bytes)
    return Data(bytes).base64URLEncodedString()
}

// 4. 发起授权请求
let verifier = generateCodeVerifier()
let challenge = generateCodeChallenge(verifier: verifier)
let state = generateState()
// 存储 verifier 和 state 到 Keychain
storeInKeychain(verifier: verifier, state: state)

// 构造授权 URL
var components = URLComponents(string: "https://provider.com/authorize")!
components.queryItems = [
    URLQueryItem(name: "client_id", value: clientId),
    URLQueryItem(name: "redirect_uri", value: redirectURI),
    URLQueryItem(name: "response_type", value: "code"),
    URLQueryItem(name: "scope", value: "openid profile email"),
    URLQueryItem(name: "state", value: state),
    URLQueryItem(name: "code_challenge", value: challenge),
    URLQueryItem(name: "code_challenge_method", value: "S256"),
]

// 5. 完成 callback（将 code、code_verifier 和 redirect_uri 一起发送）
let callbackURL = "https://your-server.com/oidc/callback?code=\(code)&state=\(state)&code_verifier=\(verifier)&redirect_uri=\(redirectURI)"
```

**重要说明**：
- 在 PKCE 模式下，`state` 和 `code_verifier` 都由客户端生成
- **state 参数现在可选**：服务端不会验证 state cache（因为服务端没有存储客户端生成的 state）
- 但客户端仍然建议使用 state 参数来防止 CSRF 攻击
- 服务端会验证 code_verifier 的格式和长度
- **redirect_uri 参数**：需要在 callback 时传递 redirect_uri 参数，服务端会将其传递给 Provider 完成 token 交换

## 测试说明

- `middleware_test.go`: 包含 provider 缓存相关的测试
- `bearer_auth_test.go`: 包含 Bearer token 认证功能的测试
  - 测试 Bearer token 有效时的认证
  - 测试 Bearer token 无效时回退到 Cookie
  - 测试禁用 Bearer token 时的行为
  - 测试配置验证逻辑
- `pkce_callback_test.go`: 包含 PKCE code_verifier 验证的单元测试
  - 测试 code_verifier 格式验证
  - 测试有效和无效的 code_verifier
- `pkce_callback_integration_test.go`: 包含 PKCE 认证功能的集成测试
  - 测试启用 PKCE 时 callback 接收 code_verifier
  - 测试 PKCE 模式下不传递 state 也能成功
  - 测试 PKCE 模式下传递 redirect_uri 参数
  - 测试 EnablePKCE=true 但 codeVerifier 为空时走非 PKCE 逻辑
  - 测试 code_verifier 格式验证
  - 测试向后兼容性
- `refresh_test.go`: 包含 Token 自动刷新的测试（使用 mock OIDC provider）
  - 测试 Token 为 nil 时不触发刷新
  - 测试过期且无 refresh_token 时返回 401
  - 测试过期且有 refresh_token 时刷新成功
- 测试使用真实的 Google Issuer URL 进行集成测试
- 使用 Gin 测试模式（`gin.SetMode(gin.TestMode)`)
