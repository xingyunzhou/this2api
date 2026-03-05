# ThisOrThis.ai API 逆向工程文档

> 探测日期: 2026-03-03
> 基础 URL: `https://8zfv9zcp4l.execute-api.us-east-1.amazonaws.com/prod-v2`
> 认证方式: AWS Cognito JWT (`Authorization: Bearer {id_token}`)

## 目录

- [平台概述](#平台概述)
- [认证体系](#认证体系)
- [已发现的 API 端点](#已发现的-api-端点)
  - [核心对比接口](#核心对比接口)
  - [额度与计费](#额度与计费)
  - [用户与身份](#用户与身份)
  - [模型信息](#模型信息)
  - [工作区](#工作区)
  - [推荐系统](#推荐系统)
  - [公开分享](#公开分享)
  - [其他接口](#其他接口)
- [this2api 架构原理](#this2api-架构原理)
- [开发规划](#开发规划)

---

## 平台概述

**ThisOrThis.ai** 是一个 AI 模型并排对比平台，用户提交一个 prompt，同时发给多个模型（Claude、GPT-4o、Gemini、Llama、Mistral 等），然后对比结果投票选择更优回答。

**订阅计划**:
- `free` — 免费版，有月度用量限制
- `pro` — 付费专业版
- `ultimate` — 旗舰版

**用量模型**: 按月重置，以百分比衡量（`monthly.percent_used` / `monthly.percent_remaining`）

---

## 认证体系

| 配置项 | 值 |
|---------|-----|
| 服务 | AWS Cognito |
| User Pool ID | `us-east-1_mlWdLBCf2` |
| Client ID | `iaq2a4mim5ksrltc5p4sa75f4` |
| Region | `us-east-1` |
| 认证方式 | SRP (Secure Remote Password) |
| Token 类型 | JWT (id_token / access_token / refresh_token) |

登录流程使用 `warrant-lite` 库的 SRP 协议，返回三种 token。API 请求使用 `id_token` 作为 Bearer token。

---

## 已发现的 API 端点

### 核心对比接口

#### 创建对比 `POST /comparison`

```json
// 请求体
{
    "prompt_text": "用户提示文本",
    "comparison_type": "text",
    "models": [
        {
            "model": "claude-opus-4-5",
            "system_prompt": "",
            "temperature": 0.7,
            "max_tokens": 4096
        }
    ],
    "attachments": [],
    "is_private": false,
    "save_selection": false
}

// 响应 (201)
{
    "comparison_id": "uuid-string",
    ...
}
```

#### 轮询对比状态 `GET /comparison/{id}/status`

```json
// 响应 (200)
{
    "responses": [
        {
            "status": "complete",       // "pending" | "complete" | "failed"
            "content": "模型回答内容",
            "tokens_used": 123
        }
    ]
}
```

#### 获取对比详情 `GET /comparison/{id}`

返回对比的完整信息，包含 prompt、模型配置、响应内容等。

#### 继续对话 `POST /comparison/{id}`

向已有的对比追加一轮对话（多轮对话能力）。

#### 重新生成 `POST /comparison/{id}/regenerate`

重新生成指定对比的响应。

#### 更新对比 `PATCH /comparison/{id}`

更新对比的元数据。

#### 删除对比 `DELETE /comparison/{id}`

#### 列出所有对比 `GET /comparisons`

支持查询参数:
- `?view=home&count=N` — 首页视图，包含最近和收藏的对比

---

### 额度与计费

#### 查询额度状态 `POST /billing`

```json
// 请求体
{ "action": "status" }

// 响应 (200)
{
    "plan": "free",                         // "free" | "pro" | "ultimate"
    "status": "active",
    "monthly": {
        "percent_used": 1.14,               // 已用百分比
        "percent_remaining": 98.86          // 剩余百分比
    },
    "credits": {
        "balance": 0,                       // 信用余额 (USD)
        "is_using": false                   // 是否正在消耗信用
    },
    "current_period_start": null,           // 计费周期开始 (免费版为 null)
    "current_period_end": null,             // 计费周期结束
    "last_reset_month": "2026-03",          // 上次月度重置
    "can_manage": false,                    // 是否可管理订阅
    "can_buy_credits": false,               // 是否可购买信用
    "models": [],                           // 收藏/固定的模型
    "is_old_user": false,
    "profile_image_url": null
}
```

#### 订阅管理 `POST /billing`

```json
// 创建订阅
{ "action": "subscribe", "plan": "pro" }
// 返回 Stripe 结账 URL

// 管理门户
{ "action": "portal" }
// 返回 Stripe 管理门户 URL

// 购买信用
{ "action": "credits", "amount": 10 }
// 返回信用购买 URL
```

---

### 用户与身份

#### 获取用户资料 `GET /profile`

返回用户的个人资料信息。

#### 更新用户资料 `PATCH /profile`

#### 删除用户 `DELETE /profile`

#### 验证身份 `GET /verify`

```json
// 响应 (200)
{
    "userId": "a4e85448-xxxx-xxxx-xxxx-2d395d77f4c5",
    "email": "user@example.com",
    "firstName": "Taylor",
    "lastName": "King",
    "emailVerified": true,
    "isActive": true,
    "status": "active",
    "provider": "Email",
    "requiresOTP": false,
    "oldCreditsTotal": 0
}
```

#### 验证流程 `POST /verify`

#### 发送 OTP `POST /otp`

---

### 模型信息

#### 获取所有模型 `GET /allModels`

返回所有可用 AI 模型列表，每个模型包含:
- 模型名称和 ID
- `tier` 字段: `"free"` 或 `"pro"` (标识免费版是否可用)
- 其他模型元数据

**重要**: 这可以用来动态更新 `MODEL_MAPPING`，而不是硬编码。

---

### 工作区

#### 列出工作区 `GET /workspaces`

```json
// 响应 (200)
{
    "workspaces": [...],
    "limits": {
        "plan": "free",
        "max_workspaces": 2,
        "max_panels_per_workspace": 6,
        "current_workspaces": 1
    }
}
```

---

### 推荐系统

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/referral/code` | 获取推荐码 (需付费计划) |
| GET | `/referral/stats` | 推荐统计 |
| GET | `/referral/activity` | 推荐活动日志 |
| GET | `/referral/validate/{code}` | 验证推荐码 |
| POST | `/referral/claim` | 领取推荐奖励 |

---

### 公开分享

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/public/resolve/{shortId}` | 短链接解析为对比 ID |
| GET | `/public/comparison/{id}` | 获取公开对比 |

---

### 其他接口

| 方法 | 路径 | 说明 |
|------|------|------|
| POST | `/vote/{id}` | 为对比投票 |
| DELETE | `/vote/{id}` | 取消投票 |
| GET | `/analytics` | 全局分析 (模型使用统计) |
| GET | `/images` | 用户生成的图片列表 |
| GET | `/prompts` | 用户保存的 prompt 列表 |
| POST | `/verifyCaptcha` | 验证码验证 |
| POST | `/getsignedurl` | 获取 S3 预签名上传 URL |
| POST | `/user/uploadImages` | 上传图片 |

---

### 不存在的路径 (返回 403)

AWS API Gateway 对未定义的路由统一返回 403 `"Invalid key=value pair"`，以下路径均不存在:

`/user`, `/user/profile`, `/user/usage`, `/user/quota`, `/user/credits`, `/user/subscription`, `/me`, `/usage`, `/quota`, `/credits`, `/subscription`, `/account`, `/account/status`, `/limits`, `/rate-limits`, `/health`, `/status`, `/version`, `/config`

---

## this2api 架构原理

### 请求流程

```
客户端 (OpenAI/Anthropic SDK)
    │
    ▼
this2api (FastAPI 代理)
    │  1. 解析请求格式 (OpenAI / Anthropic)
    │  2. 从账号池轮询获取 token
    │  3. 将消息转为纯文本 prompt
    ▼
POST /comparison (ThisOrThis.ai API)
    │  4. 创建"对比"，但只传 1 个模型
    ▼
GET /comparison/{id}/status (轮询)
    │  5. 等待模型响应完成
    ▼
this2api 格式转换
    │  6. 将响应转为 OpenAI/Anthropic 标准格式
    │  7. 支持 SSE 流式输出 (伪流式: 等全量后分块推送)
    ▼
客户端收到标准格式响应
```

### 核心特点

- **不是网页捕获**: 直接调用后端 API，不经过浏览器
- **单模型对比**: 利用对比接口但只传 1 个模型，将"对比"变为"单次调用"
- **伪流式**: 等待完整响应后分块推送 SSE 事件，非真正的逐 token 流式
- **账号池轮换**: Round-robin 负载均衡，401 自动刷新 token

### 当前局限性

1. **无法实现原生 Tool Use (工具调用)**
   - comparison API 只接受 `prompt_text` 纯文本
   - 不支持传递 `tools` / `functions` 定义
   - 如需实现，必须在代理层做 prompt 注入 + 输出解析（模拟而非原生）

2. **伪流式而非真流式**
   - 必须等待完整响应后才能开始推送
   - 延迟体验不如真正的 SSE 流式

3. **无多轮对话上下文**
   - 每次请求都是独立的 comparison
   - 多轮对话通过拼接完整历史消息实现 (上下文窗口受限)
   - 但发现了 `POST /comparison/{id}` 继续对话接口，可能可以利用

4. **无图片/文件输入**
   - 虽然 API 有 `attachments` 字段和图片上传接口
   - 当前代理未实现多模态输入

---

## 开发规划

### 高优先级

- [ ] **额度查询接口** — 集成 `POST /billing` status 查询，在 `/pool/status` 中展示每个账号的月度用量
- [ ] **动态模型列表** — 调用 `GET /allModels` 动态获取模型列表，替代硬编码的 `MODEL_MAPPING`
- [ ] **智能账号调度** — 基于额度剩余百分比优先使用余量多的账号，而非简单 round-robin
- [ ] **Token 使用统计** — 记录每个账号的请求次数和 token 消耗量

### 中优先级

- [ ] **多轮对话支持** — 利用 `POST /comparison/{id}` 继续对话接口，实现真正的多轮对话
- [ ] **模拟 Tool Use** — 通过 prompt 工程模拟 function calling（注入工具定义、解析 JSON 输出）
- [ ] **真流式探索** — 研究 comparison status 是否支持 SSE/WebSocket 获取增量内容
- [ ] **多模态支持** — 利用 `attachments` 字段和图片上传接口支持图片输入

### 低优先级

- [ ] **对话历史** — 利用 `GET /comparisons` 接口管理对话历史
- [ ] **自动注册** — 整合批量注册脚本，额度耗尽时自动注册新账号
- [ ] **Refresh Token 支持** — 使用 refresh_token 无感刷新，避免频繁 SRP 登录
- [ ] **Web UI 管理面板** — 可视化账号池状态、额度监控、请求日志
