#!/usr/bin/env bash
# ============================================================
# LifeMall 阿里云 ECS 一键部署脚本（Ubuntu / Debian / Alibaba Cloud Linux / CentOS）
#
# 用法（在服务器上，deploy/docker-compose 目录内）：
#   bash deploy.sh          # 自动选择：有预编译产物则免编译（快），否则全量编译
#   bash deploy.sh --fast   # 强制免编译（需 deploy/artifacts/server + frontend/dist）
#   bash deploy.sh --full   # 强制在服务器上全量编译 Go + 前端
#
# 脚本会依次完成：
#   1. 检查系统与内存，低内存机器自动创建 2G swap
#   2. 未安装 Docker 时自动安装 Docker Engine + Compose 插件（阿里云镜像加速）
#   3. 首次运行自动生成 .env.prod（随机强密码 + 随机 ADMIN_API_KEY）
#   4. 构建镜像并启动全栈（mysql / redis / rabbitmq / backend / nginx）
#   5. 等待健康检查并输出访问地址
#
# 重复执行是安全的：已存在的 .env.prod 不会被覆盖，仅做重建与滚动更新。
# ============================================================
set -euo pipefail

cd "$(dirname "$0")"

GREEN='\033[32m'; YELLOW='\033[33m'; RED='\033[31m'; NC='\033[0m'
log()  { echo -e "${GREEN}[deploy]${NC} $*"; }
warn() { echo -e "${YELLOW}[warn]${NC} $*"; }
die()  { echo -e "${RED}[error]${NC} $*" >&2; exit 1; }

# ---------- 0. 前置检查 ----------
[ "$(id -u)" -eq 0 ] || die "请使用 root 执行，或执行 sudo bash deploy.sh"
[ -f docker-compose.prod.yml ] || die "未找到 docker-compose.prod.yml，请在 deploy/docker-compose 目录内执行"
[ -f life_mall.sql ] || die "未找到 life_mall.sql（数据库初始化脚本），无法启动 MySQL"

# ---------- 1. 部署模式：优先使用本地预编译产物（免编译，快且不吃 CPU） ----------
MODE="auto"
for arg in "$@"; do
  case "$arg" in
    --full) MODE="full" ;;
    --fast) MODE="fast" ;;
  esac
done
if [ "$MODE" = "auto" ]; then
  if [ -f ../artifacts/server ] && [ -d ../../frontend/dist ]; then MODE="fast"; else MODE="full"; fi
fi
if [ "$MODE" = "fast" ] && { [ ! -f ../artifacts/server ] || [ ! -d ../../frontend/dist ]; }; then
  warn "未找到预编译产物（deploy/artifacts/server 或 frontend/dist），回退到全量编译"
  MODE="full"
fi
if [ "$MODE" = "fast" ]; then
  export BACKEND_DOCKERFILE=Dockerfile.runtime
  export FRONTEND_DOCKERFILE=Dockerfile.runtime
  log "部署模式：免编译（使用预编译二进制 + 已构建 dist，构建约 1-2 分钟）"
else
  export BACKEND_DOCKERFILE=Dockerfile
  export FRONTEND_DOCKERFILE=Dockerfile
  log "部署模式：全量编译（在服务器上编译 Go + 前端，约 5-15 分钟）"
fi

# ---------- 2. swap ----------
mem_mb=$(awk '/MemTotal/ {printf "%d", $2/1024}' /proc/meminfo)
log "检测到内存：${mem_mb} MB"
if [ "$mem_mb" -lt 3800 ] && [ ! -f /swapfile ]; then
  warn "内存小于 4G，创建 2G swap 防止 MySQL / RabbitMQ 被 OOM Killer 杀掉"
  fallocate -l 2G /swapfile || dd if=/dev/zero of=/swapfile bs=1M count=2048
  chmod 600 /swapfile
  mkswap /swapfile >/dev/null
  swapon /swapfile
  grep -q '^/swapfile' /etc/fstab || echo '/swapfile none swap sw 0 0' >> /etc/fstab
  log "swap 已启用"
fi

# ---------- 3. Docker ----------
if ! command -v docker >/dev/null 2>&1; then
  log "未检测到 Docker，开始安装（使用阿里云镜像源，约 1-3 分钟）"
  if command -v apt-get >/dev/null 2>&1; then
    apt-get update -y
    apt-get install -y ca-certificates curl gnupg
    curl -fsSL https://get.docker.com | bash -s docker --mirror Aliyun
  elif command -v dnf >/dev/null 2>&1 || command -v yum >/dev/null 2>&1; then
    curl -fsSL https://get.docker.com | bash -s docker --mirror Aliyun
  else
    die "不支持的系统，请手动安装 Docker 后重试"
  fi
  systemctl enable --now docker
else
  log "Docker 已安装：$(docker --version)"
fi

# Compose 插件（docker compose v2）
if ! docker compose version >/dev/null 2>&1; then
  log "安装 docker compose 插件"
  if command -v apt-get >/dev/null 2>&1; then
    apt-get install -y docker-compose-plugin || true
  else
    dnf install -y docker-compose-plugin 2>/dev/null || yum install -y docker-compose-plugin || true
  fi
  docker compose version >/dev/null 2>&1 || die "docker compose 插件安装失败，请手动安装 docker-compose-plugin"
fi

# Docker Hub 拉取加速（国内服务器必备，否则 mysql/redis 镜像可能拉取超时）
mkdir -p /etc/docker
if [ ! -f /etc/docker/daemon.json ]; then
  log "配置 Docker 镜像加速"
  cat > /etc/docker/daemon.json <<'JSON'
{
  "registry-mirrors": [
    "https://docker.m.daocloud.io",
    "https://dockerproxy.com",
    "https://mirror.ccs.tencentyun.com"
  ],
  "log-driver": "json-file",
  "log-opts": { "max-size": "50m", "max-file": "3" }
}
JSON
  systemctl restart docker
  sleep 3
