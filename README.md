# Chatlet

## 项目说明

Chatlet 是一个极简、自托管的在线客服系统，面向个人开发者、独立站和小型业务站点。

当前版本只实现 V1，使用 Go、SQLite、内嵌管理后台和访客端挂件，支持一套后台管理多个业务站点。V2、V3 已延期，暂不开发。

V1 已包含动态管理入口、首次管理员初始化、Cookie 登录鉴权、访客匿名会话、客服回复、会话状态管理、SMTP 邮件通知、Shadow DOM 挂件、Docker 部署和 SQLite 持久化。

## 部署文档

### 1. Docker Compose 部署

```bash
git clone git@github.com:Rodert/Chatlet.git
cd Chatlet
docker compose pull
docker compose up -d
docker compose logs -f chatlet
```

服务默认监听 `8080` 端口，数据保存在当前目录的 `data/chat.db`。首次启动日志会打印随机管理入口，例如 `/manager-k8x2p9q4`。

### 2. 首次初始化

打开日志中打印的管理地址，设置管理员用户名和密码。初始化完成后，初始化接口会永久关闭。

查看当前管理入口：

```bash
docker compose exec chatlet /app/chatlet info
```

重新生成管理入口：

```bash
docker compose exec chatlet /app/chatlet reset-admin --regen-path
```

### 3. 访客挂件接入

在业务站点 HTML 中加入以下代码，把 `site_token` 替换成管理后台创建的站点 Token：

```html
<script
  src="https://chat.example.com/w/widget.js"
  data-site-token="site_xxx"
  async
></script>
```

管理后台的站点列表会生成对应的挂载代码。挂件默认通过 Chatlet 服务的 `/w` 接口发送和拉取消息。

### 4. SMTP 邮件配置

在管理端设置接口中写入以下配置：

- `smtp.host`
- `smtp.port`
- `smtp.username`
- `smtp.password`
- `smtp.from_email`
- `notify.admin_email_enabled`
- `notify.admin_email_to`
- `notify.visitor_email_enabled`

端口 `587` 使用 STARTTLS，端口 `465` 使用 SMTPS。测试发信接口为 `POST /:admin_path/api/settings/test-email`。

访客新消息和客服回复会按配置的等待窗口合并发送，避免连续短消息产生多封邮件。

### 5. 本地开发

需要 Go 1.22 或更高版本：

```bash
make run
make test
make build
```

默认数据目录是 `./data`，可以通过 `CHATLET_DATA_DIR` 修改。监听地址可以通过 `CHATLET_ADDR` 修改。

### 6. 反向代理和 HTTPS

生产环境建议在 Chatlet 前面配置 Nginx、Caddy 或 Cloudflare Tunnel，并将外部 HTTPS 请求转发到 Chatlet 的 `8080` 端口。管理入口和挂件接口都应使用 HTTPS 暴露。

## 架构与设计参考

## 1. 项目定位与设计原则

市面上主流开源客服系统（如 Chatwoot）普遍架构重、内存占用高（常驻 1.5~2 GB 以上，依赖 PostgreSQL + Redis），对于个人开发者、独立站长或日均仅数条咨询的中小业务站而言运维成本过高。

本项目旨在打造一套**极轻量、零外部依赖、多站点统一接待、无需维护中心推送服务器**的自托管在线客服系统：

* **极致轻量**：Go 单二进制文件 + 内置 SQLite，前端静态资源通过 `//go:embed` 打包进程序内部；程序体积约 15 MB，1 GB 内存 VPS 常驻内存控制在 20~40 MB，无需单独部署 MySQL 或 Redis。
* **无侵入多站点挂载**：一套后台管理多个业务网站，每个站点分配独立 JS 挂载脚本（压缩后 `< 15 KB`），支持直接嵌入 HTML，或通过 Cloudflare Zaraz / Nginx 反代层无侵入注入。
* **绕开原生推送瓶颈**：V1 客服端采用 **Web + PWA** 形态（支持手机一键添加到桌面），通过“可开关的邮件通知 + 可配置的定时拉取”替代昂贵的中心推送中继服务器与长连接维护。
* **默认安全（防扫描）**：首次启动自动生成随机后台安全入口（`manager-<随机串>`），屏蔽常规 `/admin`、`/login` 扫描路径。

