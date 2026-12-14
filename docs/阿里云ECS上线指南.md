# LifeMall 阿里云 ECS 上线指南（无域名 / 无 OSS 版）

> 适用场景：单台阿里云 ECS，用公网 IP + HTTP 80 直接访问，图片存服务器本地卷。
> 后续加域名、HTTPS、OSS 的升级路径见文末第 7 节，改动量都很小。

---

## 1. 购买 ECS

### 1.1 关于「百炼平台卡券」

百炼（Model Studio）是阿里云的模型服务平台，**它的代金券绝大多数只能抵扣百炼自身的模型调用/训练费用，不能用来买 ECS**。

请先确认：控制台 → **费用与成本 → 卡券** → 点开该券看「适用产品」。
- 若适用范围写的是「百炼 / 大模型服务平台」→ 买 ECS 用不上，建议留作后续接入 AI 功能时用。
- 若写的是「通用 / 云服务器 ECS」→ 可以在下单时勾选抵扣（通常只支持后付费或续费）。

### 1.2 配置建议

本项目全栈包含 **MySQL 8 + Redis + RabbitMQ + Go 服务 + Nginx**，五个容器常驻：

| 项目 | 最低可用 | 推荐 |
|---|---|---|
| CPU / 内存 | 2 核 4G | 4 核 8G（要压测秒杀或并发较高时） |
| 系统盘 | 40G ESSD | 60G ESSD |
| 带宽 | 3M 固定带宽 | 5M 或按使用流量 |
| 镜像 | Ubuntu 24.04 LTS 64 位 | 同左（Alibaba Cloud Linux 3 也可） |
| 地域 | 华东1（杭州）/ 华北2（北京），离你和面试官近即可 | 与后续 OSS Bucket 同地域 |

> 2 核 2G 不建议：MySQL 8 + RabbitMQ 会争内存，容易被 OOM Killer 杀掉。部署脚本会自动检测内存并加 2G swap 兜底，但仍建议 4G 起。
>
> 购买前需完成**阿里云实名认证**。用公网 IP 直接访问 HTTP **不需要备案**，只有绑定域名才需要。

### 1.3 如果走免费试用，选哪个

免费试用是**按小时扣免费额度**，跑满 24 小时/天会持续消耗额度，额度用完不会自动停机，而是转按量付费开始扣钱。

| 选项 | 免费时长 | 折算天数（7×24 运行） | 建议 |
|---|---|---|---|
| 2核2G 经济型 e | 2439 h | ≈ 101 天 | 内存不够，跑全栈有 OOM 风险 |
| **2核4G 经济型 e** | **1181 h** | **≈ 49 天** | **推荐**：内存达标，时长最长 |
| 2核4G 通用算力型 u1 | 789 h | ≈ 33 天 | 独享 vCPU 更稳，但时长少 16 天 |
| 4核8G 经济型 e | 626 h | ≈ 26 天 | 要压测秒杀才需要 |

**结论：2核4G 经济型 e + Ubuntu + 不预装应用。**

经济型 e 是共享 CPU，在服务器上编译 Go/前端会慢，所以本项目支持**免编译部署**：本机交叉编译好 Linux 二进制和前端 dist 后上传，服务器上只拉 3 个基础镜像、几秒完成构建（见 4.1）。这样共享 CPU 的短板就绕开了。

> 免费期结束前记得处理：续费（约 0.254 元/小时 ≈ 185 元/月）或释放实例，否则会按量计费。

---

## 2. 配置安全组（关键，最容易漏）

ECS 控制台 → 实例 → 安全组 → 配置规则 → **入方向**，放行：

| 端口 | 用途 | 授权对象 |
|---|---|---|
| 22 | SSH 登录 | 建议填你本机公网 IP，不要 0.0.0.0/0 |
| 80 | 网站 HTTP | 0.0.0.0/0 |
| 443 | 后续 HTTPS | 0.0.0.0/0（现在可不加） |

**不要**放行 3306 / 6379 / 5672 / 8081。生产编排里这些服务都没有映射到宿主机端口，只在内网 `lifemall-net` 互通。

---

## 3. 把代码传到服务器

### 方式 A：Git 拉取（推荐，后续更新方便）

```bash
# 服务器上
dnf install -y git || apt-get install -y git
git clone https://github.com/mazhiwei-eng/life-mall.git /opt/life-mall
cd /opt/life-mall
```

