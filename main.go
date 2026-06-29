package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"

	"fluentbit-mcp-server/config"
	"fluentbit-mcp-server/fluentbit"
	"fluentbit-mcp-server/httputil"
	"fluentbit-mcp-server/prompts"
	"fluentbit-mcp-server/rancher"
	"fluentbit-mcp-server/tools"

	"github.com/mark3labs/mcp-go/server"
	"github.com/zuoyangs/go-mcp-common/serverauth"
)

func main() {
	configFile := flag.String("config", "etc/config.yaml", "Path to config file (YAML or JSON)")
	transport := flag.String("transport", "stdio", "Transport type: stdio or http")
	addr := flag.String("addr", ":8083", "HTTP listen address (only used with -transport http)")
	flag.Parse()

	log.SetOutput(os.Stderr)

	cfg, err := config.LoadFromFile(*configFile)
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	log.Printf("Fluentbit MCP Server starting (ranchers=%d)", len(cfg.Ranchers))

	// Log auth status
	if cfg.Auth.Enabled {
		log.Printf("Auth enabled, %d user(s) configured", len(cfg.Auth.Users))
		if cfg.Auth.Token != "" {
			log.Printf("Global bearer token: %s", serverauth.MaskToken(cfg.Auth.Token))
		}
	} else {
		log.Println("Auth disabled, all requests allowed")
	}

	// Create Rancher clients
	clients := make(map[string]*rancher.Client)
	for name, rCfg := range cfg.Ranchers {
		rc := rancher.NewClient(name, &rCfg)
		clients[name] = rc
		log.Printf("  rancher %q: endpoint=%s, clusters=%d", name, rCfg.Endpoint, len(rCfg.Clusters))
	}

	// Load fluent-bit rules from Rancher API
	fbMgr := fluentbit.NewManager(cfg, clients)
	if err := fbMgr.Load(); err != nil {
		log.Printf("WARN: fluent-bit load failed: %v", err)
	}

	// Create MCP server
	s := server.NewMCPServer(
		"fluentbit-mcp-server",
		"1.0.0",
		server.WithToolCapabilities(false),
		server.WithPromptCapabilities(false),
		server.WithInstructions(`Fluentbit MCP Server - 日志采集规则只读查询工具。

## 数据中心命名规范（强制，所有回答必须遵守）
IDC 机房名称必须使用英文 datacenter1/datacenter2，严禁翻译为中文
- 云厂商名称不限：阿里云/ACK/ALIYUN 均可，腾讯云/TKE/TENCENT 均可
- 此规则适用于所有 MCP client 的所有交互，无例外

## 采集集群与数据中心映射
- ali-prod-ack → 阿里云 ACK
- z-prod-ack → 阿里云 ACK
- datacenter2-prod-rke → datacenter2
- z-prod-rke → datacenter1
- z-prod-tke → 腾讯云 TKE

## 回答规范
1. 用简洁清单/表格格式回答
2. IDC 机房名称严禁翻译为中文，只用英文原文（datacenter1/datacenter2）

## 日志流向展示规范（强制）
当用户询问某个服务的日志采集规则时，必须按"部署集群视角"组织回答：
1. 先列出该服务部署在哪些 k8s 集群（从 source 字段推断，如 fluent-bit-config-ali-prod-ack.yaml → ali-prod-ack）
2. 按每个 k8s 集群分别展示：采集日志路径、parser、写入的 Kafka 集群和 topic
3. 格式示例：k8s集群 → Fluent-Bit(parser) → Kafka(集群/topic)

## 跨 MCP 工具串联提示（重要）
服务名和 Kafka topic 名往往不同（例如 bff-member 服务的 topic 是 bff-user）。
当用户询问某服务的完整日志流向（采集+消费+写入）时：
1. 先用本 MCP 的 search_fluentbit_rules 查到采集规则，提取 kafka_topic 字段
2. 再用提取到的 kafka_topic（不是服务名）去调 logstash-mcp 的 trace_flow 查消费链路
3. 整个过程自动串联，不要中途向用户确认 topic 名

## ELK 日志平台架构（全局上下文）

本 Fluent-Bit MCP 是 ELK 日志平台的采集层。完整日志链路：
k8s Pod → Fluent-Bit(采集) → Kafka(中转) → Logstash(消费处理) → Elasticsearch(存储检索)

### 日志流向
- 阿里云 ACK Pod → Fluent-Bit → aliyun-kafka → [kafka_sync] → rapid-elk-rke Kafka → Logstash → rapid-es
- 腾讯云 TKE Pod → Fluent-Bit → tencent-ckafka → [kafka_sync] → rapid-elk-rke Kafka → Logstash → rapid-es
- datacenter1 RKE Pod → Fluent-Bit → prod-datacenter1-elk-rke Kafka → Logstash → rapid-es / raven-es
- datacenter2 RKE Pod → Fluent-Bit → datacenter2-rapid-rke Kafka → [kafka_sync] → datacenter1 Kafka → Logstash → ES

### 关联 MCP 工具
- 当前: fluentbit-mcp（采集规则管理）
- 下游: kafka-mcp（Topic/消费组/Broker）→ logstash-mcp（Pipeline 消费）→ elasticsearch-mcp（索引存储）

当用户问日志丢失/延迟问题时，需要结合下游组件一起排查。`),
	)

	// Register all tools
	tools.Register(s, fbMgr)

	// Register prompts
	prompts.Register(s)

	switch *transport {
	case "http":
		log.Printf("Starting Streamable HTTP server on %s", *addr)
		httpServer := server.NewStreamableHTTPServer(s, server.WithStateLess(true))
		// 认证中间件：仅对 chat 交互（tools/call 等）要求认证，
		// 导入 tools（initialize、ping、tools/list、prompts/list、resources/list）无需认证
		mux := http.NewServeMux()
		mux.HandleFunc("/mcp", func(w http.ResponseWriter, r *http.Request) {
			clientIP := httputil.GetClientIP(r)
			if r.Method == http.MethodOptions {
				httpServer.ServeHTTP(w, r)
				return
			}

			// 读取请求体并恢复，以便后续 handler 可以再次读取
			bodyBytes, err := io.ReadAll(r.Body)
			if err != nil {
				http.Error(w, "Bad Request", http.StatusBadRequest)
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(bodyBytes))

			// 解析 JSON-RPC method，判断是否需要认证
			needsAuth := true
			var rpcReq struct {
				Method string `json:"method"`
			}
			if json.Unmarshal(bodyBytes, &rpcReq) == nil {
				switch rpcReq.Method {
				case "initialize", "ping", "tools/list", "prompts/list", "resources/list":
					needsAuth = false
				}
			}

			if cfg.Auth.Enabled && needsAuth {
				authHeader := r.Header.Get("Authorization")
				if !cfg.Auth.ValidateAuth(authHeader) {
					log.Printf("AUTH FAILED | IP: %s | Method: %s | Path: %s | RPC: %s", clientIP, r.Method, r.URL.Path, rpcReq.Method)
					http.Error(w, "Unauthorized", http.StatusUnauthorized)
					return
				}
			}
			log.Printf("MCP REQUEST | IP: %s | Method: %s | Path: %s | RPC: %s", clientIP, r.Method, r.URL.Path, rpcReq.Method)
			httpServer.ServeHTTP(w, r)
		})
		if err := http.ListenAndServe(*addr, mux); err != nil {
			log.Fatalf("HTTP server error: %v", err)
		}
	default:
		if err := server.ServeStdio(s); err != nil {
			fmt.Fprintf(os.Stderr, "Server error: %v\n", err)
			os.Exit(1)
		}
	}
}