fi

# ---------- 4. .env.prod ----------
if [ ! -f .env.prod ]; then
  log "首次部署：生成 .env.prod（随机强密码）"
  rand() { head -c 24 /dev/urandom | base64 | tr -dc 'A-Za-z0-9' | head -c 24; }
  MYSQL_ROOT_PASSWORD=$(rand)
  REDIS_PASSWORD=$(rand)
  RABBITMQ_DEFAULT_PASS=$(rand)
  ADMIN_API_KEY=$(rand)
  JWT_SECRET=$(head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n')
  cat > .env.prod <<EOF
# 由 deploy.sh 自动生成于 $(date '+%Y-%m-%d %H:%M:%S')
# 请妥善备份本文件；修改密码后需 docker compose down -v 重建数据卷才会生效
MYSQL_ROOT_PASSWORD=${MYSQL_ROOT_PASSWORD}
REDIS_PASSWORD=${REDIS_PASSWORD}
RABBITMQ_DEFAULT_USER=lifemall
RABBITMQ_DEFAULT_PASS=${RABBITMQ_DEFAULT_PASS}

# 图片存储：local=服务器本地卷（无需 OSS）；后续接入 OSS 改为 oss 并填写下方 4 项
STORAGE_DRIVER=local
OSS_ENDPOINT=
OSS_BUCKET=
OSS_ACCESS_KEY_ID=
OSS_ACCESS_KEY_SECRET=
OSS_BASE_URL=

# 管理接口密钥：调用 PUT /shop、POST /voucher 等接口需带请求头 X-Admin-Key
ADMIN_API_KEY=${ADMIN_API_KEY}

# JWT 登录签名，所有后端实例共用；固定有效期
JWT_SECRET=${JWT_SECRET}
JWT_ACCESS_TTL=30m
JWT_REFRESH_TTL=168h
# 当前脚本默认启动 HTTP 演示，接入 HTTPS 后必须改为 true
JWT_COOKIE_SECURE=false

# 同源 Nginx 反代，CORS 可留空
CORS_ALLOWED_ORIGINS=

# 镜像构建方式（由 deploy.sh 自动维护）
BACKEND_DOCKERFILE=${BACKEND_DOCKERFILE}
FRONTEND_DOCKERFILE=${FRONTEND_DOCKERFILE}
EOF
  chmod 600 .env.prod
  log ".env.prod 已生成（管理密钥见文件内 ADMIN_API_KEY）"
else
  log ".env.prod 已存在，跳过生成"
fi

# 升级已有部署：只在 JWT_SECRET 缺失或为空时生成，不覆盖已有签名密钥。
if ! grep -Eq '^JWT_SECRET=.+$' .env.prod; then
  jwt_signing_secret=$(head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n')
  if grep -q '^JWT_SECRET=' .env.prod; then
    sed -i "s|^JWT_SECRET=.*|JWT_SECRET=${jwt_signing_secret}|" .env.prod
  else
    printf '\nJWT_SECRET=%s\n' "$jwt_signing_secret" >> .env.prod
  fi
  chmod 600 .env.prod
  log "已为 JWT 鉴权生成签名密钥（旧 UUID 登录凭证需重新登录）"
fi

# 同步构建方式到 .env.prod，保证手动执行 docker compose 时行为一致
if grep -q '^BACKEND_DOCKERFILE=' .env.prod; then
  sed -i "s|^BACKEND_DOCKERFILE=.*|BACKEND_DOCKERFILE=${BACKEND_DOCKERFILE}|" .env.prod
  sed -i "s|^FRONTEND_DOCKERFILE=.*|FRONTEND_DOCKERFILE=${FRONTEND_DOCKERFILE}|" .env.prod
else
  printf '\nBACKEND_DOCKERFILE=%s\nFRONTEND_DOCKERFILE=%s\n' \
    "$BACKEND_DOCKERFILE" "$FRONTEND_DOCKERFILE" >> .env.prod
fi

# ---------- 5. 构建与启动 ----------
log "开始构建镜像并启动（免编译约 1-2 分钟；全量编译约 5-15 分钟）"
docker compose -f docker-compose.prod.yml --env-file .env.prod up -d --build

# ---------- 6. 健康检查 ----------
log "等待服务就绪（MySQL 首次导入 life_mall.sql 需要 30-60 秒）..."
ok=0
for i in $(seq 1 60); do
  # Nginx 就绪 + 后端真实接口（会查 MySQL，能验证整条链路）
  if curl -fsS -m 3 http://127.0.0.1/healthz >/dev/null 2>&1 \
     && curl -fsS -m 5 http://127.0.0.1/api/shop-type/list 2>/dev/null | grep -q '"success":true'; then
    ok=1; break
  fi
  sleep 5
done

echo
docker compose -f docker-compose.prod.yml --env-file .env.prod ps
echo

if [ "$ok" -eq 1 ]; then
  ip=$(curl -fsS -m 3 https://ipinfo.io/ip 2>/dev/null || echo "服务器公网IP")
  log "部署成功！"
  echo -e "  访问地址：${GREEN}http://${ip}${NC}"
  echo -e "  管理密钥：$(grep '^ADMIN_API_KEY=' .env.prod | cut -d= -f2)"
  echo
  echo "  提示：若浏览器打不开，请检查阿里云安全组是否放行 80 端口。"
else
  warn "健康检查未通过，请查看日志："
  echo "  docker compose -f docker-compose.prod.yml logs --tail=100 nginx backend"
  echo "  docker compose -f docker-compose.prod.yml ps"
fi
