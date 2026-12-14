# LifeMall（生活商城）

基于 Go 语言构建的高并发本地生活商城与社区后端服务，涵盖商户检索、探店笔记互动、推拉结合 Feed 流、优惠券高可靠秒杀、LBS 附近商户与用户签到等核心业务场景。

## 核心技术与架构亮点

- **Web 与工程骨架**：[Gin](https://github.com/gin-gonic/gin) + [Gorm](https://github.com/go-gorm/gorm) + [Google Wire](https://github.com/google/wire) + [Viper](https://github.com/spf13/viper) + [Zap](https://github.com/uber-go/zap) + Swagger，支持优雅启停与后台定时任务调度。
- **多级防穿透/防击穿缓存**：基于 Redis 双哈希布隆过滤器 + 空值短 TTL + 互斥锁 Double Check + 逻辑过期与 TTL 抖动。
- **三段式高可靠优惠券秒杀**：DB 预留单 + Redis Lua 原子防超卖/一人一单 + Transactional Outbox + RabbitMQ Publisher Confirm 异步落库 + 超时补偿回补。
- **推拉结合 Feed 流**：普通作者写扩散 + 大 V 读扩散，结合最大堆 K 路归并与复合游标 `(MaxTime, LastID)` 实现无抖动分页。
- **高并发笔记互动与热度榜**：Redis Lua 原子切分增量窗口批量落库 + 热度重算 + MySQL 明细真值定时对账。
- **LBS 与签到**：基于 Redis GEO 实现附近商户按距离检索，基于 Redis Bitmap 实现每日签到与连续签到统计。

## 环境要求

- Go 1.24+
- Docker & Docker Compose（用于一键启动 MySQL / Redis / RabbitMQ / Nginx）

## 快速启动

1. 启动基础中间件（MariaDB / Redis / RabbitMQ）：

```bash
cd deploy/docker-compose
docker compose up -d
```

2. 启动后端服务：

先配置 JWT 签名密钥（至少 32 字节，多个后端实例必须一致；不要提交到仓库）。例如在 PowerShell 当前终端生成：

```powershell
$env:JWT_SECRET = [Convert]::ToBase64String([System.Security.Cryptography.RandomNumberGenerator]::GetBytes(32))
```

Linux / macOS 可使用 `export JWT_SECRET="$(openssl rand -hex 32)"`。密钥应保存到本机或部署的安全配置中，服务重启时复用；更换密钥后旧 JWT 会失效。

```bash
go run ./cmd/server -conf ./config/local.yml
```

3. 访问地址：
- 前端页面：`cd frontend && pnpm dev` → `http://localhost:5173`
- Swagger 接口文档：`http://localhost:8081/swagger/index.html`

> 旧版 `web/` 静态前端（Vue 2 多页、Nginx 8080 托管）已移除，前端统一使用 `frontend/`（Vue 3）。历史图片已迁移到 `storage/imgs/`。

> 更多架构原理与源码解析可查阅 [docs/项目深度精讲学习文档.md](docs/项目深度精讲学习文档.md)。

## Vue 3 桌面端前端（`frontend/`）

`frontend/` 是基于 **Vue 3.5 + Vite 6 + TypeScript + Element Plus + Tailwind CSS + Pinia + Vue Router** 的桌面网页版重构，取代已删除的旧版 Vue 2 多页应用 `web/`（历史图片与图标已迁移到 `storage/imgs/`）。

### 本地开发

```bash
cd frontend
pnpm install
pnpm dev          # http://localhost:5173 ，/api 自动代理到 http://127.0.0.1:8081
```

后端启动（本地模式，图片走 `storage/imgs` 并由 Go 直接托管 `/imgs/**`）：

```bash
go run ./cmd/server -conf ./config/local.yml
```

### 构建与类型检查

```bash
cd frontend
pnpm build        # vite build + vue-tsc --noEmit
```

### 访客体验登录（公网演示）

后端提供 `POST /user/demo-login`，无需短信即可完整体验：

- `{"mode":"guest"}`：一键生成独立体验访客账号（自动关注种子达人并回填其历史笔记，打开「关注动态」即有内容）
- `{"mode":"preset","accountKey":"keke"}`：登录预置达人（`keke` / `xiaoyu` / `keaiduo`）
- 开关：`auth.demo.enabled`；访客建号默认每 IP 每小时 10 个（`auth.demo.guest_hourly_limit_per_ip`）

### 图片存储（阿里云 OSS）

- `storage.driver=local`：写入 `storage.local.dir`（默认 `storage/imgs`），返回 `/imgs/blogs/...`，适合本地开发
- `storage.driver=oss`：直传阿里云 OSS，返回 `storage.oss.base_url` / `https://<bucket>.<endpoint>` 拼接的公网 URL
- 敏感配置全部支持环境变量覆盖：`OSS_ENDPOINT`、`OSS_BUCKET`、`OSS_ACCESS_KEY_ID`、`OSS_ACCESS_KEY_SECRET`、`OSS_BASE_URL`
- 历史图片迁移：将 `storage/imgs/` 同步到 OSS 的 `<prefix>/imgs/`，并在 `frontend/.env.production` 配置
  `VITE_LEGACY_ASSET_BASE_URL=https://<oss-or-cdn-domain>/life-mall`

### 公网安全加固

- 用户登录采用 **JWT HS256 + Refresh Token**：访问令牌默认固定 30 分钟，刷新会话默认最长 7 天，分别通过 `JWT_ACCESS_TTL`、`JWT_REFRESH_TTL` 配置。前端自动刷新并最多重试原请求一次；7 天到期后重新登录，刷新不会延长总期限。
- Refresh Token 通过 HttpOnly、SameSite=Lax Cookie 传递，Redis 保存摘要并用 Lua 原子轮换；退出或旧凭证重放会撤销当前登录会话，其他设备独立。认证仍需查询 Redis，故障时返回 503 并保留客户端会话供重试。`JWT_SECRET` 必填且至少 32 字节。
- HTTPS 部署保持 `JWT_COOKIE_SECURE=true`；仅 HTTP 演示需显式设为 `false`。登录、演示登录、刷新及退出 POST 需携带 `X-Requested-With: XMLHttpRequest`，前端已统一添加。刷新接口为 `POST /user/refresh`，详见 [鉴权说明](docs/JWT鉴权改造说明.md)。
- 前端继续使用 `Authorization: Bearer <JWT>`；普通登录和演示登录均签发 JWT，管理接口继续独立校验 `X-Admin-Key`。详细流程见 [JWT 鉴权说明](docs/JWT鉴权改造说明.md)。
- 管理接口（`PUT /shop`、`POST /voucher`、`POST /voucher/seckill`）需请求头 `X-Admin-Key`，密钥由 `ADMIN_API_KEY` 注入；未配置时默认拒绝（403）
- Redis 限流：`/user/demo-login`（IP，20/h）、`/user/code`（IP，5/min）、`/upload/blog`（用户，20/min）、秒杀下单（用户，5/10s）
- CORS 白名单：`security.cors_allowed_origins` 或环境变量 `CORS_ALLOWED_ORIGINS`（英文逗号分隔）
- 生产环境（`env: prod`）自动关闭 Swagger 文档
- 秒杀订单 ID 为 64 位，接口统一以**字符串**返回，前端全程按 `string` 处理
- 密码登录仅允许 bcrypt 哈希比对；可用 `go run ./cmd/genpwd -password 'YourPass' -phone 13456789001` 初始化哈希

## 生产部署（Docker Compose）

### 阿里云 ECS 一键部署（推荐）

```bash
cd deploy/docker-compose
sudo bash deploy.sh     # 自动装 Docker、生成随机密钥 .env.prod、构建并启动
```

详细步骤（ECS 选购、安全组、上传代码、验收清单、排错）见 [docs/阿里云ECS上线指南.md](docs/阿里云ECS上线指南.md)。

### 手动部署

```bash
cd deploy/docker-compose
cp .env.prod.example .env.prod     # 填写数据库等密码、JWT_SECRET、ADMIN_API_KEY；OSS 密钥可选
docker compose -f docker-compose.prod.yml --env-file .env.prod up -d --build
```

- 图片存储默认 `STORAGE_DRIVER=local`，写入容器卷 `backend_imgs`，由 Nginx 的 `/imgs/` 未命中回源到后端，**无需 OSS 即可上线**；后续改 `STORAGE_DRIVER=oss` 并填 OSS 密钥即可切换
- 仅 `nginx` 对外暴露 `80`（配置 HTTPS 后放开 `443`）；`mysql/redis/rabbitmq/backend` 全部在内部网络 `lifemall-net`
- 数据持久化：命名卷 `mysql_data` / `redis_data` / `rabbitmq_data`，Redis 开启 AOF
- 前端 SPA History 路由已由 `nginx.prod.conf` 的 `try_files` 兜底；`/api/` 反代到 `backend:8081`
- 部署细节与配置项说明见 [docs/Vue3桌面端重构与上线开发文档.md](docs/Vue3桌面端重构与上线开发文档.md)

## License


`life-mall` is released under the MIT License. See the [LICENSE](LICENSE) file for more information.