---

## 2. 技术栈与整体架构

### 2.1 技术选型

| 模块 | 推荐技术栈 | 说明 |
| --- | --- | --- |
| **后端服务** | Go（Gin / 标准库） + SQLite（开启 WAL 模式） | 单文件交付，内置内存级限流与定时任务，无第三方中间件依赖 |
| **访客端挂件** | 原生 TypeScript + Shadow DOM（Vite / esbuild 打包） | 打包为单个 `widget.js`（`< 15 KB`），Shadow DOM 彻底隔离宿主网站样式，支持深浅色自动适配 |
| **客服端后台** | Vite + React（或 Vue 3）+ Tailwind CSS + `vite-plugin-pwa` | 响应式双栏布局，手机端支持 PWA 安装；后续可直接复用代码通过 Tauri / Capacitor 打包原生端 |
| **部署交付** | Docker + Docker Compose | 一条命令启动，仅需挂载一个 `./data` 目录持久化 SQLite 数据文件 |

### 2.2 系统逻辑架构

```text
[业务站点 A / B / C] ── 加载 widget.js (Shadow DOM 悬浮气泡)
         │
         │ HTTPS (site_token + 匿名 visitor_token)
         ▼
┌──────────────────────────────────────────────────────────┐
│                 Go 单二进制服务 (Docker)                  │
│                                                          │
│  ├── /w/*                  访客公开接口（限流 + Origin校验） │
│  ├── /:admin_path/         动态安全入口（PWA 前端页面）      │
│  ├── /:admin_path/api/*    管理端全量 API（强鉴权 Cookie）  │
│  ├── /:admin_path/manifest.json  动态生成 PWA 配置        │
│  ├── /*                    其余所有路径统一返回 404         │
│  │                                                       │
│  ├── Notification Engine   异步邮件合并 / 防轰炸发信引擎     │
│  └── SQLite (data/chat.db) 配置、站点、会话、消息持久化      │
└──────────────────────────────────────────────────────────┘
         ▲                                    │
         │ 定时轮询 / 手动回复                  │ SMTP / Resend（可选开关）
         │                                    ▼
[客服端：PC 浏览器 / 手机 PWA]       [客服邮箱 & 访客留存邮箱]

```

---

## 3. 核心功能与交互设计

### 3.1 访客端挂件（Widget）

* **零门槛提问**：访客无需注册或登录，点击网页右下角（或左下角）气泡即可直接打字发送消息。
* **非前置留邮箱**：不在发消息前拦截用户。访客发出第一条消息后，聊天窗内自动提示：“客服可能暂时离开，留下邮箱（选填），回复后将第一时间邮件通知您”。
* **多站点独立定制**：不同站点可配置独立的标题、欢迎语、气泡位置、主题色及深浅色模式（`auto` / `light` / `dark`）。
* **跨设备续聊**：访客收到客服回复邮件后，点击邮件中的直达链接（携带 `chat_token`），即可在任意设备无缝衔接原对话。

### 3.2 客服端（PWA 网页后台）

* **统一收件箱**：所有挂载站点的咨询集中展示在一个列表里，每条会话带有明显的**来源站点标签**，防止混淆业务。
* **消息拉取机制（无 WebSocket 负担）**：
* 后台默认采用定时轮询拉取新消息，支持在设置页自定义刷新频率（如 `15s` / `30s` / `60s`）。
* 可选开启“当前对话加速刷新”：当客服正停留在某个活跃会话窗口时，临时缩短轮询间隔（如 `5s`），离开或静默后自动回落至默认频率。


