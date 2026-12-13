# LifeMall（生活商城）桌面端 Vue 3 重构、后端增强与公网部署开发文档

> **文档用途**：本规格说明书用于指导开发者或 AI 编程助手（如 DeepSeek）基于现有 `D:\life-mall` 代码库，完整实施 **后端增强（阿里云 OSS + 访客演示登录 + 3 个增量接口 + 公网安全加固）**、**前端 Vue 3 桌面网页版重构** 与 **Docker/Nginx 生产部署**。
>
> **阅读约定**：文档中所有文件路径均相对于项目根目录 `D:\life-mall`。所有新增/修改代码必须严格遵循项目现有架构规范与 JSON 契约。

---

## 0. 给 AI 编码助手（DeepSeek）的强制开发约束

在生成或修改任何代码前，必须遵守以下铁律：

1. **严禁破坏既有高并发核心逻辑**：不得改动现有的布隆过滤器防穿透、逻辑过期/互斥锁缓存、三段式秒杀（DB 预留单 + Redis Lua + Outbox + RabbitMQ）、推拉结合 Feed 流与 K 路归并、笔记互动窗口聚合与对账逻辑。
2. **严格遵循后端统一响应体**：所有新增 HTTP 接口必须复用 [api/v1/v1.go](../api/v1/v1.go) 中的：
   - 单对象/简单值：`v1.HandleSuccess(ctx, data)` -> `{"success": true, "data": ...}`
   - 列表返回：`v1.HandleListSuccess(ctx, list, len(list))` -> `{"success": true, "data": [...], "total": N}`
   - 错误返回：`v1.HandleError(ctx, httpStatus, msg, nil)` -> `{"success": false, "errorMsg": "..."}`
3. **Wire 依赖注入同步更新**：项目使用 `github.com/google/wire`（[cmd/server/wire/wire.go](../cmd/server/wire/wire.go)）。凡是修改构造函数签名或新增 Provider，必须同步更新 `wire.go` 并运行 `wire ./cmd/server/wire` 重新生成 `wire_gen.go`。
4. **敏感配置禁止硬编码**：阿里云 OSS `AccessKeyId`/`AccessKeySecret`、数据库密码、Redis 密码、管理员 `AdminAPIKey` 均不得写死在代码或已提交的明文 YAML 中，必须支持通过环境变量覆盖。
5. **新旧媒体路径双兼容**：数据库历史种子数据（[life_mall.sql](../deploy/docker-compose/life_mall.sql)）中存在 `/imgs/blogs/...`、`types/ms.png` 等相对路径，而新上传图片为阿里云 OSS 完整 HTTPS URL。前后端必须同时兼容两种格式。
6. **64 位订单 ID 防 JS 精度丢失**：[redis_worker.go](../internal/base/redis_worker/redis_worker.go) 生成的订单 ID 为 `timestamp<<32 | count`（2026 年约为 $6.65 \times 10^{17}$，超过 JS `Number.MAX_SAFE_INTEGER = 9007199254740991`）。后端所有返回订单 ID 的接口必须以 **字符串** 序列化，前端一律按 `string` 处理。
7. **禁止前端使用未消毒的 `v-html`**：历史种子笔记正文中包含 `<br/>` / `<br>` 标签；前端渲染正文时，必须先将 `<br\s*\/?>` 转换为 `\n`，再通过纯文本插值 + CSS `white-space: pre-wrap` 渲染，严禁使用 `v-html` 防止 XSS。

---

## 1. 现有项目上下文速览

- **后端语言与框架**：Go 1.24.4 + Gin + GORM / GORM Gen (`internal/query`) + Google Wire + Viper + Zap + Redis v9 + RabbitMQ (`amqp091-go`)
- **后端服务端口**：默认 `:8081`（配置于 `config/local.yml`、`config/prod.yml`）
- **现有鉴权机制**：
  - 全局中间件 [jwt_auth.go](../internal/middleware/jwt_auth.go) 读取请求头 `Authorization`（兼容裸 JWT 与 `Bearer <token>`），验证 HS256 签名及必要声明，查询 Redis 会话状态后将用户写入 `user_holder` 上下文。JWT 默认固定 30 分钟，HttpOnly Cookie 刷新会话最长 7 天，前端自动刷新且最多重试一次。部署需配置 `JWT_SECRET`；HTTP 演示需显式设置 `JWT_COOKIE_SECURE=false`，见 [JWT 鉴权说明](JWT鉴权改造说明.md)。
  - 需登录路由挂载 [login.go](../internal/middleware/login.go)，未登录直接返回 HTTP `401`。
- **现有旧前端**：位于 `web/` 目录（10 个独立 HTML 文件，无构建工具，Vue 2 + Element UI 2，移动端单栏布局）。
  - 重构策略：**新建 `frontend/` 目录** 存放全新的 Vue 3 + Vite + TypeScript 项目；保留 `web/imgs/` 初始图标与示例图片用于同步到 OSS 或兜底静态资源。

---

## 2. 后端改造模块一：阿里云 OSS 图片存储

### 2.1 目标与策略模式设计
将 [internal/handler/upload.go](../internal/handler/upload.go) 从“直接写入本地 `web/imgs`”解耦为 **可插拔对象存储接口**：
- 生产环境（`storage.driver: "oss"`）：直传阿里云 OSS，返回公网 HTTPS 访问 URL（支持绑定自定义 CDN 域名）。
- 本地开发兜底（`storage.driver: "local"`）：写入本地可配置目录（如 `./storage/imgs`），方便未配 OSS 密钥时本地调试。

### 2.2 新增依赖
```bash
go get github.com/aliyun/aliyun-oss-go-sdk/oss
```

### 2.3 新增包结构：`internal/base/storage/`

#### 1) `internal/base/storage/storage.go`
```go
package storage

import (
	"context"
	"io"
)

// ImageStorage 定义图片对象存储抽象接口
type ImageStorage interface {
	// PutObject 上传图片，objectKey 形如 "blogs/2026/12/10/<uuid>.jpg"，返回可公网访问的 URL 或路径
	PutObject(ctx context.Context, objectKey string, reader io.Reader, contentType string) (string, error)
	// DeleteObject 根据前端传入的 URL 或相对路径删除对象（仅允许删除 blogs/ 前缀下的文件）
	DeleteObject(ctx context.Context, fileRef string) error
}
```

