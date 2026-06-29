# FluentBit MCP Server

基于 [MCP (Model Context Protocol)](https://modelcontextprotocol.io/) 的 Fluent Bit 日志采集规则查询服务器，解析本地 Fluent Bit ConfigMap YAML 文件，提供采集规则的查询和搜索能力。

所有操作均为只读。

## 功能特性

- 解析 k8s ConfigMap 格式的 Fluent Bit 配置文件
- 提取 INPUT→OUTPUT 映射关系（服务标签、日志路径、Kafka Broker/Topic、Parser 等）
- 按关键词搜索采集规则
- 热重载配置文件
- 内置鉴权支持（Basic Auth / Bearer Token，基于 go-mcp-common）

## MCP 工具

| 工具 | 说明 |
|------|------|
| list_fluentbit_rules | 列出所有采集规则（服务标签、日志路径、Kafka Broker/Topic、Parser、Multiline） |
| search_fluentbit_rules | 按关键词搜索规则（匹配服务名、日志路径、Topic、源文件） |
| reload_fluentbit_rules | 热重载规则文件 |

## 快速开始

### 配置文件

1. 复制示例配置文件：

```bash
cp etc/config.yaml.example etc/config.yaml
```

2. 编辑 `etc/config.yaml`，填入真实值。将 Fluent Bit ConfigMap YAML 文件放入 `etc/fb/` 目录。

```yaml
fluentbit_dir: fb

auth:
  enabled: false
  token: ""
  users: []
```

### 运行

```bash
# 构建
go build -o fluentbit-mcp-server .

# 使用 etc/config.yaml 启动（默认 stdio 模式）
./fluentbit-mcp-server -config etc/config.yaml

# 使用 etc/config.yaml 启动（HTTP 模式）
./fluentbit-mcp-server -config etc/config.yaml -transport http -addr :8083
```

## 鉴权

基于 [go-mcp-common/serverauth](https://github.com/zuoyangs/go-mcp-common) 实现：

| 方式 | 说明 |
|------|------|
| Basic Auth | 匹配 users 列表中的用户名和密码 |
| Bearer Token | 匹配全局 token 或用户级 token |
| 无认证 | enabled: false 时放行所有请求 |

## License

MIT