> 若仓库是私有的，用 `https://<token>@github.com/...` 形式，或在本机 `scp` 上传。

### 方式 B：本机打包上传（GitHub 访问慢时）

```bash
# 本机（Windows Git Bash）执行
cd /d/life-mall
tar --exclude=node_modules --exclude=.git --exclude=frontend/dist --exclude=server.exe \
    -czf lifemall.tar.gz .
scp lifemall.tar.gz root@<ECS公网IP>:/opt/
```

```bash
# 服务器上
mkdir -p /opt/life-mall && tar -xzf /opt/lifemall.tar.gz -C /opt/life-mall
cd /opt/life-mall
```

---

## 4. 一键部署

### 4.1 两种构建模式（脚本自动选）

| 模式 | 触发条件 | 服务器上做什么 | 耗时 |
|---|---|---|---|
| **免编译**（推荐） | 存在 `deploy/artifacts/server` + `frontend/dist` | 只 COPY 预编译产物，拉 alpine/nginx 镜像 | 1–2 分钟 |
| 全量编译 | 上面文件缺失，或 `--full` | 拉 golang/node 镜像，编译 Go + pnpm build | 5–15 分钟 |

本机生成预编译产物（Windows Git Bash 执行，只需一次，改代码后重做）：

```bash
cd /d/life-mall
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" \
  -o deploy/artifacts/server ./cmd/server
cd frontend && pnpm build
```

### 4.2 执行部署

```bash
cd /opt/life-mall/deploy/docker-compose
sudo bash deploy.sh          # 自动判断模式
# sudo bash deploy.sh --fast # 强制免编译
# sudo bash deploy.sh --full # 强制在服务器上编译
```

脚本会自动完成：

1. 内存 < 4G 时创建 2G swap；
2. 未装 Docker 则用阿里云镜像源安装 Docker Engine + Compose 插件；
3. 配置 Docker Hub 加速（国内服务器必需，否则 `mysql:8.0` 可能拉取超时）；
4. 首次运行生成 `.env.prod`，MySQL / Redis / RabbitMQ 密码与 `ADMIN_API_KEY` 全部随机生成；
5. `docker compose up -d --build` 拉起全栈；
6. 轮询 `/healthz`，就绪后打印访问地址与管理密钥。

首次构建要下载 Go / Node 依赖，**5–15 分钟**属正常。结束时会打印：

```
[deploy] 部署成功！
  访问地址：http://47.x.x.x
  管理密钥：xxxxxxxx
```

### 手动部署（想自己控制时）

```bash
cd /opt/life-mall/deploy/docker-compose
cp .env.prod.example .env.prod
vim .env.prod            # 改三个密码 + ADMIN_API_KEY，STORAGE_DRIVER 保持 local
docker compose -f docker-compose.prod.yml --env-file .env.prod up -d --build
```

---

## 5. 验收清单

浏览器打开 `http://<公网IP>`，依次确认：

- [ ] 首页商户列表正常渲染，图片能显示（历史图片由 Nginx 静态托管）
- [ ] 点「访客体验登录」能一键进入，无需短信
- [ ] 关注动态有内容（种子达人历史笔记回填）
- [ ] 发布一条探店笔记 + 上传图片 → 刷新后图片仍在（验证本地卷存储 + `/imgs/` 回源）
- [ ] 优惠券秒杀下单成功，且同一用户第二次提示已抢过（一人一单）
- [ ] 签到、附近商户（LBS）功能正常
- [ ] 刷新深层路由（如 `/shops/1`）不出现 404（SPA history 兜底生效）
- [ ] `http://<IP>/swagger/index.html` 返回 404（生产环境已关闭文档，符合预期）

服务器上自检：

```bash
cd /opt/life-mall/deploy/docker-compose
docker compose -f docker-compose.prod.yml --env-file .env.prod ps   # 5 个服务都应为 healthy/running
curl -I http://127.0.0.1/healthz                                    # 200 ok
```

---

## 6. 日常运维

```bash
cd /opt/life-mall/deploy/docker-compose
DC="docker compose -f docker-compose.prod.yml --env-file .env.prod"

$DC ps                        # 状态
$DC logs -f backend           # 后端日志
$DC logs --tail=100 nginx     # Nginx 日志
$DC restart backend           # 重启单个服务
$DC down                      # 停止（保留数据卷）
$DC up -d --build             # 更新代码后重建
```

