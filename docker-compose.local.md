# Chatlet 本地 Compose 开发说明

生产服务器使用仓库中的 `docker-compose.yml`，直接拉取 GHCR 最新镜像，不执行本地构建。

本地开发需要从源码构建时，可以在项目根目录创建临时 Compose 配置：

```yaml
services:
  chatlet:
    build: .
    container_name: chatlet-local
    restart: unless-stopped
    ports:
      - "8080:8080"
    volumes:
      - ./data-local:/app/data
```

保存为 `docker-compose.local.yml` 后运行：

```bash
docker compose -f docker-compose.local.yml up --build
```

停止本地服务：

```bash
docker compose -f docker-compose.local.yml down
```

本地数据位于 `./data-local`，与生产部署使用的 `./data` 分开保存。

## 用户端测试页面

启动服务并在管理后台创建站点后，复制站点 Token，打开：

```text
http://localhost:8080/w/demo?site_token=你的站点Token
```

这个页面不需要用户登录。访客端会通过浏览器本地存储保存匿名会话 Token，客服回复后刷新或等待轮询即可看到消息。