* **通知开关状态化**：
* **开启邮件通知**：客服离线或未打开后台时，有新咨询自动发邮件提醒；邮件内置直达该会话的后台链接。
* **关闭邮件通知**：彻底免打扰，仅在客服主动打开网页/PWA 时按设定频率拉取未读消息。



### 3.3 双向邮件通知与防轰炸策略

为避免访客连续发短句刷屏，或公开接口被恶意利用当作垃圾邮件发信器，通知引擎遵循以下规则：

1. **发给客服（新消息提醒）**：
* 前提：`notify.email_enabled = true` 且客服当前不在线（距上次后台心跳超过阈值）。
* **防抖合并**：收到访客第一条消息后不立刻发信，等待设定窗口（默认 `15 秒`），将这段时间内访客连发的短句合并为一封邮件发送。
* **冷却节流**：同一会话在冷却时间内（默认 `5 分钟`）只触发一次邮件提醒，避免反复轰炸。


2. **发给访客（回复送达提醒）**：
* **严格防刷**：访客填写邮箱时**绝不**触发自动验证信或欢迎信。
* **触发条件**：仅当**客服手动发送回复**、访客已填写邮箱、且访客当前不在线（超过 `30 秒` 未拉取该消息）时才触发发信。
* **合并发送**：客服连续回复多条时，同样经过 `20 秒` 防抖等待后合并为一封邮件发给访客。


3. **通知接口抽象（预留扩展）**：
* 后端将通知层抽象为统一 `Notifier` 接口，V1 内置 **SMTP**（兼容 QQ/163/Gmail/阿里云邮件推送/Resend），后续可无缝扩展 Telegram Bot、飞书 Webhook、Bark、ntfy 等推送插件。



---

## 4. 安全与鉴权设计

### 4.1 动态安全入口（Security Entrance）

* **自动生成**：首次启动若数据库中无入口记录，使用 `crypto/rand` 生成随机入口路径，格式为 `manager-<8~12位随机字符>`（例如 `/manager-k8x2p9q4`），并持久化至 `settings` 表。
* **全路由隔离**：管理端前端页面与管理端所有后端 API（`/:admin_path/api/*`）**必须统一挂载在该随机前缀下**，禁止将任何管理接口暴露在固定路径（如 `/api/admin/*`）。
* **静默伪装**：访问根路径 `/`、`/admin`、`/login` 或任意错误前缀，后端统一直接返回 `404 Not Found`，不做重定向，不暴露服务指纹。

### 4.2 首次启动初始化（用完即焚）

1. Docker Compose 启动后，服务端在终端日志中打印完整的首次初始化地址。
2. 管理员访问该地址，前端调用 `GET /:admin_path/api/status`，检测到 `initialized: false` 后自动展示初始化引导页。
3. 提交管理员账号、密码（`bcrypt` 加盐哈希入库）后，将 `is_initialized` 标记为 `true`。
4. 初始化完成后，初始化接口永久锁死（再次请求直接返回 `404`）。

### 4.3 动态 PWA Manifest

为保证手机端将后台添加到桌面后能正常打开，后端在 `GET /:admin_path/manifest.json` 动态输出 JSON，将 `start_url` 与 `scope` 实时绑定为当前的 `/:admin_path/` 路径。

### 4.4 三层鉴权与防刷底线

* **客服端（强鉴权）**：账密登录成功后签发带签名的 `HttpOnly + Secure + SameSite=Lax` Cookie（有效期 30 天，支持滑动续期）。登录接口配备内存 IP 限流（连续失败 5 次锁定 15 分钟）。
* **访客端（无感匿名凭证）**：访客首次发消息时，后端用 `crypto/rand` 生成 32 字节高熵 `visitor_token`（禁止使用自增 ID 暴露会话），返回前端存于 `localStorage`。后续拉取消息、补充邮箱均需校验该 Token，彻底杜绝遍历越权偷看他人对话。
* **站点级防护（公开接口防刷）**：每个站点绑定独立 `site_token` 与允许域名白名单（校验 `Origin` / CORS）；Go 内存层使用 `golang.org/x/time/rate` 对单 IP 限制新建会话数与每分钟发消息频率。

