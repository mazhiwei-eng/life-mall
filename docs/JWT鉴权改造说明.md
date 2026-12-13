# Lifemall JWT 与自动续登录

更新于 2026-12-12。普通登录和演示登录统一使用 HS256 JWT + Refresh Token，管理接口继续独立校验 X-Admin-Key。

## 用户实际体验

登录后拿到固定有效 30 分钟的访问令牌。浏览器同时保存一个 HttpOnly 刷新 Cookie，最长有效 7 天。前端发现访问令牌即将过期时先刷新；受保护接口返回 401 时也可刷新，并最多重试原请求一次。用户正常使用时不必每 30 分钟重新登录。

7 天是本次登录的绝对期限，不会因刷新延长；临近期限签发的 JWT 也不会超过该期限。到期、主动退出或刷新凭证被重放后，需要重新登录。退出只影响本次登录，其他设备独立。

## 后端流程

1. 登录校验验证码或 bcrypt 密码，演示登录校验对应入口。
2. 服务生成随机 sid 和刷新密钥，签发包含 sid 的 JWT。响应 JSON 仍为 `{token, user, isDemo}`，刷新原文仅写入 Cookie，JSON 字段用 `json:"-"` 隐藏。
3. Redis `auth:session:<sid>` Hash 保存凭证的 HMAC-SHA256 摘要、用户快照、演示标志、绝对截止时间及已消费的摘要；不保存刷新密钥原文。整个 Hash 按绝对期限自动删除。
4. JWTAuth 固定 HS256，验证签名、issuer、audience、时间、sub、jti 等必要声明，并验证 sid 会话仍存在，随后写入请求 Context；Login 中间件保护需要身份的路由。匿名公开请求保持可访问。
5. `POST /user/refresh` 读取 Cookie，用 Lua 原子核对当前摘要、标记旧摘要已使用、替换新摘要，返回新 JWT 并写入新 Cookie。不会延长 Redis TTL 或 Cookie 的截止日期。
6. 重用已消费的合法摘要会删除整个会话，让该 sid 签发的所有 JWT 一起失效。随机猜测错误密钥只返回 401，不删除合法会话。
7. `POST /user/logout` 通过有效 JWT 或合法的当前/已消费刷新凭证删除会话，再清除 Cookie。访问令牌过期时也能退出；重复退出安全。

JWT 声明还包含用户 ID（sub）、签发方（iss）、接收方（aud）、时间（iat、nbf、exp）、随机令牌 ID（jti）和昵称头像快照。签名不等于加密，不可放密码或其他敏感信息。刷新沿用该会话的用户快照，实时资料通过用户查询接口读取。

兼容原先无 sid JWT：认证仍检查 `auth:jwt:revoked:<jti>`，退出把 jti 保留到原过期时间；这种旧 JWT 没有刷新 Cookie，过期后重新登录。旧 UUID Token 无法认证，旧 `login:token:*` 可等待 TTL 清理。本次没有数据库表结构迁移。

## 浏览器、并发与错误处理

- Cookie 名为 `lifemall_refresh`，HttpOnly、SameSite=Lax、host-only、Path=/。JS 无法读取刷新密钥；Path=/ 兼容 `/api` 反代路径重写。生产默认 Secure，仅通过 HTTPS 发送。
- 登录、演示登录、刷新和退出 POST 都要求 `X-Requested-With: XMLHttpRequest`，同时校验浏览器 Origin：同源或明确白名单才通过，`*` 不授予这些接口跨域权限。命令行客户端可无 Origin，但仍需该请求头和 Cookie jar。
- Axios 统一发送凭证和请求头。使用独立刷新客户端避免 401 递归；同标签页共享一次刷新 Promise；支持 Web Locks 的浏览器跨标签页共用认证锁，刷新、登录和退出串行修改同一个 Cookie。
- localStorage 继续保存访问 JWT，并同步其他标签页。迟到的 401 可复用已刷新的同会话令牌；切换账号或退出后，旧业务请求不会自动改用新账号重放，刷新响应也不会恢复旧登录状态。
- 只有鉴权层明确返回 401 才会重试业务请求，最多一次。网络超时或业务错误不会自动重发点赞、收藏、下单请求，避免重复变更。
- 刷新 401 会清理本地身份并引导登录；Redis 故障返回通用 503，保留 Cookie 与客户端令牌供稍后重试。退出失败也不宣称成功。登录、演示登录和刷新响应不写业务响应正文日志，并设置 `Cache-Control: no-store`。

SameSite=Lax 适用于同站点部署，推荐生产走同源 `/api` 反代。跨站点前后端域名不在当前 Cookie 策略支持范围内；CORS 白名单本身不会放宽 SameSite。开发默认允许 localhost / 127.0.0.1 的 5173（开发）与 4173（预览）端口，其他端口需加入白名单。

## 配置与部署