#### 2) `internal/base/storage/oss_storage.go`
实现 `OSSStorage`：
- 从 `*viper.Viper` 读取配置（支持环境变量覆盖）：
  - `storage.oss.endpoint`（或 `OSS_ENDPOINT`，如 `oss-cn-hangzhou.aliyuncs.com`）
  - `storage.oss.bucket`（或 `OSS_BUCKET`）
  - `storage.oss.access_key_id`（或 `OSS_ACCESS_KEY_ID`）
  - `storage.oss.access_key_secret`（或 `OSS_ACCESS_KEY_SECRET`）
  - `storage.oss.base_url`（或 `OSS_BASE_URL`，可选，如自定义 CDN 域名 `https://cdn.example.com`；为空时自动拼接 `https://<bucket>.<endpoint>`）
  - `storage.oss.prefix`（默认 `"life-mall"`，对象键前统一加前缀，避免污染 Bucket 根目录）
- `PutObject`：
  - 最终 Key = `path.Join(prefix, objectKey)`（使用正斜杠，去掉前导 `/`）
  - 调用 `bucket.PutObject(fullKey, reader, oss.ContentType(contentType))`
  - 返回 `strings.TrimRight(baseURL, "/") + "/" + fullKey`
- `DeleteObject(ctx, fileRef)`：
  - 解析 `fileRef`：若为 `http(s)://` URL，通过 `url.Parse` 提取 `u.Path` 并去掉前导 `/`；否则清理路径。
  - **严格安全校验**：解析出的 Key 必须以 `path.Join(prefix, "blogs") + "/"` 开头，且不得包含 `..`，否则返回 `v1.ErrIncorrectFilename`。
  - 调用 `bucket.DeleteObject(fullKey)`。

#### 3) `internal/base/storage/local_storage.go`
实现 `LocalStorage`（当 `storage.driver == "local"` 时启用）：
- 根目录取 `storage.local.dir`（默认 `"web/imgs"`），URL 前缀取 `storage.local.url_prefix`（默认 `"/imgs"`）。
- 保留原路径防穿越校验逻辑，上传后返回 `"/imgs/" + objectKey`（注意：**直接返回带 `/imgs` 前缀的可用路径**，与 OSS 返回完整 URL 保持一致，前端无需再手动拼 `'/imgs' + data`！）。

#### 4) `internal/base/storage/provider.go`
提供 Wire Provider：
```go
func NewImageStorage(conf *viper.Viper) (ImageStorage, error)
```
根据 `conf.GetString("storage.driver")`（默认 `"local"`）返回 `OSSStorage` 或 `LocalStorage`。

### 2.4 改造 `internal/handler/upload.go`
- 修改构造函数签名：`NewUploadHandler(handler *Handler, store storage.ImageStorage) *UploadHandler`（同步更新 `wire.go`）。
- **上传校验增强（`UploadImage`）**：
  1. 兼容表单字段 `"file"` 与 `"image"`。
  2. **文件大小限制**：单文件不得超过 `5 * 1024 * 1024`（5MB），超限返回 HTTP `400` + `"图片大小不能超过 5MB"`。
  3. **扩展名白名单**：`jpg`, `jpeg`, `png`, `gif`, `webp`。
  4. **文件魔数头（MIME）真实校验**：读取前 512 字节调用 `http.DetectContentType(head)`，必须属于 `image/jpeg`、`image/png`、`image/gif`、`image/webp`，防止伪造后缀上传恶意脚本；校验后用 `io.MultiReader(bytes.NewReader(head), file)` 传给 `store.PutObject`。
  5. **生成对象 Key**：`blogs/YYYY/MM/DD/<uuid>.<ext>`。
  6. 返回 `v1.HandleSuccess(ctx, fileURL)`（注意：返回值为**直接可用于 `<img :src>` 的完整 URL 或 `/imgs/...` 路径**）。
- **删除接口（`DeleteBlogImg`）**：
  - 路由保持 `GET /upload/blog/delete?name=<fileURL>`（同时可兼容 `DELETE /upload/blog?name=<fileURL>`）。
  - 直接委托 `h.store.DeleteObject(ctx.Request.Context(), req.Name)`。

### 2.5 历史静态图片迁移到 OSS 说明
在上线部署前，将现有 `web/imgs/` 目录下的 `types/`、`icons/`、`blogs/` 同步上传至 OSS Bucket 的 `<prefix>/imgs/` 目录；并在前端配置环境变量 `VITE_LEGACY_ASSET_BASE_URL=https://<oss-or-cdn-domain>/<prefix>`，前端 `resolveMediaUrl()` 自动将历史相对路径 `/imgs/...` 解析为 OSS 地址，实现零 SQL 改表平滑迁移。

---

## 3. 后端改造模块二：面向访客的“演示账号 / 体验登录”模式

### 3.1 业务需求
公网部署阶段暂不接入收费短信网关，为了让简历面试官/公网访客打开网站即可完整体验所有功能（浏览、点赞/收藏、关注 Feed 流、发探店笔记、每日签到、优惠券一人一单秒杀），新增 **访客体验登录接口**，并保留标准登录接口。

### 3.2 新增接口：`POST /user/demo-login`

- **路由位置**：`userRouter.POST("/demo-login", middleware.RateLimit(...), userHandler.DemoLogin)`（无需登录）。
- **总开关控制**：仅当配置 `auth.demo.enabled == true` 时可用；关闭时返回 HTTP `403` + `"演示登录模式未开启"`。
- **请求体（JSON，`v1.DemoLoginReq`）**：
  ```json
  {
    "mode": "guest",
    "accountKey": ""
  }
  ```
  - `mode` 枚举：
    - `"guest"`（默认推荐）：**一键生成独立体验访客账号**。
      - 为避免多名访客共享同一账号导致秒杀“一人一单”冲突，每次点击为访客创建一个全新体验账号：
        - 虚拟手机号：`"199"` + 8 位随机数字（确保 DB 唯一，冲突则重试最多 3 次）
        - 昵称：`"体验官_" + random.RandString(6)`
        - 默认头像：`"/imgs/icons/default-icon.png"`
        - 写入 `tb_user` 后，**自动在 `tb_follow` 及 Redis `follows:<userId>` 中默认关注种子达人 `user_id = 1` 和 `user_id = 2`**，并将他们的历史笔记同步/触发拉取，确保新访客一登录点开「关注动态」就有内容可看！
    - `"preset"`：**体验预置达人账号**（方便快速查看已有笔记、共同关注与个人主页数据）。
      - `accountKey` 白名单映射（防任意用户 ID 越权登录）：
        - `"keke"` -> 固定登录 `tb_user.id = 2`（可可今天不吃肉，已有探店笔记）
        - `"xiaoyu"` -> 固定登录 `tb_user.id = 1`（小鱼同学，已有探店笔记）
        - `"keaiduo"` -> 固定登录 `tb_user.id = 5`（可爱多）
      - 非白名单 `accountKey` 返回 HTTP `400` + `"不支持的演示账号"`。
