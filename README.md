# OIDC Client Golang

**English** | [简体中文](README.zh-CN.md)

OpenID Connect (OIDC) authentication middleware for [Gin](https://github.com/gin-gonic/gin), providing straightforward OAuth2 / OIDC authentication for Go web applications.

[![Go Reference](https://pkg.go.dev/badge/github.com/wyicwx/oidc-client-golang.svg)](https://pkg.go.dev/github.com/wyicwx/oidc-client-golang)
[![License: MITNC](https://img.shields.io/badge/License-MITNC--1.1-blue.svg)](LICENSE)

## Features

- ✅ **Complete OIDC authorization code flow**: authorize, callback, ID token verification, user info extraction
- ✅ **Provider resource caching**: providers are cached by `IssuerURL + ClientID`, avoiding endpoint discovery on every request
- ✅ **Storage abstraction**: plug in any backend via the `Storage` interface; ships with a goroutine-safe `SyncMapStorage`
- ✅ **Two cookie modes**: plain session ID or signed JWT cookie
- ✅ **Bearer token authentication**: API clients can authenticate with an `Authorization: Bearer <jwt>` header
- ✅ **Automatic token refresh**: expired access tokens are refreshed using the refresh token
- ✅ **PKCE support**: authorization code flow with PKCE for native clients such as iOS / Android
- ✅ **CSRF protection**: random `state` parameter, single-use, expires after 5 minutes
- ✅ **Browser / API detection**: browsers are redirected, API clients receive JSON
- ✅ **Extensible**: custom error, redirect, and context handlers

## Installation

```bash
go get github.com/wyicwx/oidc-client-golang
```

Requires Go 1.25+.

## Quick Start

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
        // Cookie
        CookieName:      "oidc-auth",
        CookieMaxAge:    24 * 60 * 60, // 24 hours (seconds)
        CookieJwtStyle:  true,
        CookieJwtSecret: "your-secret-key",
        CookieSecure:    false, // set to true in production
        CookieHttpOnly:  true,
        CookieSameSite:  http.SameSiteLaxMode,

        // OIDC provider
        IssuerURL:    "https://your-oidc-provider.com",
        ClientID:     "your-client-id",
        ClientSecret: "your-client-secret",
        RedirectURL:  "http://localhost:8080/oidc/callback",
        Scopes:       []string{"openid", "profile", "email"},

        // Callback path
        AuthCallbackPath: "/oidc/callback",
    }

    // Storage backend: go-cache here, or the built-in oidcclientgolang.NewSyncMapStorage()
    cache := go_cache.New(5*time.Minute, 10*time.Minute)

    // Protect only the routes that require authentication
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

See [examples/examples.go](examples/examples.go) for a complete runnable example.

## Configuration

### Config

```go
type Config struct {
    // Cookie
    CookieName      string        // default "oidc-auth"
    CookieMaxAge    int           // lifetime in seconds, default 24 hours
    CookieJwtStyle  bool          // cookie value is a signed JWT
    CookieJwtSecret string        // JWT signing secret, required when CookieJwtStyle is set
    CookieSecure    bool          // HTTPS only
    CookieHttpOnly  bool          // not accessible from JavaScript
    CookieSameSite  http.SameSite // SameSite policy

    // OIDC provider
    IssuerURL    string   // required
    ClientID     string   // required
    ClientSecret string   // required
    RedirectURL  string   // required, must match the registration at the provider
    Scopes       []string // default ["openid", "profile", "email"]

    // Callback
    AuthCallbackPath string // default "/oidc/callback"

    // Bearer token
    EnableBearerTokenAuth bool // default false; requires CookieJwtStyle

    // PKCE
    EnablePKCE bool // default false

    // Storage
    StorageKeyPrefix string // default "oidc:"

    // Optional handlers
    ErrorHandler    func(*gin.Context, *StatusError)         // default DefaultErrorHandler
    RedirectHandler func(*gin.Context, string, bool)         // default DefaultRedirectHandler
    ContextHandler  func(*gin.Context, *SessionData, string) // default DefaultContextHandler
}
```

### Storage interface

```go
type Storage interface {
    Get(k string) (any, bool)
    Set(k string, x any, d time.Duration)
    Delete(k string)
}
```

The middleware uses it to persist `state` parameters and session data, with keys of the form `{StorageKeyPrefix}:state:{state}` and `{StorageKeyPrefix}:session:{sessionID}`. Any implementation that satisfies the interface works, e.g. [go-cache](https://github.com/patrickmn/go-cache) or Redis. A `sync.Map`-based implementation is bundled:

```go
storage := oidcclientgolang.NewSyncMapStorage()
```

> Note: the middleware reads session data back through JSON (un)marshaling, so the backend must be able to store structured objects (or their JSON representation).

### Handlers

```go
// Error handler: returns JSON {"message": "..."} with the matching status code
func DefaultErrorHandler(c *gin.Context, err *StatusError)

// Redirect handler: 302 to url for browser requests, otherwise 401 JSON {"result": url}
func DefaultRedirectHandler(c *gin.Context, url string, isDocumentRequest bool)

// Context handler: stores the user info and session ID in the gin.Context
func DefaultContextHandler(c *gin.Context, sessionData *SessionData, sessionID string)
```

Custom example:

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

### Request type detection

```go
// A request is treated as a browser document request when its Accept header does not contain application/json
func IsDocumentRequest(c *gin.Context) bool
```

## Accessing user info

After successful authentication, the `ContextHandler` stores a `*SessionData` under `"user"` and the session ID under `"session_id"`:

```go
type SessionData struct {
    Sub      string        `json:"sub"`      // unique user identifier
    Name     string        `json:"name"`     // full name
    Email    string        `json:"email"`    // email address
    Nickname string        `json:"nickname"` // nickname
    IssuedAt int64         `json:"issuedAt"` // session creation time (Unix seconds)
    Token    *oauth2.Token `json:"token"`    // OAuth2 token (includes refresh_token)
}
```

```go
auth.GET("/profile", func(c *gin.Context) {
    user := c.MustGet("user").(*oidcclientgolang.SessionData)
    c.JSON(http.StatusOK, gin.H{
        "sub":       user.Sub,
        "name":      user.Name,
        "email":     user.Email,
        "nickname":  user.Nickname,
        "issued_at": user.IssuedAt,
    })
})
```

## Bearer token authentication

Once enabled, API clients can use the same JWT as the cookie as a bearer token:

```go
config := &oidcclientgolang.Config{
    // ... other config
    CookieJwtStyle:        true,
    CookieJwtSecret:       "your-secret-key",
    EnableBearerTokenAuth: true,
}
```

```go
req, _ := http.NewRequest("GET", "http://localhost:8080/api/user", nil)
req.Header.Set("Authorization", "Bearer "+jwtToken)
```

- Bearer token and cookie authentication can be enabled together; either one being valid is sufficient
- If the bearer token is invalid, the middleware silently falls back to cookie authentication
- The bearer token is obtained the same way as the cookie: complete the OIDC flow once, then read the JWT value from the `CookieName` cookie

## Automatic token refresh

The full `oauth2.Token` is stored in the session. On every request the middleware checks its validity:

- token valid → request proceeds
- token expired and a `refresh_token` is present → the token is refreshed with the provider and the session is updated (extended by `CookieMaxAge`)
- token expired and no `refresh_token` → `401` is returned
- `Token` is nil (session-only) → request proceeds

To make use of this, make sure the provider issues refresh tokens for your authorization request (some providers require the explicit `offline_access` scope).

## PKCE (native clients)

Native clients such as iOS / Android apps can authenticate with PKCE:

```go
config := &oidcclientgolang.Config{
    // ... other config
    EnablePKCE: true,
}
```

Flow:

1. The client generates a `code_verifier` (43–128 characters, `[A-Za-z0-9-._~]`)
2. The client computes `code_challenge = BASE64URL(SHA256(code_verifier))`
3. The client starts the authorization request with `code_challenge` and `code_challenge_method=S256`
4. After authorization, the client calls `{AuthCallbackPath}?code=...&code_verifier=...&redirect_uri=...`
5. The middleware exchanges the code using the `code_verifier` (and `redirect_uri`) and sets the cookie

Notes:

- **Dynamic detection**: PKCE mode is only entered when `EnablePKCE=true` *and* the callback carries a `code_verifier`; otherwise the regular flow is used
- **`state` is optional**: in PKCE mode the `state` cache is not verified (state is generated by the client), but clients should still validate it themselves to prevent CSRF
- **`redirect_uri`**: in PKCE mode it is read from the callback query and forwarded to the provider; outside PKCE mode `Config.RedirectURL` is always used
- The server validates the length and character set of `code_verifier` (RFC 7636)

## Authentication flow

```text
  |Browser                        |Middleware                     |Provider |
  |                               |                               |         |
  | GET /protected                |                               |         |
  |------------------------>      |                               |         |
  |                               | no valid cookie/bearer        |         |
  | 302 -> authorize URL          |                               |         |
  |<------------------------      |                               |         |
  |                               |                               |         |
  | GET /authorize                |                               |         |
  |------------------------------------------------------------------------>|
  | 302 -> callback?code          |                               |         |
  |------------------------------------------------------------------------<|
  |                               |                               |         |
  | GET /oidc/callback            |                               |         |
  |------------------------>      | verify state / code_verifier  |         |
  |                               | POST /token (code)            |         |
  |                               |--------------------------->   |         |
  |                               | id_token + access_token       |         |
  |                               |<---------------------------   |         |
  |                               | verify ID token, open session |         |
  | 302 -> original page + cookie |                               |         |
  |<------------------------      |                               |         |
```

1. The user accesses a protected resource
2. The middleware checks the bearer token, then the cookie session; if neither is valid it generates a `state`, stores it in the storage, and redirects to the authorization page
3. The user authenticates at the provider, which calls back to `AuthCallbackPath`
4. The middleware validates `state` (or the PKCE `code_verifier`), exchanges the code, and verifies the ID token
5. A session is created in the storage, the cookie is set, and the user is redirected back to the original page
6. Subsequent requests are authenticated via the session; expired access tokens are refreshed automatically

## API overview

```go
// Create the middleware
func Middleware(config *Config, storage Storage) gin.HandlerFunc

// Error with an HTTP status code
func NewStatusError(code int, err error) *StatusError

// Whether the request is a browser document request
func IsDocumentRequest(c *gin.Context) bool

// Bundled storage
func NewSyncMapStorage() *SyncMapStorage
```

## Testing

```bash
go test -v ./...
go test -v -run TestMiddlewareCachesProvider
go test -v -cover ./...
```

| File | Coverage |
|---|---|
| `middleware_test.go` | Provider caching |
| `bearer_auth_test.go` | Bearer token authentication and config validation |
| `pkce_callback_test.go` | `code_verifier` format validation |
| `pkce_callback_integration_test.go` | PKCE callback integration flow |
| `refresh_test.go` | Automatic token refresh |

## Architecture

- **Provider cache**: global `sync.Map` keyed by `IssuerURL + ":" + ClientID`, holding the `Provider`, `IDTokenVerifier`, and `oauth2.Config`
- **Session management**: session ID is `md5(sub:timestamp)`; session data is stored in the storage with a TTL of `CookieMaxAge`
- **Concurrency safety**: both the provider cache and `SyncMapStorage` are built on `sync.Map` with no explicit locking

## Dependencies

- [github.com/coreos/go-oidc](https://github.com/coreos/go-oidc) — OIDC core
- [github.com/gin-gonic/gin](https://github.com/gin-gonic/gin) — web framework
- [golang.org/x/oauth2](https://golang.org/x/oauth2) — OAuth2 client
- [github.com/golang-jwt/jwt/v5](https://github.com/golang-jwt/jwt) — JWT signing and verification

## Contributing

Issues and pull requests are welcome.

## License

[MIT + No Capture License (MITNC-1.1)](LICENSE) — SPDX: `LicenseRef-MITNC-1.1`.

MITNC is a **source-available** license, not an OSI-approved open-source license: its terms are essentially MIT, but it additionally **excludes** entities that "capture" the work (e.g. organizations that train general-purpose/foundation AI models on publicly available third-party works while withholding equivalent capabilities from the public). Excluded parties receive no license to this repository. See [LICENSE](LICENSE) for the full terms.

Copyright © 2026 wyicwx.
