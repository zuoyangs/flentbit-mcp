package fluentbit

import (
	"fmt"
	"log"
	"strings"
	"sync"

	"fluentbit-mcp-server/config"
	"fluentbit-mcp-server/rancher"
)

// Manager loads and caches fluent-bit collect rules from Rancher API.
type Manager struct {
	mu           sync.RWMutex
	clients      map[string]*rancher.Client
	cfg          *config.Config
	rules        []CollectRule
	lastWarnings []string
}

func NewManager(cfg *config.Config, clients map[string]*rancher.Client) *Manager {
	return &Manager{
		clients: clients,
		cfg:     cfg,
	}
}

// Load reads fluent-bit configmaps from Rancher API.
func (m *Manager) Load() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	var all []CollectRule
	cmCount := 0
	var warnings []string

	for rancherName, rCfg := range m.cfg.Ranchers {
		client, ok := m.clients[rancherName]
		if !ok {
			warnings = append(warnings, fmt.Sprintf("[%s] no client found", rancherName))
			continue
		}
		for _, cluster := range rCfg.Clusters {
			for _, ns := range cluster.Namespaces {
				cms, err := client.ListConfigMaps(cluster.ClusterID, ns)
				if err != nil {
					msg := fmt.Sprintf("[%s/%s/%s] failed to list configmaps: %v",
						rancherName, cluster.Name, ns, err)
					log.Printf("WARN: %s", msg)
					warnings = append(warnings, msg)
					continue
				}
				for _, cm := range cms {
					log.Printf("  [%s/%s/%s] configmap: %s (keys: %v)",
						rancherName, cluster.Name, ns, cm.Metadata.Name, mapKeys(cm.Data))
					if !isFluentBitConfigMap(cm) {
						continue
					}
					source := fmt.Sprintf("%s/%s/%s/%s",
						rancherName, cluster.Name, ns, cm.Metadata.Name)
					rules, err := ParseConfigMapData(cm.Data, source)
					if err != nil {
						log.Printf("WARN: failed to parse %s: %v", source, err)
						continue
					}
					all = append(all, rules...)
					cmCount++
				}
			}
		}
	}

	m.rules = all
	m.lastWarnings = warnings
	log.Printf("Loaded %d fluent-bit collect rules from %d configmaps", len(all), cmCount)
	return nil
}

// LastWarnings returns warnings from the last Load() call.
func (m *Manager) LastWarnings() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.lastWarnings
}

// isFluentBitConfigMap checks if a configmap contains fluent-bit config data.
func isFluentBitConfigMap(cm rancher.ConfigMap) bool {
	name := strings.ToLower(cm.Metadata.Name)
	if strings.Contains(name, "fluent-bit") || strings.Contains(name, "fluentbit") {
		return true
	}
	for key := range cm.Data {
		if strings.Contains(key, "input-kubernetes") || strings.Contains(key, "output-kafka") {
			return true
		}
	}
	return false
}

// ListRules returns all loaded collect rules.
func (m *Manager) ListRules() []CollectRule {
	m.mu.RLock()
	defer m.mu.RUnlock()
	result := make([]CollectRule, len(m.rules))
	copy(result, m.rules)
	return result
}

// SearchRules searches rules by keyword.
func (m *Manager) SearchRules(keyword string) []CollectRule {
	m.mu.RLock()
	defer m.mu.RUnlock()

	kw := strings.ToLower(keyword)
	var result []CollectRule
	for _, r := range m.rules {
		if strings.Contains(strings.ToLower(r.ServiceTag), kw) ||
			strings.Contains(strings.ToLower(r.LogPath), kw) ||
			strings.Contains(strings.ToLower(r.KafkaTopic), kw) ||
			strings.Contains(strings.ToLower(r.Source), kw) {
			result = append(result, r)
		}
	}
	return result
}

// RuleCount returns the number of loaded rules.
func (m *Manager) RuleCount() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.rules)
}

func mapKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}
