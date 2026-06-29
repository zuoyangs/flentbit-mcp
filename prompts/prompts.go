package prompts

import (
	"context"
	"fmt"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

var promptQueryServiceCollection = mcp.NewPrompt("query_service_log_collection",
	mcp.WithPromptDescription("查询某个服务的日志采集规则和完整日志流向。会自动处理服务名与 topic 名不同的情况。"),
	mcp.WithArgument("service_name",
		mcp.RequiredArgument(),
		mcp.ArgumentDescription("服务名称，例如 bff-member、order-service"),
	),
)

func queryServiceCollectionHandler(_ context.Context, gpr mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
	serviceName, ok := gpr.Params.Arguments["service_name"]
	if !ok || serviceName == "" {
		return nil, fmt.Errorf("service_name param is required")
	}

	instruction := fmt.Sprintf(`请帮我查询 %s 服务的日志采集规则和完整日志流向，按以下步骤执行：

## 执行步骤（严格按顺序）

第一步：调用 fluentbit-mcp 的 search_fluentbit_rules 工具，参数 keyword="%s"
- 从返回结果中提取 kafka_topic 字段（服务名和 topic 名往往不同，例如 bff-member 的 topic 是 bff-user）
- 记录 source 字段判断服务部署在哪些 k8s 集群

第二步：用第一步提取到的 kafka_topic（去掉 -ali/-tke/-ack 后缀得到 base topic）调用 logstash-mcp 的 trace_flow 工具
- 必须用 kafka_topic 的值，不要用原始服务名 "%s"

第三步：按"部署集群视角"组织回答
- 先列出服务部署在哪些 k8s 集群
- 按每个集群展示：k8s集群 → Fluent-Bit → Kafka(集群/topic) → Logstash(集群/pipeline) → ES(集群/index)

## 命名规范
- IDC 机房名称必须用英文：datacenter1/datacenter2，严禁翻译为中文
- kafka_sync 管道描述为"跨机房 Kafka 同步"`, serviceName, serviceName, serviceName)

	return mcp.NewGetPromptResult(
		fmt.Sprintf("查询 %s 服务的日志采集和流向", serviceName),
		[]mcp.PromptMessage{
			{
				Role:    mcp.RoleUser,
				Content: mcp.NewTextContent(instruction),
			},
		},
	), nil
}

// Register adds all prompts to the MCP server.
func Register(s *server.MCPServer) {
	s.AddPrompt(promptQueryServiceCollection, queryServiceCollectionHandler)
	s.AddPrompt(promptCollectionOverview, collectionOverviewHandler)
	s.AddPrompt(promptCollectionRuleAudit, collectionRuleAuditHandler)
	s.AddPrompt(promptServiceLogMissing, serviceLogMissingHandler)
	s.AddPrompt(promptFluentbitCapacityMgmt, fluentbitCapacityMgmtHandler)
	s.AddPrompt(promptFluentbitPerformance, fluentbitPerformanceHandler)
}

// ===== 2. 集群采集规则总览 =====
var promptCollectionOverview = mcp.NewPrompt("fluentbit_collection_overview",
	mcp.WithPromptDescription("查看指定 k8s 集群的所有 Fluent-Bit 日志采集规则总览：列出所有采集的服务、日志路径、Parser、目标 Kafka Topic。用于采集规则审计和集群日志覆盖率检查。"),
	mcp.WithArgument("k8s_cluster",
		mcp.RequiredArgument(),
		mcp.ArgumentDescription("k8s 集群名称，如 ali-prod-ack、z-prod-tke、z-prod-rke"),
	),
)

func collectionOverviewHandler(_ context.Context, gpr mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
	cluster := gpr.Params.Arguments["k8s_cluster"]

	instruction := fmt.Sprintf(`请列出 k8s 集群 %s 的所有 Fluent-Bit 日志采集规则。

## 执行步骤

**第一步：查询采集规则**
调用 list_fluentbit_rules（source="%s"）或 search_fluentbit_rules（keyword="%s"）
获取该集群下所有的采集规则

**第二步：整理输出**
按表格格式展示所有采集规则

## 输出格式
| 服务/日志路径 | Parser | Kafka Topic | 备注 |
|-------------|--------|-------------|------|
| /var/log/xxx | json | topic-name | ... |

## 命名规范
IDC 机房名称必须用英文：datacenter1/datacenter2`, cluster, cluster, cluster)

	return mcp.NewGetPromptResult(
		fmt.Sprintf("k8s 集群 %s 采集规则总览", cluster),
		[]mcp.PromptMessage{{Role: mcp.RoleUser, Content: mcp.NewTextContent(instruction)}},
	), nil
}

// ===== 3. 采集规则审计 =====
var promptCollectionRuleAudit = mcp.NewPrompt("fluentbit_collection_rule_audit",
	mcp.WithPromptDescription("Fluent-Bit 采集规则审计：检查某个服务在所有 k8s 集群中的采集规则一致性，发现配置遗漏或不一致的问题。"),
	mcp.WithArgument("service_name",
		mcp.RequiredArgument(),
		mcp.ArgumentDescription("服务名称"),
	),
)

func collectionRuleAuditHandler(_ context.Context, gpr mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
	service := gpr.Params.Arguments["service_name"]

	instruction := fmt.Sprintf(`请审计服务 %s 在所有 k8s 集群中的 Fluent-Bit 采集规则一致性。

## 执行步骤

**第一步：查询所有集群的采集规则**
调用 search_fluentbit_rules（keyword="%s"）
获取该服务在所有 k8s 集群中的采集规则

**第二步：对比分析**
对比各集群的采集规则，检查：
- 日志路径是否一致
- Parser 是否一致
- Kafka Topic 是否正确（云上集群应写入云上 Kafka，IDC 集群应写入 IDC Kafka）
- 是否有集群遗漏了该服务的采集规则

## 输出格式
| k8s 集群 | 日志路径 | Parser | Kafka Topic | 状态 |
|---------|---------|--------|-------------|------|
| ali-prod-ack | /var/log/xxx | json | topic-ali | ✅ |
| z-prod-tke | /var/log/xxx | json | topic-tke | ✅ |
| z-prod-rke | - | - | - | ❌ 缺失 |

## 命名规范
IDC 机房名称必须用英文：datacenter1/datacenter2`, service, service)

	return mcp.NewGetPromptResult(
		fmt.Sprintf("服务 %s 采集规则审计", service),
		[]mcp.PromptMessage{{Role: mcp.RoleUser, Content: mcp.NewTextContent(instruction)}},
	), nil
}

// ===== 4. 服务日志丢失快速排查 =====
var promptServiceLogMissing = mcp.NewPrompt("fluentbit_service_log_missing",
	mcp.WithPromptDescription("服务日志丢失快速排查：从采集层开始，检查 Fluent-Bit 规则是否存在、Kafka Topic 是否有数据，联动下游 MCP 逐层排查。"),
	mcp.WithArgument("service_name",
		mcp.RequiredArgument(),
		mcp.ArgumentDescription("丢失日志的服务名称"),
	),
	mcp.WithArgument("k8s_cluster",
		mcp.ArgumentDescription("服务所在的 k8s 集群（可选，不填则检查所有集群）"),
	),
)

func serviceLogMissingHandler(_ context.Context, gpr mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
	service := gpr.Params.Arguments["service_name"]
	cluster := gpr.Params.Arguments["k8s_cluster"]

	clusterHint := "所有集群"
	if cluster != "" {
		clusterHint = cluster
	}

	instruction := fmt.Sprintf(`服务 %s（%s）的日志丢失，请从采集层开始排查。

## 排查步骤

**第一步：检查采集规则**
调用 search_fluentbit_rules（keyword="%s"）
- 确认该服务是否有采集规则
- 确认采集规则的日志路径、Parser、Kafka Topic 是否正确
- 提取 kafka_topic 字段

**第二步：检查 Kafka 数据**
用提取到的 kafka_topic，建议用户通过 kafka-mcp 检查：
- Topic 是否存在
- Offset 是否在增长（有数据写入）
- 消费组是否有积压

**第三步：检查下游**
建议用户通过 logstash-mcp 的 trace_flow 检查消费链路
建议用户通过 elasticsearch-mcp 检查目标索引

## 输出要求
1. 采集规则检查结果
2. 可能的问题原因
3. 下一步排查建议（指明应该用哪个 MCP 的哪个工具）

## 命名规范
IDC 机房名称必须用英文：datacenter1/datacenter2`, service, clusterHint, service)

	return mcp.NewGetPromptResult(
		fmt.Sprintf("服务 %s 日志丢失排查", service),
		[]mcp.PromptMessage{{Role: mcp.RoleUser, Content: mcp.NewTextContent(instruction)}},
	), nil
}

// ===== 5. Fluent-Bit 容量管理 =====
var promptFluentbitCapacityMgmt = mcp.NewPrompt("fluentbit_capacity_management",
	mcp.WithPromptDescription("Fluent-Bit 采集容量管理分析：评估各 k8s 集群的日志采集规则数量、采集的 Topic 数量、日志流量分布，给出采集层的容量规划建议。"),
	mcp.WithArgument("k8s_cluster",
		mcp.ArgumentDescription("k8s 集群名称（可选，不填则分析所有集群）"),
	),
)

func fluentbitCapacityMgmtHandler(_ context.Context, gpr mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
	cluster := gpr.Params.Arguments["k8s_cluster"]

	clusterHint := "所有 k8s 集群"
	if cluster != "" {
		clusterHint = cluster
	}

	instruction := fmt.Sprintf(`请对 Fluent-Bit 采集层进行容量管理分析，范围：%s。

## 核心方法论

### Fluent-Bit 容量模型
- Fluent-Bit 以 DaemonSet 部署，每个 k8s 节点一个实例
- 单实例内存: 建议 128-256MB（取决于 buffer 配置和日志量）
- 采集规则数: 每个 ConfigMap 中的 INPUT/FILTER/OUTPUT 段
- 关键瓶颈: 内存 buffer 溢出 → 日志丢失

### 容量计算

  单节点日志量 = 节点上 Pod 数 x 平均 Pod 日志速率
  Fluent-Bit 内存需求 = 基础内存 + buffer_size x 活跃 INPUT 数
  Kafka 写入吞吐 = 各 INPUT 的日志速率之和

## 数据采集步骤

**第一步：采集规则统计**
调用 list_fluentbit_rules 或 search_fluentbit_rules
统计各 k8s 集群的采集规则数量、涉及的 Kafka Topic 数量

**第二步：按集群分组**
将采集规则按 source（k8s 集群）分组
统计每个集群采集了多少服务、写入多少 Kafka Topic

**第三步：评估下游容量（联动建议）**
建议用户通过 kafka-mcp 检查各 Topic 的流量和存储
建议用户通过 logstash-mcp 检查消费 Pipeline 的处理能力

## 输出格式

### 采集规则统计
| k8s 集群 | 采集规则数 | Kafka Topic 数 | 目标 Kafka 集群 |
|---------|-----------|---------------|---------------|

### 容量评估
| 维度 | 当前值 | 建议 |
|------|--------|------|
| 总采集规则数 | X | - |
| 涉及 Kafka Topic 数 | Y | - |
| 跨机房同步 Topic 数 | Z | 关注同步延迟 |

### 风险项
- 采集规则过多的集群（可能导致 Fluent-Bit 内存压力）
- 写入同一 Kafka Topic 的多个采集规则（可能导致 Topic 流量过大）
- 缺少采集规则的服务（日志盲区）

### 优化建议
1. 合并相似的采集规则（减少 INPUT 数量）
2. 调整 buffer 配置（Mem_Buf_Limit）
3. 高流量服务考虑独立 Kafka Topic

## 命名规范
IDC 机房名称必须用英文：datacenter1/datacenter2`, clusterHint)

	return mcp.NewGetPromptResult(
		fmt.Sprintf("Fluent-Bit 容量管理 - %s", clusterHint),
		[]mcp.PromptMessage{{Role: mcp.RoleUser, Content: mcp.NewTextContent(instruction)}},
	), nil
}

// ===== 6. Fluent-Bit 性能分析 =====
var promptFluentbitPerformance = mcp.NewPrompt("fluentbit_performance_analysis",
	mcp.WithPromptDescription("Fluent-Bit 采集性能分析：从采集规则配置、Parser 效率、Kafka 写入成功率、日志丢失风险等维度分析采集层性能，给出优化建议。"),
	mcp.WithArgument("service_name",
		mcp.ArgumentDescription("服务名称（可选，不填则分析全局）"),
	),
)

func fluentbitPerformanceHandler(_ context.Context, gpr mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
	service := gpr.Params.Arguments["service_name"]

	serviceHint := "全局"
	searchParam := ""
	if service != "" {
		serviceHint = "服务 " + service
		searchParam = service
	}

	instruction := fmt.Sprintf(`请对 Fluent-Bit 采集层进行性能分析，范围：%s。

## 性能瓶颈排查优先级
1. 日志丢失 → buffer 溢出或 Kafka 写入失败
2. 日志延迟 → Parser 耗时高或 Kafka 写入慢
3. 日志格式错误 → Parser 配置不匹配
4. 采集遗漏 → 采集规则缺失或路径不匹配

## 数据采集步骤

**第一步：采集规则检查**
调用 search_fluentbit_rules（keyword="%s"）
检查：
- 日志路径是否正确（Path 配置）
- Parser 是否匹配日志格式（json/regex/logfmt）
- Kafka Topic 配置是否正确
- 是否有多个规则采集同一日志（重复采集）

**第二步：跨集群一致性**
检查同一服务在不同 k8s 集群中的采集规则是否一致
不一致可能导致部分集群的日志丢失

**第三步：下游验证（联动建议）**
建议用户通过 kafka-mcp 检查：
- Topic 是否有数据写入（Offset 增长）
- 消息速率是否与预期匹配
建议用户通过 elasticsearch-mcp 检查：
- 目标索引是否有文档写入

## 输出格式

### 采集规则评估
| k8s 集群 | 日志路径 | Parser | Kafka Topic | 状态 |
|---------|---------|--------|-------------|------|

### 性能风险项
| 风险 | 描述 | 影响 | 建议 |
|------|------|------|------|
| buffer 溢出 | Mem_Buf_Limit 过小 | 日志丢失 | 调大 buffer |
| Parser 不匹配 | 日志格式变更 | 解析失败 | 更新 Parser |
| 重复采集 | 多规则匹配同一日志 | 数据重复 | 合并规则 |

### 优化建议
| 优化项 | 操作 | 效果 | 风险 |
|--------|------|------|------|
| 调大 buffer | Mem_Buf_Limit=10MB | 减少丢失 | 内存增加 |
| 优化 Parser | json→直接转发 | 减少 CPU | 低 |
| 启用 retry | Retry_Limit=3 | 提高可靠性 | 延迟增加 |

## 命名规范
IDC 机房名称必须用英文：datacenter1/datacenter2`, serviceHint, searchParam)

	return mcp.NewGetPromptResult(
		fmt.Sprintf("Fluent-Bit 性能分析 - %s", serviceHint),
		[]mcp.PromptMessage{{Role: mcp.RoleUser, Content: mcp.NewTextContent(instruction)}},
	), nil
}
