# ===== LifeMall 前端生产镜像（Vite 构建 + Nginx 静态托管） =====
FROM node:22-alpine AS builder

WORKDIR /app

# 锁定与本地一致的 pnpm 版本（pnpm-lock.yaml 为 lockfileVersion 9.0，由 pnpm 10 生成）
# 注意：不要随意升到 pnpm 11，锁文件格式不一致会导致 --frozen-lockfile 直接失败
RUN npm install -g pnpm@10.25.0 \
    && npm config set registry https://registry.npmmirror.com \
    && pnpm config set registry https://registry.npmmirror.com

COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
RUN pnpm install --frozen-lockfile

COPY . .
RUN pnpm build

# ===== 运行阶段：仅提供静态文件，反向代理配置由 docker-compose 挂载 nginx.prod.conf =====
FROM nginx:1.27-alpine

COPY --from=builder /app/dist /usr/share/nginx/html/dist

EXPOSE 80
