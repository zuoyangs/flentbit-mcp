package rancher

import (
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"fluentbit-mcp-server/config"
)

// Client is a read-only Rancher API client.
type Client struct {
	Name       string
	endpoint   string
	token      string
	httpClient *http.Client
}

func NewClient(name string, cfg *config.RancherConfig) *Client {
	transport := &http.Transport{}
	if cfg.SkipTLSVerify {
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	}
	base := strings.TrimRight(cfg.Endpoint, "/")
	base = strings.TrimSuffix(base, "/v3")
	return &Client{
		Name:     name,
		endpoint: base,
		token:    cfg.Token,
		httpClient: &http.Client{
			Transport: transport,
			Timeout:   30 * time.Second,
		},
	}
}

func (c *Client) get(url string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read body: %w", err)
	}
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(body))
	}
	return body, nil
}

// ConfigMap represents a k8s ConfigMap from the Rancher API.
type ConfigMap struct {
	Metadata struct {
		Name      string `json:"name"`
		Namespace string `json:"namespace"`
	} `json:"metadata"`
	Data map[string]string `json:"data"`
}

type configMapList struct {
	Items []ConfigMap `json:"items"`
}

// ListConfigMaps lists configmaps in a namespace (read-only).
func (c *Client) ListConfigMaps(clusterID, namespace string) ([]ConfigMap, error) {
	url := fmt.Sprintf("%s/k8s/clusters/%s/api/v1/namespaces/%s/configmaps",
		c.endpoint, clusterID, namespace)

	body, err := c.get(url)
	if err != nil {
		return nil, err
	}

	var list configMapList
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, fmt.Errorf("parse configmap list: %w", err)
	}
	return list.Items, nil
}