**更新代码：**

```bash
cd /opt/life-mall && git pull
cd deploy/docker-compose && docker compose -f docker-compose.prod.yml --env-file .env.prod up -d --build
```

**备份数据（建议加个定时任务）：**

```bash
docker exec lifemall-mysql sh -c 'exec mysqldump -uroot -p"$MYSQL_ROOT_PASSWORD" life_mall' \
  | gzip > /opt/backup/life_mall_$(date +%F).sql.gz
```

**数据持久化位置**（`docker compose down` 不会丢，`down -v` 才会删）：

- `mysql_data` — 业务数据
- `redis_data` — AOF
- `rabbitmq_data` — 队列
- `backend_imgs` — 用户上传的图片
- `backend_logs` — 服务日志

---

## 7. 后续升级路径

### 7.1 加域名 + HTTPS

1. 域名解析 A 记录到 ECS 公网 IP；
2. **大陆 ECS 必须完成 ICP 备案**，否则 80/443 会被拦截（备案周期约 7–20 天，建议尽早提交）；
3. 阿里云控制台申请免费 DV 证书，下载 Nginx 版；
4. 把证书放到 `deploy/docker-compose/certs/`（`fullchain.pem` / `privkey.pem`）；
5. 在 `nginx.prod.conf` 末尾取消 443 server 块注释，填 `server_name`；
6. `docker-compose.prod.yml` 的 nginx 增加 `- "443:443"` 端口与 `./certs:/etc/nginx/certs:ro` 挂载；
7. 安全组放行 443。

### 7.2 切换到阿里云 OSS 存图

不用改代码，只改配置：

1. 控制台创建 Bucket（权限「公共读」，与 ECS 同地域）；
2. 创建 RAM 子账号，只授予该 Bucket 的 `oss:PutObject/GetObject/DeleteObject`，拿到 AccessKey；
3. 编辑 `.env.prod`：

```ini
STORAGE_DRIVER=oss
OSS_ENDPOINT=oss-cn-hangzhou.aliyuncs.com
OSS_BUCKET=your-bucket
OSS_ACCESS_KEY_ID=xxx
OSS_ACCESS_KEY_SECRET=xxx
OSS_BASE_URL=          # 有 CDN 域名时填 https://img.example.com
```

4. `docker compose ... up -d backend` 重启后端即可生效；
5. 历史图片迁移：把 `storage/imgs/` 传到 OSS 的 `life-mall/imgs/`，并在 `frontend/.env.production` 设置 `VITE_LEGACY_ASSET_BASE_URL=https://<bucket>.<endpoint>/life-mall` 后重新构建前端。

---

## 8. 常见问题排查

| 现象 | 原因 | 处理 |
|---|---|---|
| 浏览器打不开，`curl 127.0.0.1` 正常 | 安全组没放行 80 | 按第 2 节加规则 |
| 构建卡在 `go mod download` / `pnpm install` | 服务器访问外网慢 | 已内置 goproxy.cn；前端可换 `npm config set registry https://registry.npmmirror.com` |
| 拉取 `mysql:8.0` 超时 | Docker Hub 被限速 | 确认 `/etc/docker/daemon.json` 有 registry-mirrors，重启 docker |
| `lifemall-mysql` 反复重启 | 内存不足被 OOM | 升配到 4G，或确认 swap 已生效（`free -h`） |
| 页面打开但接口全 404 | Nginx 未反代到 backend | `docker compose logs nginx` 看 upstream 是否解析失败 |
| 上传图片后 404 | `/imgs/` 未回源后端 | 确认 `nginx.prod.conf` 里 `try_files ... @imgs_backend` 存在 |
| 管理接口返回 403 | 未带 `X-Admin-Key` 或密钥为空 | 从 `.env.prod` 取 `ADMIN_API_KEY`，请求头加上 |
| 改了密码但登录失败 | MySQL 密码只在首次初始化生效 | 需 `docker compose down -v` 清卷重建（会丢数据，先备份） |
| 磁盘写满 | 日志/镜像堆积 | `docker system prune -a`；日志已有 50m×3 轮转 |

查看某个服务为什么起不来：

```bash
docker compose -f docker-compose.prod.yml --env-file .env.prod logs --tail=200 backend
docker compose -f docker-compose.prod.yml --env-file .env.prod ps -a
```