| 配置 | 环境变量 | 默认值 / 要求 |
|---|---|---|
| `auth.jwt.secret` | `JWT_SECRET` | 必填，至少 32 字节的随机密钥 |
| `auth.jwt.issuer` | `JWT_ISSUER` | `lifemall` |
| `auth.jwt.audience` | `JWT_AUDIENCE` | `lifemall-web` |
| `auth.jwt.access_ttl` | `JWT_ACCESS_TTL` | `30m`，至少 1 秒 |
| `auth.jwt.refresh_ttl` | `JWT_REFRESH_TTL` | `168h`，不能小于 access_ttl |
| `auth.jwt.cookie_secure` | `JWT_COOKIE_SECURE` | local 为 false、prod 为 true |
| `security.cors_allowed_origins` | `CORS_ALLOWED_ORIGINS` | 明确的 Origin 白名单，环境变量以逗号分隔 |

PowerShell 开发示例，首次生成密钥后保存并复用：

```powershell
$env:JWT_SECRET = [Convert]::ToBase64String([System.Security.Cryptography.RandomNumberGenerator]::GetBytes(32))
$env:JWT_ACCESS_TTL = '30m'
$env:JWT_REFRESH_TTL = '168h'
go run ./cmd/server -conf ./config/local.yml
```

Linux/macOS 可用 `openssl rand -hex 32` 生成密钥。多个实例必须共用签名配置并保持时钟同步，更换 JWT_SECRET 会同时使旧访问和刷新凭证失效。不要把真实密钥写入 Git。

生产 `.env.prod` 增加 `JWT_REFRESH_TTL=168h` 和 `JWT_COOKIE_SECURE=true`。当前 Compose/Nginx 模板默认监听 HTTP：**只用公网 IP 做 HTTP 演示时，必须显式设置 `JWT_COOKIE_SECURE=false`**，否则浏览器不会发送刷新 Cookie。接入 HTTPS 后设回 true。`deploy.sh` 首次生成的 HTTP 演示配置显式使用 false；已有 `.env.prod` 不覆盖用户设置，需要自行补上对应值。Compose 未提供该变量时默认 true。

前后端都要重新构建。如果使用 Dockerfile.runtime，需要更新 `deploy/artifacts/server` 与 `frontend/dist`，旧预编译产物不包含本次功能。

快速验证自动续期可临时设置 `JWT_ACCESS_TTL=10s`、`JWT_REFRESH_TTL=2m`：登录后等待 10 秒，再请求个人中心或点赞，开发者工具应看到一次 `/user/refresh`，随后业务请求成功；等待总共 2 分钟再操作应要求登录。验证结束后恢复正常配置。

命令行登录时使用 `-H 'X-Requested-With: XMLHttpRequest' -c cookies.txt` 保存 Cookie；刷新使用相同请求头和 `-b cookies.txt -c cookies.txt`，必须接收轮换后的 Cookie。手动重复使用旧 Cookie 会撤销当前会话。

## 限制与验证

刷新采用严格一次性轮换。网络中断导致浏览器未收到轮换后的 Cookie，或不支持 Web Locks 的浏览器多个标签页同时使用旧 Cookie，可能触发重放保护而要求重新登录；当前没有凭证重用宽限窗口。已进入业务流程的请求不被退出操作追溯取消。

Redis 会话丢失会使新登录会话失效，需要重新登录，认证不是完全无状态。已消费摘要在会话截止前保留，容量应按用户数和刷新次数估算。尚未增加全设备注销、用户封禁检查、RBAC 或密钥轮换重叠期。访问 JWT 仍在 localStorage，需维持前端 XSS 防护。

```bash
go test ./internal/... ./pkg/... ./cmd/...
cd frontend
pnpm test
pnpm build
```

后端用 miniredis + HTTP 测试覆盖轮换、期限、重放、并发消费、退出、多设备隔离、Cookie/Origin 和 Redis 故障；前端测试覆盖并发 401、主动刷新、最多一次重试、跨标签页协调、迟到响应、账号切换与异常保留状态。原 `test/app`、`test/redsync` 依赖真实外部中间件，不在离线测试范围。

## 面试口述

> 我用短期 JWT 处理业务鉴权，默认有效 30 分钟；另发一个 HttpOnly 刷新 Cookie，一次登录最长 7 天。Redis 只保存刷新凭证摘要和会话信息，通过 Lua 保证刷新时的核对与轮换原子执行，重放旧凭证会撤销整个登录会话。JWT 带 sid，每次认证会验证会话是否有效，因此退出后这次登录签发的所有令牌都会失效。前端合并并发刷新，鉴权 401 后最多重试一次业务请求；网络超时不自动重发写请求。7 天到期后重新登录，刷新不会无限续期。

代码见 [JWT 管理器](../internal/base/jwtauth/jwt.go)、[刷新会话](../internal/base/jwtauth/session.go)、[Cookie 与来源校验](../internal/handler/auth_cookie.go)、[用户接口](../internal/handler/user.go)、[前端会话协调](../frontend/src/api/auth-session.ts)、[Axios 请求](../frontend/src/api/request.ts)。
