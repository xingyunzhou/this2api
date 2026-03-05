# this2api

将 [ThisOrThis.ai](https://thisorthis.ai/) 转为标准 API 接口的代理服务。

支持 **OpenAI** 和 **Anthropic** 双格式，含 SSE 流式输出，自带管理面板和 Docker 一键部署。

## 功能特性

### 代理核心
- **双格式兼容** — OpenAI `/v1/chat/completions` + Anthropic `/v1/messages`
- **SSE 流式输出** — 两种格式均支持 `stream: true`
- **多模型支持** — Claude、GPT、Gemini、Llama、Mistral 等 13+ 模型
- **API Key 鉴权** — 支持 `Bearer` Token 和 `x-api-key` 两种方式

### 账号管理
- **账号池轮换** — 多账号 round-robin 调度，自动跳过异常账号
- **Token 自动刷新** — Cognito SRP 认证，token 过期自动登录刷新
- **故障熔断** — 连续失败自动冷却，超过阈值标记错误状态
- **额度监控** — 定时检查账号额度，前端实时展示剩余比例

### 管理面板
- **仪表盘** — 账号总览、活跃/停用/异常数量、今日请求数、模型使用分布
- **账号管理** — 批量导入/导出、启用/停用/刷新/删除、额度进度条
- **API Key 管理** — 创建/删除密钥，前缀显示，一次性完整密钥展示
- **请求日志** — 分页查询、按状态筛选、延迟/token 统计
- **系统设置** — 修改管理密码

### 部署
- **单二进制文件** — Go 编译，前端嵌入，无外部依赖
- **Docker 一键部署** — `docker compose up` 即可启动
- **SQLite 存储** — 零配置数据库，数据文件挂载持久化

---

## 技术栈

| 层级 | 选型 |
|------|------|
| 后端框架 | Go + Gin |
| 前端框架 | Vue 3 + TypeScript + Naive UI |
| 数据库 | SQLite（纯 Go 驱动，无 CGO） |
| ORM | GORM |
| 认证 | Cognito SRP（aws-sdk-go-v2） |
| 管理鉴权 | JWT + bcrypt |
| 配置管理 | Viper（YAML + 环境变量） |
| 前端嵌入 | Go embed |
| 构建工具 | Vite |

---

## 快速开始

### 方式一：Docker 部署（推荐）

```bash
# 克隆项目
git clone https://github.com/this2api/this2api.git
cd this2api

# 启动服务
docker compose up -d
```

服务启动后：
- 管理面板：`http://localhost:8000/`
- 默认账号：`admin` / `admin123`

> 修改 `docker-compose.yml` 中的 `THIS2API_AUTH_ADMIN_PASSWORD` 和 `THIS2API_AUTH_SECRET_KEY` 以提高安全性。

### 方式二：二进制直接运行

```bash
# 前提：已安装 Go 1.23+ 和 Node.js 18+

# 构建前端
cd web && npm ci && npm run build && cd ..

# 编译后端（含嵌入前端）
CGO_ENABLED=0 go build -ldflags="-s -w" -o this2api .

# 启动
./this2api
```

### 方式三：开发模式

```bash
# 终端 1：启动后端
go run main.go

# 终端 2：启动前端（热重载，自动代理后端 API）
cd web && npm run dev
```

前端开发服务器默认在 `http://localhost:3000`，API 请求自动代理到后端 `http://localhost:8000`。

---

## 配置说明

支持 **环境变量** 和 **config.yaml** 文件两种方式，环境变量优先级更高。

### 环境变量

所有配置项均以 `THIS2API_` 为前缀，层级用 `_` 分隔：

| 环境变量 | 默认值 | 说明 |
|----------|--------|------|
| `THIS2API_SERVER_HOST` | `0.0.0.0` | 监听地址 |
| `THIS2API_SERVER_PORT` | `8000` | 监听端口 |
| `THIS2API_AUTH_SECRET_KEY` | `this2api-secret-key` | JWT 签名密钥（**请务必修改**） |
| `THIS2API_AUTH_ADMIN_PASSWORD` | `admin` | 首次启动的管理员默认密码 |
| `THIS2API_DATABASE_PATH` | `data/this2api.db` | SQLite 数据库路径 |
| `THIS2API_POOL_MAX_FAIL_COUNT` | `3` | 连续失败阈值（达到后标记错误） |
| `THIS2API_POOL_COOLDOWN_SECONDS` | `60` | 账号冷却时间（秒） |
| `THIS2API_POOL_QUOTA_CHECK_INTERVAL` | `30m` | 额度检查间隔 |
| `THIS2API_POOL_TOKEN_REFRESH_INTERVAL` | `50m` | Token 刷新间隔 |

### config.yaml

复制示例文件：

```bash
cp config.yaml.example config.yaml
```

完整配置参见 `config.yaml.example`。

---

## API 使用

### 代理接口

需要 API Key 鉴权（通过管理面板创建）。

| 方法 | 端点 | 说明 |
|------|------|------|
| `GET` | `/v1/models` | 可用模型列表 |
| `POST` | `/v1/chat/completions` | OpenAI 聊天补全 |
| `POST` | `/v1/messages` | Anthropic 消息 |
| `GET` | `/health` | 健康检查（无需鉴权） |

### OpenAI 格式

```bash
curl -X POST http://localhost:8000/v1/chat/completions \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer sk-your-api-key" \
  -d '{
    "model": "claude-sonnet-4-6",
    "messages": [{"role": "user", "content": "你好"}],
    "stream": true
  }'
```

### Anthropic 格式

```bash
curl -X POST http://localhost:8000/v1/messages \
  -H "Content-Type: application/json" \
  -H "x-api-key: sk-your-api-key" \
  -d '{
    "model": "claude-sonnet-4-6",
    "max_tokens": 1024,
    "messages": [{"role": "user", "content": "你好"}],
    "stream": true
  }'
```

### 接入 Claude Code

```bash
export ANTHROPIC_BASE_URL=http://localhost:8000
export ANTHROPIC_API_KEY=sk-your-api-key
```

### 接入 OpenAI SDK（Python）

```python
from openai import OpenAI

client = OpenAI(
    api_key="sk-your-api-key",
    base_url="http://localhost:8000/v1"
)

response = client.chat.completions.create(
    model="claude-sonnet-4-6",
    messages=[{"role": "user", "content": "你好"}],
    stream=True
)

for chunk in response:
    if chunk.choices[0].delta.content:
        print(chunk.choices[0].delta.content, end="")
```

---

## 支持模型

| 模型 | 提供商 |
|------|--------|
| `claude-opus-4-5` | Anthropic |
| `claude-sonnet-4-6` | Anthropic |
| `claude-haiku-4-0` | Anthropic |
| `gpt-4o` | OpenAI |
| `gpt-4o-mini` | OpenAI |
| `gpt-4-turbo` | OpenAI |
| `gpt-3.5-turbo` | OpenAI |
| `gemini-1.5-pro` | Google |
| `gemini-1.5-flash` | Google |
| `llama-3.1-70b` | Meta |
| `llama-3.1-8b` | Meta |
| `mistral-large` | Mistral |
| `mixtral-8x7b` | Mistral |

---

## 管理面板

### 登录

默认管理员账号 `admin`，密码可通过环境变量 `THIS2API_AUTH_ADMIN_PASSWORD` 设置（仅首次启动生效，后续可在设置页修改）。

### 仪表盘

展示 4 个核心指标：活跃账号数、停用账号数、异常账号数、今日请求数。下方为每个账号的额度剩余进度条和状态标签，以及今日模型调用分布。

### 账号管理

**导入账号：** 支持粘贴 JSON 数组或上传 `.json` 文件。格式与原始 `accounts.json` 完全兼容：

```json
[
  {
    "email": "user@example.com",
    "password": "yourpassword",
    "given_name": "Name",
    "family_name": "Surname",
    "id_token": "eyJ...",
    "access_token": "eyJ...",
    "refresh_token": "eyJ...",
    "registered_at": "2026-03-03T17:02:30.323662"
  }
]
```

> `id_token`、`access_token`、`refresh_token` 为可选项。如果提供了会直接使用，过期后自动通过 `email` + `password` 重新登录刷新。

**导出账号：** 下载包含所有账号信息的 JSON 文件。

**批量操作：** 勾选多个账号后可批量启用、停用或删除。

**单账号操作：** 启用 / 停用 / 刷新额度 / 删除。

### API Key 管理

创建密钥后会显示一次完整的 Key（`sk-...` 格式），请立即保存。列表中仅展示前缀。

### 请求日志

展示每次 API 调用的详细信息：时间、模型、格式（OpenAI/Anthropic）、使用账号、状态、Token 数、延迟、错误信息。支持按状态筛选和分页。

---

## 管理 API

所有管理接口均在 `/admin/api` 前缀下，需要 JWT 鉴权（登录接口除外）。

| 方法 | 端点 | 说明 |
|------|------|------|
| `POST` | `/admin/api/login` | 管理员登录 |
| `GET` | `/admin/api/dashboard` | 仪表盘统计 |
| `GET` | `/admin/api/accounts` | 账号列表 |
| `POST` | `/admin/api/accounts` | 添加账号 |
| `POST` | `/admin/api/accounts/import` | 批量导入 |
| `GET` | `/admin/api/accounts/export` | 批量导出 |
| `PUT` | `/admin/api/accounts/:id` | 更新账号 |
| `DELETE` | `/admin/api/accounts/:id` | 删除账号 |
| `POST` | `/admin/api/accounts/:id/enable` | 启用账号 |
| `POST` | `/admin/api/accounts/:id/disable` | 停用账号 |
| `POST` | `/admin/api/accounts/:id/refresh` | 刷新账号额度 |
| `POST` | `/admin/api/accounts/refresh-all` | 刷新所有额度 |
| `POST` | `/admin/api/accounts/batch` | 批量操作 |
| `GET` | `/admin/api/apikeys` | API Key 列表 |
| `POST` | `/admin/api/apikeys` | 创建 API Key |
| `DELETE` | `/admin/api/apikeys/:id` | 删除 API Key |
| `GET` | `/admin/api/logs` | 请求日志 |
| `POST` | `/admin/api/settings/password` | 修改密码 |

---

## 项目结构

```
this2api/
├── main.go                     # 入口：初始化、路由注册、启动
├── embed.go                    # go:embed 嵌入前端构建产物
├── go.mod / go.sum             # Go 依赖管理
├── Dockerfile                  # Docker 多阶段构建
├── docker-compose.yml          # Docker Compose 配置
├── config.yaml.example         # 配置文件模板
├── .env.example                # 环境变量模板
│
├── internal/
│   ├── config/config.go        # Viper 配置加载
│   ├── model/                  # GORM 数据模型
│   │   ├── account.go          # 账号表
│   │   ├── apikey.go           # API Key 表
│   │   ├── admin.go            # 管理员表
│   │   ├── request_log.go      # 请求日志表
│   │   └── model.go            # 公共基础模型
│   ├── store/                  # 数据访问层
│   │   ├── db.go               # GORM 初始化 + 自动迁移
│   │   ├── account.go          # 账号 CRUD
│   │   ├── apikey.go           # API Key CRUD
│   │   ├── admin.go            # 管理员 CRUD
│   │   └── request_log.go      # 日志写入/查询
│   ├── pool/                   # 账号池核心
│   │   ├── pool.go             # 轮询调度、状态管理
│   │   ├── cognito.go          # Cognito SRP 认证
│   │   └── scheduler.go        # 额度检查、Token 刷新
│   ├── proxy/                  # 代理转发核心
│   │   ├── thisorthis.go       # ThisOrThis API 调用
│   │   ├── converter.go        # 格式转换
│   │   ├── streaming.go        # SSE 流式响应
│   │   └── models.go           # 模型映射
│   ├── handler/                # HTTP 路由处理器
│   │   ├── v1_chat.go          # /v1/chat/completions
│   │   ├── v1_messages.go      # /v1/messages
│   │   ├── admin_auth.go       # 管理员登录
│   │   ├── admin_dashboard.go  # 仪表盘
│   │   ├── admin_accounts.go   # 账号管理
│   │   ├── admin_apikeys.go    # API Key 管理
│   │   ├── admin_logs.go       # 请求日志
│   │   ├── admin_settings.go   # 系统设置
│   │   └── helpers.go          # 日志记录辅助
│   ├── middleware/              # 中间件
│   │   ├── apikey.go           # API Key 鉴权
│   │   ├── jwt.go              # JWT 鉴权
│   │   ├── cors.go             # CORS
│   │   └── logger.go           # 请求日志
│   └── schema/                 # 请求/响应结构体
│       ├── openai.go           # OpenAI 格式
│       ├── anthropic.go        # Anthropic 格式
│       └── admin.go            # 管理 API 格式
│
├── web/                        # 前端源码
│   ├── src/
│   │   ├── main.ts             # 入口
│   │   ├── App.vue             # 根组件
│   │   ├── router/index.ts     # 路由
│   │   ├── stores/auth.ts      # 状态管理
│   │   ├── api/                # API 封装
│   │   ├── views/              # 页面组件
│   │   └── layouts/            # 布局组件
│   ├── vite.config.ts
│   └── package.json
│
└── docs/
    └── API_DISCOVERY.md        # ThisOrThis.ai API 逆向文档
```

---

## 开发指南

### 环境要求

- Go 1.23+
- Node.js 18+
- npm 9+

### 本地开发

```bash
# 安装前端依赖
cd web && npm ci && cd ..

# 安装 Go 依赖
go mod download

# 启动后端
go run main.go

# 启动前端开发服务器（另一个终端）
cd web && npm run dev
```

### 构建发布版

```bash
# 构建前端
cd web && npm run build && cd ..

# 编译 Go 二进制（含嵌入前端）
CGO_ENABLED=0 go build -ldflags="-s -w" -o this2api .
```

生成的 `this2api` 为单一可执行文件，包含前端静态资源，可直接部署。

### Docker 构建

```bash
docker compose up --build -d
```

---

## 从 Python 版迁移

如果你之前使用 Python 版本的 this2api，可以通过管理面板的「导入」功能直接导入原有的 `accounts.json` 文件，格式完全兼容。

---

## License

MIT