### 4.5 CLI 运维兜底命令

Go 二进制内置命令行子命令，防止管理员遗忘随机入口或密码：

```bash
# 查看当前后台安全入口地址
docker compose exec chat ./app info

# 重置管理员密码（可选同时重新生成随机入口）
docker compose exec chat ./app reset-admin --regen-path

```

---

## 5. 数据库设计（SQLite）

SQLite 启动时开启 `PRAGMA journal_mode=WAL;` 与 `PRAGMA busy_timeout=5000;` 以保证并发读写稳定。

```sql
-- 1. 系统全局配置表（键值对，支持后台热更新）
CREATE TABLE settings (
    key        TEXT PRIMARY KEY,
    value      TEXT NOT NULL,
    updated_at INTEGER NOT NULL
);

-- 2. 接入站点表（支持多业务平台共用一套后台）
CREATE TABLE sites (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    name            TEXT NOT NULL,              -- 站点名称，如 "主站" / "文档站"
    site_token      TEXT NOT NULL UNIQUE,       -- 挂载 JS 使用的公开标识
    allowed_origins TEXT DEFAULT '*',           -- 允许的域名列表（逗号分隔，用于 CORS 校验）
    welcome_msg     TEXT DEFAULT '您好，请问有什么可以帮您？',
    widget_config   TEXT DEFAULT '{}',          -- JSON: 主题色、位置(left/right)、默认语言等
    created_at      INTEGER NOT NULL
);

-- 3. 会话表
CREATE TABLE conversations (
    id                 INTEGER PRIMARY KEY AUTOINCREMENT,
    site_id            INTEGER NOT NULL,
    visitor_token      TEXT NOT NULL UNIQUE,    -- 32字节随机凭证，防越权
    visitor_email      TEXT DEFAULT '',         -- 访客选填邮箱
    visitor_ip         TEXT DEFAULT '',
    user_agent         TEXT DEFAULT '',
    status             TEXT DEFAULT 'open',     -- open / closed
    unread_admin       INTEGER DEFAULT 0,       -- 客服未读条数
    last_visitor_seen  INTEGER DEFAULT 0,       -- 访客最后拉取时间戳（判断在线状态）
    last_admin_mail_at INTEGER DEFAULT 0,       -- 上次给客服发提醒邮件的时间戳（冷却控制）
    last_message_at    INTEGER NOT NULL,
    created_at         INTEGER NOT NULL,
    FOREIGN KEY (site_id) REFERENCES sites(id)
);
CREATE INDEX idx_conv_site_last ON conversations(site_id, last_message_at DESC);

-- 4. 消息表
CREATE TABLE messages (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    conversation_id INTEGER NOT NULL,
    sender_type     TEXT NOT NULL,              -- visitor / admin / system
    content         TEXT NOT NULL,
    notified_email  INTEGER DEFAULT 0,          -- 0:未邮件通知, 1:已合并发送
    created_at      INTEGER NOT NULL,
    FOREIGN KEY (conversation_id) REFERENCES conversations(id)
);
CREATE INDEX idx_msg_conv_id ON messages(conversation_id, id ASC);

```

---

## 6. 默认配置项清单（`settings` 表）

系统首次启动时自动写入以下默认值，管理员配置完邮箱后可在 PWA 设置页实时调整：

