# gotify2pushplus

[中文文档](README_zh.md)

A Gotify plugin that forwards messages to [pushplus](https://www.pushplus.plus/), enabling message delivery to WeChat Official Accounts.

## Features

- Real-time message forwarding via WebSocket (recommended)
- Fallback to HTTP polling when WebSocket is disabled
- Custom webhook endpoint for external integrations
- Configurable pushplus channel and endpoint

## Installation

Download the `.so` file from [Releases](https://github.com/FaintGhost/gotify2pushplus/releases) and copy it to your Gotify plugins directory:

```bash
cp gotify2pushplus-linux-amd64.so "${GOTIFY_PLUGINSDIR}/"
```

Restart Gotify to load the plugin.

## Configuration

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
| `pollSeconds` | Polling interval in seconds (when WebSocket disabled) | `5` |
| `reconnectSeconds` | Reconnect delay after connection failure | `5` |

## Webhook Usage

You can also send messages directly via the plugin webhook:

```bash
curl -X POST "http://your-gotify-server/plugin/<plugin_id>/custom/pushplus" \
  -H "Content-Type: application/json" \
  -d '{"title":"Hello","content":"World"}'
```

Optional fields `token` and `channel` can override the configured values.

## Build from Source

### Using Docker (Recommended)

```bash
docker run --rm -v "$PWD:/proj" -w /proj gotify/build:1.25.1-linux-amd64 \
  go build -a -installsuffix cgo -ldflags "-w -s" -buildmode=plugin -o gotify2pushplus-linux-amd64.so
```

### Without Docker

```bash
go build -o gotify2pushplus.so -buildmode=plugin
```

> Note: The Go version must match the one used to build your Gotify server.

## License

MIT
