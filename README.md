# Chatlet

Chatlet 是一个基于 Go + SQLite 的轻量级、自托管在线客服系统。当前只实现 V1，支持多站点挂件、客服后台、访客会话、SMTP 邮件通知和 Docker 部署。

详细架构、数据库、API 和功能设计请查看 [docs/DESIGN.md](docs/DESIGN.md)。

## 1. 部署方式

生产环境直接拉取 GHCR 最新镜像，不在服务器本地构建：

```bash
git clone git@github.com:Rodert/Chatlet.git
cd Chatlet
docker compose pull
docker compose up -d
docker compose logs -f chatlet
```

更新已有部署：

```bash
git pull origin main
docker compose pull
docker compose up -d
```

数据保存在 `./data` 目录。生产 Compose 使用 `ghcr.io/rodert/chatlet:latest`。

本地源码开发请查看 [docker-compose.local.md](docker-compose.local.md)。

## 2. 如何查询后台地址

```bash
docker compose exec chatlet /app/chatlet info
```

也可以从启动日志中查找：

```bash
docker compose logs chatlet
```

管理后台支持独立路由：

```text
http://localhost:8080/manager-xxxx/inbox
http://localhost:8080/manager-xxxx/sites
http://localhost:8080/manager-xxxx/settings
```

## 3. 查询用户名和密码

查询管理员用户名：

```bash
docker compose exec chatlet /app/chatlet info
```

系统只保存管理员密码的 bcrypt 哈希，不能查询明文密码。`info` 命令会明确提示这一点。

## 4. 忘记密码如何修改

通过环境变量传入新密码并执行重置：

```bash
CHATLET_ADMIN_PASSWORD='新的管理员密码' \
docker compose exec -e CHATLET_ADMIN_PASSWORD chatlet /app/chatlet reset-admin --password
```

密码至少 8 位。这个命令不会改变后台地址。

如果需要重新生成后台地址：

```bash
docker compose exec chatlet /app/chatlet reset-admin --regen-path
```

## V1 范围

当前只开发 V1。V2、V3 已延期，暂不开发。