| 配置键 (`key`) | 默认值 | 说明 |
| --- | --- | --- |
| `system.initialized` | `false` | 是否已完成管理员初始化 |
| `system.admin_path` | `manager-<随机8位>` | 动态安全入口路径 |
| `system.admin_username` | `""` | 管理员用户名 |
| `system.admin_password_hash` | `""` | 管理员密码 bcrypt 哈希 |
| `system.public_base_url` | `""` | 外部访问域名（用于拼接邮件中的快捷跳转链接） |
| `polling.admin_interval_sec` | `30` | 客服端默认拉取频率（秒），可选 15 / 30 / 60 |
| `polling.active_chat_sec` | `5` | 正在查看单个会话时的临时刷新频率（秒，0 表示不加速） |
| `polling.visitor_interval_sec` | `10` | 访客端打开聊天窗时的拉取频率（秒） |
| `notify.admin_email_enabled` | `false` | **客服收邮件总开关**（关闭则仅靠打开软件拉取） |
| `notify.admin_email_to` | `""` | 接收提醒的客服邮箱 |
| `notify.admin_merge_wait_sec` | `15` | 访客连发消息时，合并发信前的等待时间（秒） |
| `notify.admin_cooldown_sec` | `300` | 同一会话给客服发邮件的冷却间隔（默认 5 分钟） |
| `notify.visitor_email_enabled` | `false` | **给访客发回复邮件开关**（需先配置 SMTP） |
| `notify.visitor_offline_sec` | `30` | 判定访客已离线/未读的阈值（秒），超过才发邮件 |
| `notify.visitor_merge_wait_sec` | `20` | 客服连发回复时，合并发给访客的等待时间（秒） |
| `smtp.host` | `""` | SMTP 服务器地址 |
| `smtp.port` | `465` | SMTP 端口（支持 SSL/TLS 或 STARTTLS） |
| `smtp.username` | `""` | SMTP 账号 |
| `smtp.password` | `""` | SMTP 密码 / 授权码 |
| `smtp.from_name` | `"在线客服"` | 发件人显示名称 |
| `smtp.from_email` | `""` | 发件人邮箱地址 |

---

## 7. 核心 API 路由规划

### 7.1 访客公开接口（固定前缀 `/w`，受 `site_token` + Origin + IP 限流保护）

* `GET  /w/widget.js` — 返回内嵌的轻量挂件脚本（带缓存头）
* `GET  /w/config?site_token=xxx` — 获取该站点的挂件样式、欢迎语及拉取频率
* `POST /w/messages` — 发送消息（无 `visitor_token` 时自动创建会话并签发新 Token）
* `GET  /w/messages?after_id=0` — 携带 `X-Visitor-Token` 增量拉取新消息，并刷新 `last_visitor_seen`
* `POST /w/email` — 携带 `X-Visitor-Token` 提交或更新访客选填邮箱

### 7.2 管理端接口（全部挂载在动态前缀 `/:admin_path/api` 下）

* `GET  /:admin_path/api/status` — 检查初始化状态与当前登录态
* `POST /:admin_path/api/init` — 首次初始化管理员账号密码（完成后永久返回 404）
* `POST /:admin_path/api/login` — 管理员登录（下发 HttpOnly Cookie）
* `POST /:admin_path/api/logout` — 退出登录
* `GET  /:admin_path/api/conversations` — 获取会话列表（支持按站点、状态筛选，兼作客服在线心跳）
* `GET  /:admin_path/api/conversations/:id/messages?after_id=0` — 增量拉取单会话消息
* `POST /:admin_path/api/conversations/:id/messages` — 客服发送回复
* `PATCH /:admin_path/api/conversations/:id` — 关闭/重新打开会话
* `GET/POST/DELETE /:admin_path/api/sites` — 多站点管理与挂载代码生成
* `GET/PUT /:admin_path/api/settings` — 读取与更新全局配置项
* `POST /:admin_path/api/settings/test-email` — 发送测试邮件，验证 SMTP 配置是否畅通

---

## 8. 建议的 GitHub 仓库目录结构

