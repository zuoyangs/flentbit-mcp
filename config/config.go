package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/zuoyangs/go-mcp-common/serverauth"
	"gopkg.in/yaml.v3"
)

// RancherConfig 单个 Rancher 机房的配置
type RancherConfig struct {
	Endpoint      string                 `json:"endpoint"        yaml:"endpoint"`
	Token         string                 `json:"token"           yaml:"token"`
	SkipTLSVerify bool                   `json:"skip_tls_verify" yaml:"skip_tls_verify"`
	Clusters      []RancherClusterConfig `json:"clusters"        yaml:"clusters"`
}

// RancherClusterConfig 某个 Rancher 下的 k8s 集群配置
type RancherClusterConfig struct {
	Name       string   `json:"name"        yaml:"name"`
	ClusterID  string   `json:"cluster_id"  yaml:"cluster_id"`
	Namespaces []string `json:"namespaces"  yaml:"namespaces"`
}

// Config holds the top-level configuration for fluentbit-mcp-server.
type Config struct {
	Ranchers map[string]RancherConfig `json:"ranchers" yaml:"ranchers"`
	Auth     serverauth.Config        `json:"auth"     yaml:"auth"`
}

// LoadFromFile reads config from a JSON or YAML file.
func LoadFromFile(path string) (*Config, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve config path: %w", err)
	}

	data, err := os.ReadFile(absPath)
	if err != nil {
		return nil, fmt.Errorf("read config file: %w", err)
	}

	var cfg Config
	ext := strings.ToLower(filepath.Ext(absPath))
	switch ext {
	case ".yaml", ".yml":
		if err := yaml.Unmarshal(data, &cfg); err != nil {
			return nil, fmt.Errorf("parse yaml config: %w", err)
		}
	case ".json":
		if err := json.Unmarshal(data, &cfg); err != nil {
			return nil, fmt.Errorf("parse json config: %w", err)
		}
	default:
		if err := yaml.Unmarshal(data, &cfg); err != nil {
			if err2 := json.Unmarshal(data, &cfg); err2 != nil {
				return nil, fmt.Errorf("parse config: yaml=%v, json=%v", err, err2)
			}
		}
	}

	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// Validate checks the config is usable.
func (c *Config) Validate() error {
	if len(c.Ranchers) == 0 {
		return fmt.Errorf("at least one rancher must be configured")
	}
	return nil
}
