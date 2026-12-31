# Chatlet

Chatlet 是一个基于 Go + SQLite 的轻量级、自托管在线客服系统。当前只实现 V1，支持多站点挂件、客服后台、访客会话、SMTP 邮件通知和 Docker 部署。

详细架构、数据库、API 和功能设计请查看 [docs/DESIGN.md](docs/DESIGN.md)。

Cloudflare 域名、Nginx、HTTPS 证书和无源码挂载挂件的完整命令请查看 [docs/DEPLOY_CLOUDFLARE.md](docs/DEPLOY_CLOUDFLARE.md)。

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

### 裸机部署

每次推送到 `main` 分支都会并行构建裸机安装包，并更新 GitHub Releases 中的 `Chatlet main latest` 预发布版本。当前提供以下平台包：Linux amd64、Linux arm64、macOS amd64、macOS arm64、Windows amd64 和 Windows arm64。

下载对应压缩包后，解压并直接运行其中的 `chatlet` 或 `chatlet.exe`。程序默认监听 `:8080`，数据写入当前目录的 `data/chat.db`。可以通过 `CHATLET_ADDR` 和 `CHATLET_DATA_DIR` 修改监听地址与数据目录。首次启动后使用下面的命令查询后台地址和构建信息：

```bash
./chatlet info
```

## 2. 如何查询后台地址

```bash
docker compose exec chatlet /app/chatlet info
```

`info` 是只读诊断命令，不会启动第二个 HTTP 服务。它会输出后台地址、管理员用户名、初始化状态、镜像标识、构建 commit 的完整值和短 ID、构建时间、运行平台、监听地址、数据目录、数据库文件、SMTP 配置状态以及站点、会话和消息数量。

也可以从启动日志中查找：

```bash
docker compose logs chatlet
```

管理后台支持独立路由：

```text
http://localhost:8080/manager-xxxx/inbox
http://localhost:8080/manager-xxxx/sites
http://localhost:8080/manager-xxxx/settings
http://localhost:8080/manager-xxxx/database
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

### V1 功能清单

- [x] Go + SQLite 单体服务
- [x] Docker 镜像和 Docker Compose 部署
- [x] GitHub Actions 自动构建并推送 GHCR 镜像
- [x] 动态管理入口
- [x] 首次管理员初始化
- [x] 管理员登录、退出和会话 Cookie
- [x] 登录页 go-captcha 行为验证码，可在系统设置的安全设置中开关
- [x] 管理员信息查询命令
- [x] 管理员密码重置命令
- [x] 管理后台独立路由 `/inbox`、`/sites`、`/settings`、`/database`
- [x] 数据库管理，查看表结构和按主键倒序分页查看数据
- [x] 数据库字段备注说明
- [x] 站点创建、查询和删除
- [x] 访客端 Shadow DOM 挂件
- [x] 访客匿名 Token 会话
- [x] 访客发送消息和拉取回复，提问时强制填写邮箱并保存到会话
- [x] 客服查看会话和发送回复
- [x] 会话关闭接口
- [x] 用户端测试页面 `/w/demo`
- [x] SMTP 测试邮件
- [x] 管理员新消息邮件提醒
- [x] 访客客服回复邮件提醒
- [x] 挂件资源版本参数和缓存控制
- [x] 本地开发 Compose 说明
- [ ] 完整的邮件防抖队列和可靠重试机制
- [ ] Origin 白名单校验和公开接口限流
- [ ] 管理后台完整 PWA 安装体验
- [ ] 会话重新打开的后台操作界面
- [ ] 图片、文件和截图消息
- [ ] Telegram、飞书、Bark、ntfy 等扩展通知渠道
- [ ] Tauri、Capacitor 或原生移动端