采用前后端一体的 Monorepo 结构，方便单命令打包与 CI 自动构建 Docker 镜像：

```text
Chatlet/
├── backend/cmd/server/main.go   # Go 服务、SQLite、API、动态安全入口
├── backend/cmd/server/web/      # 内嵌管理后台与访客挂件
├── Dockerfile                   # Docker 多阶段构建
├── docker-compose.yml           # 本地/服务器启动编排
├── Makefile                     # run / build / test
├── go.mod                       # Go 依赖
└── README.md                    # 设计与使用说明
```

---

## 9. 部署与页面挂载规范

### 9.1 Docker Compose 示例

```yaml
services:
  chatlet:
    image: ghcr.io/<your-name>/chatlet:latest
    container_name: chatlet
    restart: unless-stopped
    ports:
      - "8080:8080"
    volumes:
      - ./data:/app/data
    environment:
      - TZ=Asia/Shanghai

```

首次运行 `docker compose up -d && docker compose logs` 输出示例：

```text
[chatlet] Database initialized at /app/data/chat.db (WAL mode)
==================================================================
  首次启动初始化地址: http://<你的域名或IP>:8080/manager-k8x2p9q4
  请访问上述地址完成管理员账号密码设置
==================================================================

```

### 9.2 业务站点挂载代码（支持 HTML 直贴 / Cloudflare Zaraz / Nginx `sub_filter`）

```html
<script
  src="https://chat.example.com/w/widget.js"
  data-site-token="site_abc123456"
  data-theme="auto"
  data-position="right"
  async
></script>

```

---

## 10. 版本演进路线（Roadmap）

* **V1（MVP 极简可用版）**
* Go + SQLite 单文件后端与 Docker Compose 一键部署
* 动态安全入口 + 首次初始化 + 动态 PWA Manifest
* 多站点管理 + 轻量 Shadow DOM 挂件（深浅色自适应）
* 客服 PWA 后台 + 定时轮询配置 + 双向防轰炸 SMTP 邮件通知


* **V2（延期，暂不开发）**
* 通知渠道插件化：支持 Telegram Bot、飞书 Webhook、Bark、ntfy
* 快捷回复模板（Canned Responses）与常见问题 FAQ 卡片
* 图片/截图粘贴发送（支持本地目录或 S3 / Cloudflare R2 存储）
* 可选接入业务站登录态（通过 HMAC 签名透传已登录用户身份）


* **V3（延期，暂不开发）**
* 基于现有前端代码，使用 **Tauri** 打包 macOS / Windows 轻量桌面客户端
* 使用 **Capacitor** 或原生框架封装 Android / iOS 客户端，提供独立系统级推送选项



---

当前仓库已经包含 V1 可运行实现。生产部署使用 `docker compose pull && docker compose up -d` 拉取最新镜像，V2、V3 仅保留规划，暂不开发。

### V1 邮件通知

SMTP 配置通过管理端 `/:admin_path/api/settings` 更新。常用配置键包括 `smtp.host`、`smtp.port`、`smtp.username`、`smtp.password`、`smtp.from_email`、`notify.admin_email_enabled`、`notify.admin_email_to` 和 `notify.visitor_email_enabled`。

管理端提供 `POST /:admin_path/api/settings/test-email` 测试发信。端口 `587` 使用 STARTTLS，端口 `465` 使用 SMTPS。访客新消息和客服回复会按配置的等待窗口合并发送。

### 管理员信息与密码重置

查询当前后台地址和管理员用户名：

```bash
docker compose exec chatlet /app/chatlet info
```

系统不会保存管理员明文密码，因此无法通过命令读取原密码。需要重置时，在当前终端设置新密码：

```bash
CHATLET_ADMIN_PASSWORD='新的管理员密码' docker compose exec -e CHATLET_ADMIN_PASSWORD /app/chatlet reset-admin --password
```

密码至少 8 位。该命令不会改变后台地址。
