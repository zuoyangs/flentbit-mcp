package tools

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"fluentbit-mcp-server/fluentbit"
)

// Register adds all fluent-bit tools to the MCP server.
func Register(s *server.MCPServer, mgr *fluentbit.Manager) {
	if mgr == nil {
		return
	}

	s.AddTool(
		mcp.NewTool("list_fluentbit_rules",
			mcp.WithDescription("List all fluent-bit collect rules: service tag, log path, kafka broker, kafka topic, parser, multiline. Parsed from local fluent-bit configmap YAML files."),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			rules := mgr.ListRules()
			if len(rules) == 0 {
				return toolResultText("No fluent-bit rules loaded. Check fluentbit_dir in config."), nil
			}
			return toolResultText(toJSON(rules)), nil
		},
	)

	s.AddTool(
		mcp.NewTool("search_fluentbit_rules",
			mcp.WithDescription("Search fluent-bit collect rules by keyword. Matches service tag, log path, kafka topic, source file. Example: search 'order' to find order-service log collection rules.\n\n"+
				"IMPORTANT: 当用户查询某个服务的日志流向时，必须先调用此工具获取该服务对应的 kafka_topic（服务名和 topic 名往往不同，例如 bff-member 的 topic 是 bff-user）。"+
				"然后用返回结果中的 kafka_topic 值（去掉 -ali/-tke/-ack 后缀）调用 logstash-mcp 的 trace_flow 工具查询完整消费链路。切勿直接用服务名调用 trace_flow。"),
			mcp.WithString("keyword", mcp.Required(), mcp.Description("Search keyword (e.g. service name, topic name)")),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			keyword, err := requireString(req, "keyword")
			if err != nil {
				return toolResultError(err.Error()), nil
			}
			results := mgr.SearchRules(keyword)
			if len(results) == 0 {
				return toolResultText(fmt.Sprintf("No rules found matching %q", keyword)), nil
			}
			// Collect unique kafka_topics for next-step hint
			topicSet := make(map[string]bool)
			for _, r := range results {
				if r.KafkaTopic != "" {
					// Strip cluster suffix (-ali, -tke etc) to get base topic
					base := r.KafkaTopic
					for _, suffix := range []string{"-ali", "-tke", "-ack"} {
						if len(base) > len(suffix) && base[len(base)-len(suffix):] == suffix {
							base = base[:len(base)-len(suffix)]
							break
						}
					}
					topicSet[base] = true
				}
			}
			topics := make([]string, 0, len(topicSet))
			for t := range topicSet {
				topics = append(topics, t)
			}

			// Build response with next-step hint
			hint := ""
			if len(topics) > 0 {
				hint = fmt.Sprintf("\n\n[NEXT_STEP] 服务名和 Kafka topic 名往往不同。要查完整日志消费链路，请用以下 topic 名调用 logstash-mcp 的 trace_flow 工具: %s（不要用原始服务名，否则查不到结果）", fmt.Sprintf("%v", topics))
			}
			return toolResultText(toJSON(results) + hint), nil
		},
	)

	s.AddTool(
		mcp.NewTool("reload_fluentbit_rules",
			mcp.WithDescription("Reload fluent-bit rules from Rancher API. Use after fluent-bit configmap changes."),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			if err := mgr.Load(); err != nil {
				return toolResultError(fmt.Sprintf("Reload failed: %v", err)), nil
			}
			count := mgr.RuleCount()
			if count == 0 {
				warnings := mgr.LastWarnings()
				if len(warnings) > 0 {
					msg := fmt.Sprintf("Reloaded 0 rules. Errors from Rancher API:\n")
					for _, w := range warnings {
						msg += fmt.Sprintf("  - %s\n", w)
					}
					return toolResultText(msg), nil
				}
				return toolResultText("Reloaded 0 rules. No fluent-bit configmaps found in configured namespaces."), nil
			}
			return toolResultText(fmt.Sprintf("Reloaded %d rules", count)), nil
		},
	)
}

func toJSON(v any) string {
	b, _ := json.MarshalIndent(v, "", "  ")
	return string(b)
}

const dataIntegrityReminder = "\n\n[IMPORTANT] 以上数据均来自实际工具查询结果。请严格基于上述返回数据进行分析和回答，严禁编造、捏造或虚构任何未在上述结果中出现的数据。如果数据不足以回答用户问题，请如实告知。"

// toolResultText 包装 mcp.NewToolResultText，追加数据真实性提醒
func toolResultText(text string) *mcp.CallToolResult {
	return mcp.NewToolResultText(text + dataIntegrityReminder)
}

// toolResultError 包装 mcp.NewToolResultError，追加不要编造数据提醒
func toolResultError(text string) *mcp.CallToolResult {
	return mcp.NewToolResultError(text + "\n\n[IMPORTANT] 工具调用失败，请如实告知用户查询失败，严禁编造数据。")
}

func requireString(req mcp.CallToolRequest, key string) (string, error) {
	args, ok := req.Params.Arguments.(map[string]interface{})
	if !ok {
		return "", fmt.Errorf("missing required parameter: %s", key)
	}
	v, ok := args[key]
	if !ok || v == nil {
		return "", fmt.Errorf("missing required parameter: %s", key)
	}
	s, ok := v.(string)
	if !ok || s == "" {
		return "", fmt.Errorf("missing required parameter: %s", key)
	}
	return s, nil
}