- **响应体（复用 `v1.LoginResp`）**：
  ```json
  {
    "success": true,
    "data": {
      "token": "uuid-v4-token",
      "user": {
        "id": 1015,
        "nickName": "体验官_a3k9p2",
        "icon": "/imgs/icons/default-icon.png"
      },
      "isDemo": true
    }
  }
  ```
  *(说明：在 `v1.LoginRespData` 中保持 `Token string` 字段向后兼容，新增可选字段 `User *SimpleUser` 与 `IsDemo bool`)*。
- **防刷限流**：
  - `mode == "guest"` 时，按客户端 IP 限流（例如每个 IP 每小时最多创建 10 个独立体验账号），防止恶意脚本刷爆 `tb_user` 表；超限返回 HTTP `429` + `"体验账号创建过于频繁，请使用预置账号或稍后再试"`。

### 3.3 原 `POST /user/login` 与 `POST /user/code` 调整
1. **密码哈希安全校验**（[internal/service/user.go](../internal/service/user.go#L133-L140)）：
   - 依赖 `golang.org/x/crypto/bcrypt`（已在 `go.mod` 中，无需新引包）。
   - 若数据库中 `user.Password` 以 `$2a$`/`$2b$` 开头，使用 `bcrypt.CompareHashAndPassword` 校验；否则拒绝登录并返回错误（禁止生产环境明文密码比对）。
   - 提供工具函数/初始化逻辑为演示账号或管理员设置 bcrypt 密码。
2. **验证码接口生产行为**（[internal/service/user.go](../internal/service/user.go#L76-L100)）：
   - 当 `env == "prod"` 且 `auth.sms.enabled == false` 时，`POST /user/code` 返回 HTTP `400` + `"当前演示环境暂未开通短信服务，请使用「一键体验登录」"`，避免用户干等收不到的短信。
   - 当 `env != "prod"` 时，保持开发验证码 `"123456"` 方便本地联调。

---

## 4. 后端改造模块三：补齐 3 个增量接口 + 订单 ID 精度修复

### 4.1 接口 1：增强 `GET /shop/of/type` 支持排序（`sortBy`）

- **修改文件**：[internal/handler/shop.go](../internal/handler/shop.go)、[internal/service/shop.go](../internal/service/shop.go)
- **接口定义**：`GET /shop/of/type`
- **Query 参数**：
  | 参数名 | 类型 | 必填 | 说明 |
  | --- | --- | --- | --- |
  | `typeId` | `uint64` | 是 | 商户分类 ID |
  | `current` | `int` | 否 | 页码，默认 `1` |
  | `sortBy` | `string` | 否 | 排序方式：`""` 或 `"distance"`（距离优先，默认）、`"comments"`（人气/评论数降序）、`"score"`（评分降序） |
  | `x` | `float64` | 否 | 经度（如 `120.149993`） |
  | `y` | `float64` | 否 | 纬度（如 `30.334229`） |
- **后端实现逻辑**：
  1. 校验 `sortBy` 仅允许 `""` / `"distance"` / `"comments"` / `"score"`，其他值默认回退为 `""`。
  2. 当 `(sortBy == "" || sortBy == "distance") && x != nil && y != nil` 时：保持现有 **Redis GEO (`GeoSearchLocation`) 5000m 半径升序检索** 逻辑不变。
  3. 当 `sortBy == "comments"` 时：GORM 查询 `Where(TypeID == typeId).Order(Comments.Desc(), ID.Desc()).FindByPage(offset, DefaultPageSize)`。
  4. 当 `sortBy == "score"` 时：GORM 查询 `Where(TypeID == typeId).Order(Score.Desc(), Comments.Desc(), ID.Desc()).FindByPage(offset, DefaultPageSize)`。
  5. 在分支 3、4 中，如果前端同时传了 `x, y`，使用 Haversine 公式在内存中为每条 `shop` 计算 `shop.Distance`（单位：米），使卡片在按人气/评分排序时也能显示距离。
  6. 返回 `v1.HandleListSuccess(ctx, shops, len(shops))`。

### 4.2 接口 2：新增 `GET /blog/of/shop`（查询商户关联探店笔记）

- **修改文件**：[internal/server/http.go](../internal/server/http.go)、[internal/handler/blog.go](../internal/handler/blog.go)、[internal/service/blog.go](../internal/service/blog.go)
- **路由挂载**：`blogRouter.GET("/of/shop", blogHandler.QueryBlogByShopID)`（公开可读；若请求带有效 JWT，`JWTAuth` 中间件会注入用户以填充点赞/收藏态）。
- **Query 参数**：
  | 参数名 | 类型 | 必填 | 说明 |
  | --- | --- | --- | --- |
  | `shopId` | `int64` | 是 | 商户 ID（对应 `tb_blog.shop_id`） |
  | `current` | `int` | 否 | 页码，默认 `1` |
- **后端实现逻辑**：
  1. `offset := (current - 1) * constants.MaxPageSize`（每页 10 条）。
  2. 查询 `s.query.Blog.Where(s.query.Blog.ShopID.Eq(shopId)).Order(s.query.Blog.CreateTime.Desc(), s.query.Blog.ID.Desc()).FindByPage(offset, constants.MaxPageSize)`。
  3. **直接复用现有内部方法** `s.enrichBlogs(ctx, blogs)`（位于 [internal/service/blog.go](../internal/service/blog.go)），自动补全作者头像/昵称、当前用户 `isLike`/`isCollect` 及 Redis 最新点赞/收藏数。
  4. 返回 `v1.HandleListSuccess(ctx, blogs, len(blogs))`。

### 4.3 接口 3：新增 `GET /voucher-order/of/me`（查询我的优惠券订单）

- **修改文件**：[api/v1/voucher_order.go](../api/v1/voucher_order.go)、[internal/server/http.go](../internal/server/http.go)、[internal/handler/voucher_order.go](../internal/handler/voucher_order.go)、[internal/service/voucher_order.go](../internal/service/voucher_order.go)
- **路由挂载**：`voucherOrderRouter.GET("/of/me", voucherOrderHandler.QueryMyOrders)`（挂载在已有的 `middleware.Login()` 分组内）。
- **Query 参数**：`current`（`int`，默认 `1`）。
- **响应 DTO（`api/v1/voucher_order.go`）**：
  ```go
  type MyVoucherOrderItem struct {
      ID           string     `json:"id"`           // 必须为字符串，防止 64 位 ID 在 JS 丢失精度
      VoucherID    uint64     `json:"voucherId"`
      ShopID       uint64     `json:"shopId"`
      ShopName     string     `json:"shopName"`
      VoucherTitle string     `json:"voucherTitle"`
      SubTitle     string     `json:"subTitle"`
      PayValue     uint64     `json:"payValue"`     // 单位：分
      ActualValue  int64      `json:"actualValue"`  // 单位：分
      PayType      uint8      `json:"payType"`      // 1:余额 2:支付宝 3:微信
      Status       uint8      `json:"status"`       // 1:未支付 2:已支付 3:已核销 4:已取消 5:退款中 6:已退款
      CreateTime   *time.Time `json:"createTime"`
  }
  ```
- **后端实现逻辑**：
  1. 从 `user_holder.GetUser(ctx)` 获取当前 `userID`。
  2. 分页查询 `tb_voucher_order`（`user_id = ?`，按 `create_time DESC, id DESC`，每页 `constants.MaxPageSize = 10`）。
  3. 批量收集 `voucherIds` 查询 `tb_voucher`，再批量收集 `shopIds` 查询 `tb_shop`，在内存中组装 `[]*v1.MyVoucherOrderItem`（避免 N+1 查询）。
  4. 同时查询 `tb_seckill_reservation` 中该用户状态为 `RESERVED` 但尚未落入 `tb_voucher_order` 的记录（异步消费延迟期间可作为“排队出单中”订单展示或合并去重，提升异步秒杀体验）。
  5. 返回 `v1.HandleListSuccess(ctx, items, len(items))`。

### 4.4 修复秒杀下单接口 64 位 `orderId` 精度问题
- 修改 [internal/handler/voucher_order.go](../internal/handler/voucher_order.go#L37)：
  - `SeckillVoucher` 将 `orderId` 转为字符串返回：`v1.HandleSuccess(ctx, strconv.FormatInt(orderId, 10))`。
  - 响应示例：`{"success": true, "data": "665123456789012481"}`。

---

## 5. 后端改造模块四：公网生产安全加固规范

### 5.1 管理员接口鉴权中间件：`internal/middleware/admin_auth.go`
- **保护范围**（[internal/server/http.go](../internal/server/http.go)）：
  - `PUT /shop`
  - `POST /voucher`
  - `POST /voucher/seckill`
- **实现规则**：
  - 读取配置 `security.admin_api_key`（优先读取环境变量 `ADMIN_API_KEY`）。
  - 若 `admin_api_key == ""`：直接返回 HTTP `403` + `{"success": false, "errorMsg": "管理接口未启用"}`（默认拒绝原则）。
  - 读取请求头 `X-Admin-Key`，使用 `subtle.ConstantTimeCompare([]byte(got), []byte(expected)) == 1` 校验；不通过返回 HTTP `403` + `{"success": false, "errorMsg": "无管理员权限"}`。

### 5.2 Redis 接口限流中间件：`internal/middleware/rate_limit.go`
- 基于现有 `*redis.Client` 实现轻量级 Redis 计数器/滑动窗口限流（单 Lua 脚本原子 `INCR` + 首次 `EXPIRE`）：
  ```go
  func RateLimit(rdb *redis.Client, keyPrefix string, limit int, window time.Duration, byUser bool) gin.HandlerFunc
  ```
- **建议限流策略**：
  | 接口 | 维度 | 阈值 | 超限响应 |
  | --- | --- | --- | --- |
  | `POST /user/demo-login` | 客户端 IP (`c.ClientIP()`) | 20 次 / 小时（`guest` 建号内部额外限制 10 次 / 小时） | HTTP `429` |
  | `POST /user/code` | 客户端 IP | 5 次 / 分钟 | HTTP `429` |
  | `POST /upload/blog` | UserID | 20 次 / 分钟 | HTTP `429` |
  | `POST /voucher-order/seckill/:id` | UserID | 5 次 / 10 秒 | HTTP `429` |

### 5.3 CORS 白名单收敛：`internal/middleware/cors.go`
- 修改为 `CORSMiddleware(conf *viper.Viper) gin.HandlerFunc`：
  - 读取 `security.cors_allowed_origins`（`[]string`）。
  - 仅当请求的 `Origin` 命中白名单时，才设置 `Access-Control-Allow-Origin: <origin>` 和 `Access-Control-Allow-Credentials: true`。
  - 生产环境走同源 Nginx 反代时可仅配置自有域名（如 `https://mall.example.com`）；开发环境配置 `http://localhost:5173`。

### 5.4 生产环境关闭 Swagger 文档
- 修改 [internal/server/http.go](../internal/server/http.go#L45-L51)：
  ```go
  if conf.GetString("env") != "prod" {
      docs.SwaggerInfo.BasePath = "/"
      s.GET("/swagger/*any", ginSwagger.WrapHandler(...))
  }
  ```

### 5.5 生产配置文件完整规范：`config/prod.yml`（及环境变量覆盖）
在 `pkg/config/config.go` 中确保开启 `viper.AutomaticEnv()` + `viper.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))`，使 `config/prod.yml` 中所有敏感项均可由容器环境变量覆盖。

`config/prod.yml` 目标结构：
```yaml
env: prod

http:
  host: 0.0.0.0
  port: 8081

data:
  db:
    life_mall:
      driver: mysql
      dsn: "${MYSQL_DSN}" # 例如 root:StrongPass@tcp(mysql:3306)/life_mall?charset=utf8mb4&parseTime=True&loc=Local
  redis:
    addr: "redis:6379"
    password: "${REDIS_PASSWORD}"
    db: 0
    read_timeout: 0.5s
    write_timeout: 0.5s
  rabbitmq:
    url: "${RABBITMQ_URL}" # 例如 amqp://lifemall:StrongMQPass@rabbitmq:5672/

storage:
  driver: "oss" # local | oss
  local:
    dir: "./storage/imgs"
    url_prefix: "/imgs"
  oss:
    endpoint: "${OSS_ENDPOINT}"           # 如 oss-cn-hangzhou.aliyuncs.com
    bucket: "${OSS_BUCKET}"
    access_key_id: "${OSS_ACCESS_KEY_ID}"
    access_key_secret: "${OSS_ACCESS_KEY_SECRET}"
    base_url: "${OSS_BASE_URL}"           # 可选 CDN 域名，如 https://img.example.com
    prefix: "life-mall"

auth:
  sms:
    enabled: false
  demo:
    enabled: true
    guest_hourly_limit_per_ip: 10

security:
  admin_api_key: "${ADMIN_API_KEY}"
  cors_allowed_origins:
    - "https://your-domain.com"

log:
  log_level: info
  mode: both
  encoding: json
  log_file_name: "./storage/logs/server.log"
  max_backups: 30
  max_age: 7
  max_size: 1024
  compress: true
```
*(注意：如果 Viper 本身不解析 `${VAR}` 占位符，请在 `pkg/config/config.go` 读取 YAML 后通过 `os.ExpandEnv` 展开，或直接使用 Viper `BindEnv` 绑定明确环境变量名)*。

---

## 6. 前端开发模块：Vue 3 桌面网页版重构（`frontend/`）

### 6.1 技术栈与版本规范
在 `D:\life-mall\frontend` 初始化独立项目：
- **Vue**: `^3.5`（全面采用 `<script setup lang="ts">`）
- **TypeScript**: `^5.6`
- **Vite**: `^6.0`
- **Vue Router**: `^4.4`（`createWebHistory()`）
- **Pinia**: `^2.2`
- **Element Plus**: `^2.8` + `@element-plus/icons-vue`（配置 `unplugin-vue-components` + `unplugin-auto-import` 按需引入，减小首屏体积）
- **Tailwind CSS**: `^4.0`（或 `^3.4`，选稳定熟悉版本即可，需避免与 Element Plus 按钮样式冲突）
- **Axios**: `^1.7`
- **Day.js**: `^1.11`
- **@vueuse/core**: `^11.0`（`useIntersectionObserver`、`useDebounceFn`）

### 6.2 目录结构规范
```text
frontend/
├── index.html
├── package.json
├── tsconfig.json
├── vite.config.ts
├── .env.development              # VITE_API_BASE_URL=/api, VITE_LEGACY_ASSET_BASE_URL=
├── .env.production               # VITE_API_BASE_URL=/api, VITE_LEGACY_ASSET_BASE_URL=https://<oss-domain>/life-mall
└── src/
    ├── main.ts
    ├── App.vue
    ├── styles/
    │   ├── variables.css         # 品牌色、圆角、阴影、版心变量
    │   └── main.css              # Tailwind 入口 + Element Plus 主题色覆写 (--el-color-primary: #ff6633)
    ├── types/
    │   └── api.ts                # 严格对齐 Go api/v1 & internal/model 的 TS 类型
    ├── utils/
    │   ├── media.ts              # resolveMediaUrl() & splitImages()
    │   ├── price.ts              # formatPriceFromFen() & calcDiscount()
    │   ├── sanitize.ts           # formatBlogContent() 安全换行渲染
    │   └── time.ts               # formatRelativeTime() & formatSeckillCountdown()
    ├── api/
    │   ├── request.ts            # Axios 封装、Token 注入、401 弹窗/跳登录、统一解包
    │   ├── user.ts
    │   ├── shop.ts
    │   ├── blog.ts
    │   ├── follow.ts
    │   ├── voucher.ts
    │   └── upload.ts
    ├── stores/
    │   ├── auth.ts               # token(localStorage)、user、userInfo、signCount、loginModalVisible
    │   ├── location.ts           # city("杭州")、x(120.149993)、y(30.334229)、定位刷新
    │   └── category.ts           # shopTypes 内存缓存，避免切页重复请求
    ├── router/
    │   └── index.ts              # 路由表 + requiresAuth 守卫 + scrollBehavior
    ├── layouts/
    │   └── MainLayout.vue        # Sticky TopNavbar + 版心 main(max-w-[1280px]) + Footer + 全局 LoginModal
    ├── components/
    │   ├── TopNavbar.vue         # Logo + 城市定位 + 全局搜索框 + 导航项 + 发笔记按钮 + 签到徽章 + 用户下拉菜单
    │   ├── BlogCard.vue          # 探店笔记卡片（封面图+标题+作者+点赞/收藏互动）
    │   ├── ShopCard.vue          # PC 宽卡片商户项（左图+中详情+右价格/距离）
    │   ├── VoucherCard.vue       # 代金券/秒杀倒计时卡片（含库存条、状态按钮、loading 锁）
    │   ├── SignInCard.vue        # 每日签到 & 连续签到天数展示组件
    │   └── LoginModal.vue        # 一键体验登录（推荐）+ 预置达人切换 + 手机验证码/密码登录弹窗
    └── views/
        ├── HomeView.vue          # 首页（10列分类条 + 热门探店/关注Feed双Tab + 4列瀑布流 + 右侧/顶部签到卡）
        ├── ShopListView.vue      # 商户分类筛选 & 全局搜索结果页
        ├── ShopDetailView.vue    # PC 左8右4 商户详情页 + 代金券秒杀 + 关联探店笔记列表
        ├── BlogDetailView.vue    # PC 左右分栏（左60%桌面画廊，右40%作者/正文/商户卡/点赞列表/互动栏）
        ├── BlogEditView.vue      # PC 居中图文发布工作台（OSS 多图上传/删除 + 商户远程搜索选择器）
        ├── ProfileView.vue       # 个人中心（Banner + 签到 + Tabs: 我的笔记 / 我的优惠券订单）
        ├── UserProfileView.vue   # 他人主页（Banner + 关注 + Tabs: TA的笔记 / 共同关注）
        └── LoginView.vue         # 独立登录页（复用 LoginModal 核心表单，适配直接访问 /login）
```

### 6.3 视觉与响应式设计规范（PC 优先，兼顾移动端）
- **色彩体系**：
  - 品牌主色：`#FF6633`（悬浮 `#E85525`，浅背景 `#FFF3EE`）
  - 页面画布底色：`#F7F8FA`
  - 卡片背景：`#FFFFFF`，边框 `1px solid #EFEFEF`，圆角 `12px`，悬停阴影 `0 8px 24px rgba(0, 0, 0, 0.06)`
  - 主文字：`#1F2329`，次要文字：`#646A73`，辅助提示：`#8F959E`
- **版心与栅格断点**：
  - 最大版心：`max-width: 1280px; margin: 0 auto; padding: 0 24px;`
  - 探店笔记流栅格：`grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4 gap-5`
  - 商户详情 / 笔记详情：桌面端（`lg:` 及以上）双栏布局；平板/手机（`<1024px`）自动堆叠为单栏。
  - 顶部导航栏：高度 `64px`，`sticky top-0 z-50`，毛玻璃白底 `bg-white/95 backdrop-blur border-b border-gray-100`；彻底移除旧版移动端底部 `footBar`。

### 6.4 关键前端工具函数规范

#### 1) `src/utils/media.ts`（新旧图片路径兼容核心）
```ts
const LEGACY_BASE = (import.meta.env.VITE_LEGACY_ASSET_BASE_URL || '').replace(/\/$/, '')

export function resolveMediaUrl(raw?: string | null): string {
  if (!raw) return resolveMediaUrl('/imgs/icons/default-icon.png')
  const trimmed = raw.trim()
  if (/^https?:\/\//i.test(trimmed)) return trimmed
  if (trimmed.startsWith('/imgs/')) return `${LEGACY_BASE}${trimmed}`
  if (trimmed.startsWith('imgs/')) return `${LEGACY_BASE}/${trimmed}`
  // 兼容 tb_shop_type.icon（如 "types/ms.png"）
  return `${LEGACY_BASE}/imgs/${trimmed.replace(/^\/+/, '')}`
}

export function splitImages(images?: string | null): string[] {
  if (!images) return []
  return images
    .split(',')
    .map((s) => s.trim())
    .filter(Boolean)
    .map(resolveMediaUrl)
}
```

#### 2) `src/utils/sanitize.ts`（安全渲染历史 `<br/>` 正文）
```ts
export function formatBlogContent(raw?: string | null): string {
  if (!raw) return ''
  return raw
    .replace(/<br\s*\/?>/gi, '\n')
    .replace(/\r\n/g, '\n')
}
```
在模板中**必须**使用 `{{ formatBlogContent(blog.content) }}` 配合 CSS `whitespace-pre-wrap break-words`，严禁使用 `v-html`。

#### 3) `src/api/request.ts`（网络拦截与 Token 策略）
- `baseURL: import.meta.env.VITE_API_BASE_URL || '/api'`
- `timeout: 10000`（上传接口单独覆盖为 `30000`）
- Token 持久化使用 **`localStorage.getItem('lifemall_token')`**（解决 PC 新标签页打开掉登录的问题）
- 请求拦截器自动写入 `config.headers.Authorization = 'Bearer ' + token`
- 响应拦截器：
  - 后端返回 `response.data.success === true` 时，返回完整 `{ data, total }`（或封装便捷方法返回 `data`）
  - `success === false` 时，`ElMessage.error(response.data.errorMsg || '操作失败')` 并 `Promise.reject`
  - HTTP `401` 时：清除本地 Token 与 `authStore.user`，打开全局 `authStore.openLoginModal()`（若当前处于需强登录页面如 `/blogs/new`、`/me`，则跳转 `/login?redirect=<fullPath>`）
  - HTTP `429` 时：友好提示“操作太频繁了，请稍后再试”。

### 6.5 前后端完整 API 契约总表（TypeScript 对齐清单）

| 模块 | Method & Path | 鉴权 | 请求参数 | 响应 `data` 结构 | 说明 |
| --- | --- | --- | --- | --- | --- |
| **认证** | `POST /user/demo-login` | 公开(限流) | `{ mode: 'guest'\|'preset', accountKey?: 'keke'\|'xiaoyu'\|'keaiduo' }` | `{ token: string, user: SimpleUser, isDemo: boolean }` | **新增**，访客体验入口 |
| 认证 | `POST /user/code` | 公开(限流) | Query: `phone` | `null` | 发送验证码 |
| 认证 | `POST /user/login` | 公开 | Body: `{ phone, code?, password? }` | `{ token: string }` | 验证码/密码登录 |
| 认证 | `POST /user/logout` | 可选 | Header `Authorization` | `null` | 退出登录 |
| 用户 | `GET /user/me` | 登录 | - | `SimpleUser` (`{id, nickName, icon}`) | 当前登录用户 |
| 用户 | `GET /user/:id` | 公开 | Path: `id` | `SimpleUser` | 查询他人简略信息 |
| 用户 | `GET /user/info/:id` | 公开 | Path: `id` | `UserInfo \| null` | 用户资料详情 |
| 签到 | `POST /user/sign` | 登录 | - | `null` | 每日签到（Redis Bitmap） |
| 签到 | `GET /user/sign/count` | 登录 | - | `number` | 当月截至今日连续签到天数 |
| 分类 | `GET /shop-type/list` | 公开 | - | `ShopType[]` (`{id, name, icon, sort}`) | 10 个商户分类 |
| 商户 | `GET /shop/of/type` | 公开 | Query: `typeId, current, sortBy?, x?, y?` | `Shop[]` | **增强**，支持距离/人气/评分 |
| 商户 | `GET /shop/of/name` | 公开 | Query: `name, current` | `Shop[]` | 全局关键词搜索商户 |
| 商户 | `GET /shop/:id` | 公开 | Path: `id` | `Shop` | 商户详情 |
| 笔记 | `GET /blog/hot` | 公开 | Query: `current` | `Blog[]` | 热度榜分页 |
| 笔记 | `GET /blog/of/follow` | 登录 | Query: `lastId, offset, cursorId` | `{ list: Blog[], minTime: number, offset: number, lastId: number }` | 关注 Feed 流（首次 `lastId=Date.now(), offset=0, cursorId=0`） |
| 笔记 | `GET /blog/of/shop` | 公开 | Query: `shopId, current` | `Blog[]` | **新增**，商户关联探店笔记 |
| 笔记 | `GET /blog/of/me` | 登录 | Query: `current` | `Blog[]` | 我的笔记 |
| 笔记 | `GET /blog/of/user` | 公开 | Query: `id, current` | `Blog[]` | 指定用户笔记 |
| 笔记 | `GET /blog/:id` | 公开 | Path: `id` | `Blog` | 笔记详情 |
| 笔记 | `GET /blog/likes/:id` | 公开 | Path: `id` | `SimpleUser[]` | 点赞 Top5 用户头像 |
| 笔记 | `POST /blog` | 登录 | Body: `{ shopId, title, images, content }` | `number` (blogId) | 发布探店笔记 |
| 笔记 | `PUT /blog/like/:id` | 登录 | Path: `id` | `null` | 点赞/取消点赞 |
| 笔记 | `PUT /blog/collect/:id` | 登录 | Path: `id` | `null` | 收藏/取消收藏 |
| 关注 | `GET /follow/or/not/:id` | 公开 | Path: `id` | `boolean` | 是否已关注某用户 |
| 关注 | `PUT /follow/:id/:isFollow` | 登录 | Path: `id`, `isFollow` (`true`/`false`) | `null` | 关注/取消关注 |
| 关注 | `GET /follow/common/:id` | 登录 | Path: `id` | `SimpleUser[]` | 共同关注列表 |
| 优惠券 | `GET /voucher/list/:shopId` | 公开 | Path: `shopId` | `Voucher[]` | 商户优惠券列表（含秒杀券库存/起止时间） |
| 订单 | `POST /voucher-order/seckill/:id` | 登录(限流) | Path: `id` (voucherId) | `string` (64位订单ID字符串) | **已修复精度**，秒杀下单 |
| 订单 | `GET /voucher-order/of/me` | 登录 | Query: `current` | `MyVoucherOrderItem[]` | **新增**，我的优惠券订单 |
| 上传 | `POST /upload/blog` | 登录(限流) | `multipart/form-data` (`file`) | `string` (完整 OSS URL 或 `/imgs/...`) | **已迁 OSS**，上传图片 |
| 上传 | `GET /upload/blog/delete` | 登录 | Query: `name` (URL 或路径) | `null` | **已迁 OSS**，删除未发布图片 |

### 6.6 核心页面交互验收细节

1. **首页 (`HomeView.vue`)**：
   - 顶栏搜索框输入关键词回车 -> 跳转 `/shops?keyword=<kw>`；城市定位按钮可触发浏览器定位并支持重置为杭州默认坐标。
   - 分类导航区：10 个分类图标横向网格展示，点击跳转 `/shops?typeId=<id>&typeName=<name>`。
   - 内容区双 Tab：
     - **热门探店**：默认加载 `/blog/hot?current=1`，使用 `IntersectionObserver` 实现底部自动加载，有骨架屏和“已加载全部”提示；卡片支持直接点赞（乐观更新或刷新单条状态）。
     - **关注动态（Feed 流）**：未登录时展示引导卡片 + 一键体验登录按钮；登录后按复合游标 `(minTime, offset, lastId)` 调用 `/blog/of/follow`（首次传 `lastId: Date.now(), offset: 0, cursorId: 0`，后续传上次返回的 `minTime`、`offset`、`lastId`），当 `list.length === 0` 时标记 `noMore = true`。
   - 侧边/顶部轻量化 `SignInCard.vue`：登录后自动拉取 `/user/sign/count`，点击“今日签到”调用 `POST /user/sign` 并刷新连续天数。
2. **商户列表与搜索页 (`ShopListView.vue`)**：
   - 分类筛选与排序切换时，**必须重置 `current = 1`、`shops = []`、`noMore = false`** 后再请求（彻底修复旧版重复追加 Bug）。
   - 支持两种模式：带 `keyword` 查询走 `/shop/of/name`；按分类查看走 `/shop/of/type`（带 `sortBy`、`x`、`y`）。
3. **商户详情页 (`ShopDetailView.vue`)**：
   - 左 8 右 4 PC 布局；顶部多图画廊支持 `el-image` 大图预览，彻底清除旧版美团/点评防盗链外链与硬编码假评价。
   - **代金券与秒杀区 (`VoucherCard.vue`)**：
     - 过滤掉状态非上架或已过期的券（或置灰展示“已结束”）。
     - 秒杀券（`type === 1`）实时倒计时（未开始显示距开抢倒计时、进行中显示距结束倒计时与剩余库存）。
     - 点击「限时抢购」：未登录弹出 `LoginModal`；已登录加按钮 `loading` 防连点，调用 `POST /voucher-order/seckill/:id`，成功后弹出带**订单号字符串**和“查看我的订单”按钮的成功弹窗，并立即本地库存 `-1` / 重新拉取券列表。
   - 底部 **「探店笔记」区**：调用新增的 `GET /blog/of/shop?shopId=:id` 渲染真实探店卡片，并附带“写一条该店探店笔记”快捷按钮（跳 `/blogs/new?shopId=:id&shopName=...`）。
4. **探店笔记详情页 (`BlogDetailView.vue`)**：
   - PC 左右分栏卡片（居中 `max-w-[1100px]`，高度约 `calc(100vh - 112px)`）：
     - 左 60%：`ElCarousel` 桌面轮播 + 底部缩略图条 + 键盘左右方向键监听 + 点击放大预览。
     - 右 40%：顶部作者栏（点击跳 `/users/:userId`，本人则跳 `/me`）+ 关注按钮；中间可滚动正文（安全文本换行）+ 可点击的关联商户卡（评分 `disabled` 只读）+ 点赞头像列表；底部固定点赞/收藏/复制链接栏。
5. **发布探店笔记页 (`BlogEditView.vue`)**：
   - 支持多图上传（最多 9 张，限制单张 5MB，预览与删除同步调用 OSS 上传/删除接口）。
   - 关联商户支持 URL 参数预填（从商户详情跳入时自动带入）及 `ElSelect` 远程搜索（防抖调用 `/shop/of/name`）。
   - 表单校验：至少 1 张图、标题非空、正文非空、必须选择关联商户。
6. **个人中心 (`ProfileView.vue`) & 他人主页 (`UserProfileView.vue`)**：
   - 正确显示 `info.introduce`（修复旧版漏写插值 Bug）。
   - 个人中心 Tabs：
     - **我的笔记**：4 列卡片网格，点击可跳转 `/blogs/:id`。
     - **我的优惠券订单**：调用新增 `GET /voucher-order/of/me`，以清晰订单卡片/表格展示订单号、商户名、券标题、实付/面值、状态标签与下单时间。
   - 他人主页 Tabs：**TA 的笔记** 与 **共同关注**（点击共同关注用户可跳转对方主页）。
7. **登录弹窗 (`LoginModal.vue`) & 登录页 (`LoginView.vue`)**：
   - 顶部显眼主操作区：**「🚀 一键体验登录（推荐访客）」**（调用 `POST /user/demo-login` `mode: 'guest'`），下方提供预置达人快捷切换按钮（`可可今天不吃肉` / `小鱼同学`）。
   - 折叠/次级 Tab 保留「手机号验证码登录」与「账号密码登录」，勾选协议后提交；登录成功后自动拉取 `/user/me` 与 `/user/sign/count`，关闭弹窗或回跳 `redirect` 页面。

---

## 7. 容器化与生产部署规范

### 7.1 后端多阶段 `Dockerfile`（新增于 `D:\life-mall\Dockerfile`）
```dockerfile
FROM golang:1.24-alpine AS builder
WORKDIR /app
ENV GOPROXY=https://goproxy.cn,direct
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o /app/bin/server ./cmd/server

FROM alpine:3.20
WORKDIR /app
RUN apk add --no-cache ca-certificates tzdata
ENV TZ=Asia/Shanghai
COPY --from=builder /app/bin/server /app/server
COPY config/prod.yml /app/config/prod.yml
RUN mkdir -p /app/storage/logs /app/storage/imgs
EXPOSE 8081
ENTRYPOINT ["/app/server", "-conf", "/app/config/prod.yml"]
```

### 7.2 前端生产 `frontend/Dockerfile`
```dockerfile
FROM node:22-alpine AS builder
WORKDIR /app
COPY package.json package-lock.json* ./
RUN npm ci
COPY . .
RUN npm run build

FROM nginx:1.27-alpine
COPY --from=builder /app/dist /usr/share/nginx/html/dist
EXPOSE 80
```

### 7.3 生产 Nginx 配置：`deploy/docker-compose/nginx.prod.conf`
```nginx
worker_processes auto;

events {
    worker_connections 2048;
}

http {
    include       mime.types;
    default_type  application/octet-stream;
    sendfile      on;
    keepalive_timeout 65;
    server_tokens off;
    client_max_body_size 10m;

    gzip on;
    gzip_min_length 1k;
    gzip_comp_level 5;
    gzip_types text/plain text/css application/javascript application/json image/svg+xml;

    upstream backend {
        server backend:8081 max_fails=3 fail_timeout=15s;
        keepalive 32;
    }

    server {
        listen 80;
        server_name _;

        # 基础安全头
        add_header X-Content-Type-Options "nosniff" always;
        add_header X-Frame-Options "SAMEORIGIN" always;
        add_header Referrer-Policy "strict-origin-when-cross-origin" always;

        # Vue 3 SPA 静态资源与 History 路由兜底
        location / {
            root /usr/share/nginx/html/dist;
            index index.html;
            try_files $uri $uri/ /index.html;
        }

        # Vite 带哈希构建资源长缓存
        location /assets/ {
            root /usr/share/nginx/html/dist;
            expires 1y;
            add_header Cache-Control "public, immutable";
        }

        # 兜底本地图片（若部分静态资源未迁 OSS 时使用）
        location /imgs/ {
            alias /usr/share/nginx/imgs/;
            expires 30d;
            add_header Cache-Control "public";
        }

        # Go 后端 API 反向代理
        location /api/ {
            proxy_http_version 1.1;
            proxy_set_header Connection "";
            proxy_set_header Host $host;
            proxy_set_header X-Real-IP $remote_addr;
            proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
            proxy_set_header X-Forwarded-Proto $scheme;
            proxy_connect_timeout 5s;
            proxy_read_timeout 30s;
            rewrite ^/api/(.*)$ /$1 break;
            proxy_pass http://backend;
        }
    }
}
```
*(说明：上线域名配置 SSL 时，可配合宿主机 Certbot / Caddy 或在 `nginx.prod.conf` 增加 443 server 块并 301 重定向 80 -> 443)*。

### 7.4 生产编排：`deploy/docker-compose/docker-compose.prod.yml` 与 `.env.prod.example`
核心安全与运维要求：
- 所有服务运行在同一内部 Docker 网络 `lifemall-net`。
- **仅 `nginx` 对外暴露 `80:80`（及 `443:443`）**；`mysql`、`redis`、`rabbitmq`、`backend` 均不对外映射宿主机公网端口。
- `mysql`、`redis` 挂载命名卷（`mysql_data`、`redis_data`）持久化数据，Redis 开启 `--appendonly yes`。
- 所有密码与 OSS 密钥通过 `.env.prod`（加入 `.gitignore`，仓库仅提交 `.env.prod.example`）注入容器环境变量。

---

## 8. 推荐交给 DeepSeek 的分批实施顺序（5 个独立批次）

> 为避免一次性生成代码上下文过长导致遗漏或截断，建议按以下 **5 个批次** 将本文档对应章节喂给 DeepSeek，每批完成后本地编译/自测通过再进入下一批：

| 批次 | 交给 DeepSeek 的任务范围 | 本批验收标准 |
| --- | --- | --- |
| **Batch 1** | **后端 OSS 存储 + 安全加固**<br>实现 `internal/base/storage/*`、改造 `upload.go`、新增 `admin_auth.go` & `rate_limit.go`、收敛 `cors.go`、生产关闭 Swagger、完善 `prod.yml` 与 Wire 注入 | `go build ./cmd/server` 通过；本地模式与 OSS 模式上传/删除图片均正常；无 `X-Admin-Key` 调 `PUT /shop` 返回 403；超频触发 429 |
| **Batch 2** | **后端访客演示登录 + 3 个增量接口 + 精度修复**<br>实现 `POST /user/demo-login`（guest/preset + IP 限流 + 自动关注 1/2）、bcrypt 密码校验、`GET /shop/of/type?sortBy=`、`GET /blog/of/shop`、`GET /voucher-order/of/me`、秒杀返回 string 订单 ID | `go test ./...` 与接口 curl 联调全部通过；guest 演示登录后 `GET /blog/of/follow` 有数据、秒杀返回 18 位完整字符串订单号且可在 `/voucher-order/of/me` 查到 |
| **Batch 3** | **前端工程初始化 + 基础层 + 导航与登录**<br>搭建 `frontend/`（Vite + Vue 3 + TS + Element Plus + Tailwind + Pinia + Router），实现 `utils/*`、`types/api.ts`、`api/*`、`stores/*`、`MainLayout.vue`、`TopNavbar.vue`、`LoginModal.vue`、`LoginView.vue` | `npm run dev` 正常代理 `/api`；一键体验登录成功写入 `localStorage` 且新标签页保持登录态；顶栏搜索与城市定位交互正常 |
| **Batch 4** | **前端全部核心业务视图**<br>实现 `HomeView`（分类+热门/关注Feed双Tab+签到）、`ShopListView`、`ShopDetailView`（画廊+秒杀+关联笔记）、`BlogDetailView`（PC左右分栏画廊）、`BlogEditView`（OSS多图上传+商户搜索）、`ProfileView`（含订单Tab）、`UserProfileView` | 全流程手工走查：浏览 -> 搜索/排序 -> 秒杀抢购 -> 个人中心看订单 -> 每日签到 -> OSS 传图发笔记 -> 笔记详情键盘切图/点赞收藏 -> 关注/查看 Feed 流全部无报错、无裂图、无 XSS |
| **Batch 5** | **容器化与生产部署配置**<br>编写根目录 `Dockerfile`、`frontend/Dockerfile`、`nginx.prod.conf`、`docker-compose.prod.yml`、`.env.prod.example`，并同步 `web/imgs` 到 OSS | `docker compose -f deploy/docker-compose/docker-compose.prod.yml up -d --build` 一键拉起全栈；刷新任意深层路由（如 `/shops/1`、`/blogs/4`）均不报 404；公网端口仅暴露 80/443 |
