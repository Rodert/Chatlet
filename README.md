# Chatlet

Chatlet 是一个基于 Go + SQLite 的轻量级、自托管在线客服系统。当前只实现 V1，支持多站点挂件、客服后台、访客会话、SMTP 邮件通知和 Docker 部署。

详细架构、数据库、API 和功能设计请查看 [docs/DESIGN.md](docs/DESIGN.md)。

Cloudflare 域名、Nginx、HTTPS 证书和无源码挂载挂件的完整命令请查看 [docs/DEPLOY_CLOUDFLARE.md](docs/DEPLOY_CLOUDFLARE.md)。

## 给 AI Agent 和小白用户的快速搭建说明

把下面的说明复制给 AI Agent，它应当在 Ubuntu 22.04/24.04 服务器上完成 Chatlet 的 Docker 部署，并在每一步失败时停止并显示错误：

```text
请部署 Chatlet。使用生产 Docker 部署，不要在服务器本地构建镜像。安装 Docker 和 Docker Compose，克隆 https://github.com/Rodert/Chatlet.git 到 /opt/chatlet，执行 docker compose pull 和 docker compose up -d。部署完成后执行 docker compose exec chatlet /app/chatlet info，输出后台地址、管理员用户名和运行状态。保留 /opt/chatlet/data 目录，后续更新使用 git pull origin main、docker compose pull、docker compose up -d。不要删除 data 目录。
```

小白用户可以直接复制下面这一条命令完成 Docker 首次部署：

```bash
sudo mkdir -p /opt/chatlet && sudo chown -R "$USER":"$USER" /opt/chatlet && git clone https://github.com/Rodert/Chatlet.git /opt/chatlet && cd /opt/chatlet && sudo docker compose pull && sudo docker compose up -d && sudo docker compose exec chatlet /app/chatlet info
```

Chatlet 提供两种部署方式：

- Docker 部署适合生产服务器，直接拉取 GHCR 镜像。
- 裸机部署适合不使用 Docker 的服务器，下载 GitHub Release 中对应系统和架构的安装包。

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

每次推送到 `main` 分支都会并行构建裸机安装包，并创建一个独立的 GitHub Release。每个 Release 使用对应 commit 的短 ID 标识，不会覆盖之前的构建。当前提供以下平台包：Linux amd64、Linux arm64、macOS amd64、macOS arm64、Windows amd64 和 Windows arm64。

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

## 5. Cloudflare 域名部署

下面的命令适用于 Ubuntu 22.04/24.04。示例使用 `support.example.com` 作为 Chatlet 后台域名。部署时请把命令中的示例域名替换成你的域名，业务网站不需要修改源码。

先在 Cloudflare DNS 中添加一条 A 记录，将 `support.example.com` 指向服务器公网 IP，并打开橙色云朵。服务器安全组需要放行 TCP 80、443。

### 安装 Docker、Nginx 和证书工具

```bash
sudo apt-get update
sudo apt-get install -y ca-certificates curl git nginx certbot python3-certbot-nginx
curl -fsSL https://get.docker.com | sudo sh
sudo apt-get install -y docker-compose-plugin
sudo systemctl enable --now docker
sudo systemctl enable --now nginx
sudo ufw allow 80/tcp
sudo ufw allow 443/tcp
sudo ufw reload
```

### 拉取并启动 Chatlet

```bash
sudo mkdir -p /opt/chatlet
sudo chown -R "$USER":"$USER" /opt/chatlet
git clone https://github.com/Rodert/Chatlet.git /opt/chatlet
cd /opt/chatlet
sudo docker compose pull
sudo docker compose up -d
sudo docker compose ps
```

### 创建 Nginx 反向代理

```bash
sudo tee /etc/nginx/conf.d/chatlet.conf >/dev/null <<'NGINX'
server {
    listen 80;
    listen [::]:80;
    server_name support.example.com;

    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
    }
}
NGINX
sudo nginx -t
sudo systemctl reload nginx
```

### 申请 HTTPS 证书

```bash
sudo certbot --nginx -d support.example.com --non-interactive --agree-tos --register-unsafely-without-email --redirect
```

```bash
sudo systemctl enable --now certbot.timer
sudo certbot renew --dry-run
```

然后在 Cloudflare 控制台的 `SSL/TLS` 中选择 `Full (strict)`。

### 查询后台地址

```bash
cd /opt/chatlet
sudo docker compose exec chatlet /app/chatlet info
```

`info` 输出中的 `manager-xxxxxxxx` 是后台安全入口，完整地址为：

```text
https://support.example.com/manager-xxxxxxxx
```

### 重置管理员密码

```bash
cd /opt/chatlet
CHATLET_ADMIN_PASSWORD='请替换成新的八位以上密码' sudo docker compose exec -e CHATLET_ADMIN_PASSWORD chatlet /app/chatlet reset-admin --password
```

### 不修改业务网站源码挂载挂件

在 Cloudflare 控制台选择业务网站，打开 `Zaraz`，添加自定义 HTML 或脚本工具，触发条件选择所有页面的 Pageview，然后发布下面的脚本。`site_token` 从 Chatlet 后台的站点管理页面复制：

```html
<script
  src="https://support.example.com/w/widget.js?v=1"
  data-site-token="你的站点Token">
</script>
```

用户端测试页面：

```text
https://support.example.com/w/demo?site_token=你的站点Token
```

### 更新部署

```bash
cd /opt/chatlet
git pull origin main
sudo docker compose pull
sudo docker compose up -d
sudo docker image prune -f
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
- [x] 访客留言板提供中英文提示，每次发送消息前完成滑块验证码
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
