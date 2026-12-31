# Cloudflare 部署

下面的命令适用于 Ubuntu 22.04/24.04。示例域名按当前规划使用 `support1.chongplus.plus`，业务网站是 `chat1.chongplus.plus`。

## 1. Cloudflare DNS

在 Cloudflare 的 `chongplus.plus` 域名中添加一条 DNS 记录：

| 类型 | 名称 | 内容 | 代理状态 |
| --- | --- | --- | --- |
| A | `support1` | 服务器公网 IPv4 | 已代理，橙色云朵 |

先完成 DNS 记录，再执行下面的服务器命令。服务器安全组和防火墙需要放行 TCP 80、443。

## 2. 安装 Docker、Nginx 和证书工具

SSH 登录服务器后逐条执行：

```bash
sudo apt-get update
sudo apt-get install -y ca-certificates curl git nginx certbot python3-certbot-nginx
curl -fsSL https://get.docker.com | sudo sh
sudo apt-get install -y docker-compose-plugin
sudo systemctl enable --now docker
sudo systemctl enable --now nginx
```

如果服务器启用了 UFW，再执行：

```bash
sudo ufw allow 80/tcp
sudo ufw allow 443/tcp
sudo ufw reload
```

## 3. 拉取并启动 Chatlet

生产环境不在服务器构建镜像，直接拉取 GitHub Container Registry 的最新镜像：

```bash
sudo mkdir -p /opt/chatlet
sudo chown -R "$USER":"$USER" /opt/chatlet
git clone https://github.com/Rodert/Chatlet.git /opt/chatlet
cd /opt/chatlet
sudo docker compose pull
sudo docker compose up -d
sudo docker compose ps
```

## 4. 配置 Nginx 反向代理

下面的命令会直接创建 Nginx 配置文件，不需要手动打开编辑器：

```bash
sudo tee /etc/nginx/sites-available/chatlet.conf >/dev/null <<'NGINX'
server {
    listen 80;
    listen [::]:80;
    server_name support1.chongplus.plus;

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
sudo ln -sfn /etc/nginx/sites-available/chatlet.conf /etc/nginx/sites-enabled/chatlet.conf
sudo rm -f /etc/nginx/sites-enabled/default
sudo nginx -t
sudo systemctl reload nginx
```

## 5. 申请并自动配置 HTTPS 证书

Cloudflare DNS 记录生效后执行：

```bash
sudo certbot --nginx -d support1.chongplus.plus --non-interactive --agree-tos --register-unsafely-without-email --redirect
```

检查自动续期：

```bash
sudo systemctl enable --now certbot.timer
sudo certbot renew --dry-run
```

## 6. Cloudflare SSL/TLS

在 Cloudflare 控制台打开 `SSL/TLS`，加密模式选择 `Full (strict)`。

## 7. 查询后台地址和管理员信息

在服务器执行：

```bash
cd /opt/chatlet
sudo docker compose exec chatlet /app/chatlet info
```

命令输出的 `manager-xxxxxxxx` 是后台安全入口。实际后台地址按下面格式拼接：

```text
https://support1.chongplus.plus/manager-xxxxxxxx
```

忘记密码时执行：

```bash
cd /opt/chatlet
CHATLET_ADMIN_PASSWORD='请替换成新的八位以上密码' sudo docker compose exec -e CHATLET_ADMIN_PASSWORD chatlet /app/chatlet reset-admin --password
```

## 8. 创建站点并获取挂件代码

打开后台的站点管理页面：

```text
https://support1.chongplus.plus/manager-xxxxxxxx/sites
```

创建站点时填入 `chat1.chongplus.plus`，保存后复制页面生成的挂件代码。用户端测试页面如下：

```text
https://support1.chongplus.plus/w/demo?site_token=你的站点Token
```

## 9. 不改业务网站源码，通过 Cloudflare 挂载挂件

在 `chat1.chongplus.plus` 的 Cloudflare 控制台打开 `Zaraz`，新建自定义 HTML 或自定义脚本工具，粘贴下面脚本并替换站点 Token，触发条件选择所有页面的 Pageview，保存并发布：

```html
<script
  src="https://support1.chongplus.plus/w/widget.js?v=1"
  data-site-token="你的站点Token">
</script>
```

## 10. 更新 Chatlet

每次推送到 `main` 后，服务器逐条执行：

```bash
cd /opt/chatlet
git pull origin main
sudo docker compose pull
sudo docker compose up -d
sudo docker image prune -f
```

检查状态：

```bash
cd /opt/chatlet
sudo docker compose ps
sudo docker compose logs --tail=100 chatlet
sudo docker compose exec chatlet /app/chatlet info
```
