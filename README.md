# CursorBridge

> 本地 MITM 代理 + BYOK 网关，让 Cursor IDE 使用你自己的 API Key 和任意 OpenAI/Anthropic 兼容模型。

## 功能

- **BYOK（Bring Your Own Key）**：配置自己的 OpenAI / Anthropic API Key，无需 Cursor 订阅
- **多模型支持**：同时配置多个模型，在 Cursor 中自由切换
- **MITM 代理**：透明拦截 Cursor 的 agent 请求，转发到你的 BYOK 端点
- **本地 CA**：自动生成并安装本地 CA 证书，支持 HTTPS 拦截
- **Agent 工具链**：支持 Shell、Read、Write、Edit、Glob、Grep、MCP 等工具
- **上下文压缩**：当对话超过模型上下文窗口时自动压缩历史
- **使用统计**：跟踪 Token 用量，按模型/日期统计
- **系统托盘**：最小化到系统托盘，后台运行

## 快速开始

### 前置要求

- Go 1.22+
- Node.js 18+（前端构建）
- [Wails v3](https://wails.io/) CLI

### 构建

```bash
# 安装 Wails CLI
go install github.com/nicedoc/wails/v3/cmd/wails3@latest

# 构建
wails3 build

# 或开发模式
wails3 dev
```

### 配置

1. 启动 CursorBridge
2. 在「模型」标签页添加你的 API Key 和模型
3. 点击「启动服务」
4. 在 Cursor IDE 中设置 HTTP 代理为 `http://127.0.0.1:9090`

## 架构

```
Cursor IDE → MITM Proxy → CursorBridge Agent → OpenAI/Anthropic API
                ↓
         请求拦截 & 重写
         SSE 流式转发
         工具调用执行
```

### 核心模块

| 模块 | 路径 | 职责 |
|------|------|------|
| MITM 代理 | `internal/mitm/` | 拦截 Cursor 的 HTTPS 请求 |
| Bridge | `internal/bridge/` | 请求路由、配置管理 |
| Agent | `internal/agent/` | SSE 流处理、工具执行、会话管理 |
| Relay | `internal/relay/` | OpenAI/Anthropic API 适配 |
| 证书 | `internal/certs/` | 本地 CA 生成与安装 |
| Proto Codec | `internal/protocodec/` | Cursor 协议编解码 |
| 前端 | `frontend/` | Wails v3 + Vue 3 管理界面 |

### Agent 子模块

| 文件 | 职责 |
|------|------|
| `runsse.go` | HandleRunSSE 编排器 + 类型定义 |
| `runsse_setup.go` | 会话初始化 + keepalive |
| `runsse_loop.go` | 主流式循环 |
| `runsse_finalize.go` | 持久化 + 清理 |
| `toolbuilder.go` | 工具构建器注册表 |
| `toolbuilder_mcp.go` | MCP 工具构建 |
| `toolbuilder_fs.go` | 文件系统工具构建 |
| `toolbuilder_exec.go` | Shell/Glob/Grep 等工具构建 |
| `deps.go` | 全局可变状态 (AgentDeps) |
| `compaction.go` | 上下文压缩 |

## 配置文件

配置存储在 `~/.cursorbridge/config.json`（Windows: `%APPDATA%\cursorbridge\config.json`）。

### 模型适配器配置

```json
{
  "baseURL": "",
  "modelAdapters": [
    {
      "displayName": "GPT-4o",
      "type": "openai",
      "baseURL": "https://api.openai.com/v1",
      "apiKey": "sk-...",
      "modelID": "gpt-4o"
    },
    {
      "displayName": "Claude Sonnet",
      "type": "anthropic",
      "baseURL": "https://api.anthropic.com",
      "apiKey": "sk-ant-...",
      "modelID": "claude-sonnet-4-5"
    }
  ],
  "activeModelID": "gpt-4o"
}
```

### 高级选项

| 选项 | 说明 | 默认值 |
|------|------|--------|
| `maxLoopRounds` | Agent 工具循环最大轮次 | 0（不限制） |
| `maxTurnDurationMin` | Agent 会话最大时长（分钟） | 0（不限制） |
| `maxOutputTokens` | 每次响应最大输出 token | 0（提供商默认） |
| `thinkingBudget` | Anthropic 扩展思考 token 预算 | 0 |
| `retryCount` | 上游请求失败重试次数 | 0 |
| `timeout` | 单次请求超时（毫秒） | 0（5分钟） |

## 开发

```bash
# 运行测试
go test ./...

# 构建
go build ./...

# 前端开发
cd frontend && npm run dev
```

## 致谢

本项目在开发过程中参考了以下开源项目的思路和实现：

- **[Yimikami/cursorbridge](https://github.com/Yimikami/cursorbridge)** — 原始项目，提供了核心的 BYOK 代理思路和实现基础
- **[burpheart/cursor-tap](https://github.com/burpheart/cursor-tap)** — MITM 代理和证书管理的参考实现
- **[leookun/cursorbridge-server](https://github.com/leookun/cursorbridge-server)** — 服务端架构的参考设计

## 许可证

MIT

## 日志

通过环境变量 `CURSORBRIDGE_LOG_LEVEL` 设置日志级别（`debug`、`info`、`warn`、`error`，默认 `info`）。配置目录中的 `cursorbridge.log` 达到 10 MiB 后轮转，最多保留 3 份备份，最长保留 14 天。

## 本地内容服务

标题、对话摘要、简述和后续问题使用当前模型。对话摘要只处理本地已有的最近 12 轮对话。终端补全会将当前命令、最近命令、目录和相关文件名发送给配置的模型，请避免在命令中包含密钥。差异审查和 Lint 解释使用审查模型。Token 计数使用本地分词器，无法识别的模型回退到 cl100k_base，与服务商账单可能不同。

如需提供静态 MCP 工具列表，在设置目录创建 `mcp-tools.json`。文件使用 GetMcpToolsResponse 的 JSON 格式，例如

```json
{"tools":[{"name":"catalog","description":"列出条目","serverName":"local","parameters":"{\"type\":\"object\"}"}]}
```

未配置时返回空列表。此清单仅描述工具，不会启动 MCP 服务或执行命令。

## 本地笔记

在「笔记」页新建、编辑、重命名或删除笔记。点击保存后写入应用设置目录的 `notepads.json`。同名笔记不会相互覆盖。切换页签会保留编辑内容，退出前请保存。

本地只读接口 `/aiserver.v1.AiService/GetNotepad` 按名称查找笔记。仓库的协议文件没有定义此 RPC，应用约定使用 `ConversationMessage.NotepadContext` 的 name 和 text 字段。空名称不会返回笔记列表。尚未确认不同 Cursor 版本是否使用相同的消息结构。

## 测试与版本规划

参见[回归命令、平台验收和迭代计划](docs/roadmap.zh-CN.md)。
