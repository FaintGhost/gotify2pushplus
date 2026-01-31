# gotify2pushplus

[English](#english) | [中文](#中文)

---

## English

A Gotify plugin that forwards messages to [pushplus](https://www.pushplus.plus/), enabling message delivery to WeChat Official Accounts.

### Features

- Real-time message forwarding via WebSocket (recommended)
- Fallback to HTTP polling when WebSocket is disabled
- Custom webhook endpoint for external integrations
- Configurable pushplus channel and endpoint

### Installation

Download the `.so` file from [Releases](https://github.com/FaintGhost/gotify2pushplus/releases) and copy it to your Gotify plugins directory:

```bash
cp gotify2pushplus-linux-amd64.so "${GOTIFY_PLUGINSDIR}/"
```

Restart Gotify to load the plugin.

### Configuration

Configure the plugin in Gotify Web UI:

| Field | Description | Default |
|-------|-------------|---------|
| `token` | Your pushplus token (required) | `""` |
| `channel` | pushplus channel | `wechat` |
| `endpoint` | pushplus API endpoint | `http://www.pushplus.plus/send` |
| `timeoutSeconds` | HTTP request timeout | `10` |
| `gotifyBaseURL` | Your Gotify server URL (e.g., `http://localhost:80`) | `""` |
| `clientToken` | Gotify client token for reading messages | `""` |
| `useWebSocket` | Enable WebSocket streaming | `true` |

### Webhook Usage

You can also send messages directly via the plugin webhook:

```bash
curl -X POST "http://your-gotify-server/plugin/<plugin_id>/custom/pushplus" \
  -H "Content-Type: application/json" \
  -d '{"title":"Hello","content":"World"}'
```

Optional fields `token` and `channel` can override the configured values.

### Build from Source

#### Using Docker (Recommended)

```bash
docker run --rm -v "$PWD:/proj" -w /proj gotify/build:go1.24-linux-amd64 \
  go build -a -installsuffix cgo -ldflags "-w -s" -buildmode=plugin -o gotify2pushplus-linux-amd64.so
```

#### Without Docker

```bash
go build -o gotify2pushplus.so -buildmode=plugin
```

> Note: The Go version must match the one used to build your Gotify server.

### License

MIT

---

## 中文

一个 Gotify 插件，用于将消息转发到 [pushplus](https://www.pushplus.plus/)，实现微信公众号消息推送。

### 功能特点

- 通过 WebSocket 实时转发消息（推荐）
- WebSocket 禁用时自动降级为 HTTP 轮询
- 提供自定义 Webhook 端点供外部集成
- 可配置 pushplus 通道和接口地址

### 安装

从 [Releases](https://github.com/FaintGhost/gotify2pushplus/releases) 下载 `.so` 文件，复制到 Gotify 插件目录：

```bash
cp gotify2pushplus-linux-amd64.so "${GOTIFY_PLUGINSDIR}/"
```

重启 Gotify 以加载插件。

### 配置说明

在 Gotify Web UI 中配置插件：

| 字段 | 说明 | 默认值 |
|------|------|--------|
| `token` | pushplus 令牌（必填） | `""` |
| `channel` | pushplus 通道 | `wechat` |
| `endpoint` | pushplus API 地址 | `http://www.pushplus.plus/send` |
| `timeoutSeconds` | HTTP 请求超时时间（秒） | `10` |
| `gotifyBaseURL` | Gotify 服务器地址（如 `http://localhost:80`） | `""` |
| `clientToken` | Gotify 客户端令牌，用于读取消息 | `""` |
| `useWebSocket` | 启用 WebSocket 流式传输 | `true` |

### Webhook 使用

也可以通过插件 Webhook 直接发送消息：

```bash
curl -X POST "http://your-gotify-server/plugin/<plugin_id>/custom/pushplus" \
  -H "Content-Type: application/json" \
  -d '{"title":"标题","content":"内容"}'
```

可选字段 `token` 和 `channel` 可覆盖配置中的值。

### 从源码构建

#### 使用 Docker（推荐）

```bash
docker run --rm -v "$PWD:/proj" -w /proj gotify/build:go1.24-linux-amd64 \
  go build -a -installsuffix cgo -ldflags "-w -s" -buildmode=plugin -o gotify2pushplus-linux-amd64.so
```

#### 不使用 Docker

```bash
go build -o gotify2pushplus.so -buildmode=plugin
```

> 注意：Go 版本必须与构建 Gotify 服务器所用的版本一致。

### 许可证

MIT
