package httputil

import (
	"net"
	"net/http"
	"strings"
)

// GetClientIP 获取真实客户端 IP（支持 Ingress-Nginx 跨集群场景）
func GetClientIP(r *http.Request) string {
	// 1. X-Forwarded-For: Ingress-Nginx 默认注入
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		ip := strings.Split(xff, ",")[0]
		return normalizeIP(strings.TrimSpace(ip))
	}

	// 2. X-Real-IP
	if xri := r.Header.Get("X-Real-IP"); xri != "" {
		return normalizeIP(strings.TrimSpace(xri))
	}

	// 3. Forwarded (RFC 7239)
	if fwd := r.Header.Get("Forwarded"); fwd != "" {
		if ip := parseForwardedHeader(fwd); ip != "" {
			return normalizeIP(ip)
		}
	}

	// 4. X-Original-Forwarded-For (Nginx Ingress Controller)
	if xoff := r.Header.Get("X-Original-Forwarded-For"); xoff != "" {
		ip := strings.Split(xoff, ",")[0]
		return normalizeIP(strings.TrimSpace(ip))
	}

	// 5. X-Envoy-External-Address (Istio / Envoy)
	if envoy := r.Header.Get("X-Envoy-External-Address"); envoy != "" {
		return normalizeIP(strings.TrimSpace(envoy))
	}

	// 6. RemoteAddr
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return normalizeIP(ip)
}

func parseForwardedHeader(fwd string) string {
	first := strings.Split(fwd, ",")[0]
	for _, part := range strings.Split(first, ";") {
		part = strings.TrimSpace(part)
		if strings.HasPrefix(strings.ToLower(part), "for=") {
			ip := part[4:]
			ip = strings.Trim(ip, `"`)
			ip = strings.Trim(ip, `[]`)
			if host, _, err := net.SplitHostPort(ip); err == nil {
				ip = host
			}
			return ip
		}
	}
	return ""
}

func normalizeIP(addr string) string {
	if addr == "::1" {
		return "127.0.0.1"
	}
	if ipObj := net.ParseIP(addr); ipObj != nil {
		if v4 := ipObj.To4(); v4 != nil {
			return v4.String()
		}
	}
	return addr
}
