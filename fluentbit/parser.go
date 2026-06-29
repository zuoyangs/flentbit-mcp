package fluentbit

import (
	"regexp"
	"strings"
)

// CollectRule represents a single fluent-bit INPUT→OUTPUT mapping.
type CollectRule struct {
	Source       string `json:"source"`
	ServiceTag  string `json:"service_tag"`
	LogPath     string `json:"log_path"`
	Parser      string `json:"parser"`
	Multiline   bool   `json:"multiline"`
	MemBufLimit string `json:"mem_buf_limit"`
	KafkaBroker string `json:"kafka_broker"`
	KafkaTopic  string `json:"kafka_topic"`
}

// ParseConfigMapData parses fluent-bit config from configmap data (in-memory).
func ParseConfigMapData(data map[string]string, source string) ([]CollectRule, error) {
	// Parse INPUT blocks
	inputConf := data["input-kubernetes.conf"]
	inputs := parseBlocks(inputConf, "INPUT")

	// Parse OUTPUT blocks from output-kafka.conf (prefer .conf over .back)
	outputConf := data["output-kafka.conf"]
	if outputConf == "" {
		outputConf = data["output-kafka.back"]
	}
	outputs := parseBlocks(outputConf, "OUTPUT")

	// Build output lookup: Match pattern → OUTPUT block
	outputMap := make(map[string]map[string]string)
	for _, o := range outputs {
		match := o["Match"]
		if match != "" {
			outputMap[match] = o
		}
	}

	var rules []CollectRule

	for _, inp := range inputs {
		tag := inp["Tag"]
		if tag == "" {
			continue
		}

		broker, topic := findMatchingOutput(tag, outputMap)

		rules = append(rules, CollectRule{
			Source:       source,
			ServiceTag:  strings.TrimSuffix(tag, ".*"),
			LogPath:     inp["Path"],
			Parser:      firstNonEmpty(inp["Parser_Firstline"], inp["Parser"]),
			Multiline:   strings.EqualFold(inp["Multiline"], "on"),
			MemBufLimit: inp["Mem_Buf_Limit"],
			KafkaBroker: broker,
			KafkaTopic:  topic,
		})
	}

	return rules, nil
}

// parseBlocks extracts [SECTION] blocks from fluent-bit INI-style config.
func parseBlocks(content, sectionName string) []map[string]string {
	if content == "" {
		return nil
	}

	marker := "[" + sectionName + "]"
	parts := strings.Split(content, marker)

	var blocks []map[string]string
	for i := 1; i < len(parts); i++ {
		block := parts[i]
		endIdx := strings.Index(block, "\n[")
		if endIdx > 0 {
			block = block[:endIdx]
		}

		kv := make(map[string]string)
		for _, line := range strings.Split(block, "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			p := splitKV(line)
			if len(p) == 2 {
				kv[p[0]] = p[1]
			}
		}
		if len(kv) > 0 {
			blocks = append(blocks, kv)
		}
	}
	return blocks
}

var kvRe = regexp.MustCompile(`^(\S+)\s+(.+)$`)

func splitKV(line string) []string {
	m := kvRe.FindStringSubmatch(line)
	if len(m) == 3 {
		return []string{m[1], strings.TrimSpace(m[2])}
	}
	return nil
}

// findMatchingOutput finds the kafka output that matches a given tag.
func findMatchingOutput(tag string, outputMap map[string]map[string]string) (broker, topic string) {
	if o, ok := outputMap[tag]; ok {
		return o["Brokers"], o["Topics"]
	}

	tagBase := strings.TrimSuffix(tag, ".*")
	for match, o := range outputMap {
		matchBase := strings.TrimSuffix(match, ".*")
		if tagBase == matchBase {
			return o["Brokers"], o["Topics"]
		}
	}

	if o, ok := outputMap["*"]; ok {
		return o["Brokers"], o["Topics"]
	}

	return "", ""
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
