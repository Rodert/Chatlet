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
