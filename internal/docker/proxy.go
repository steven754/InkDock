package docker

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	xproxy "golang.org/x/net/proxy"
)

// NormalizeProxyURL 归一化并校验代理地址：支持 http/https/socks5/socks5h，
// 裸 host:port 按 http 代理处理。返回归一化后的 URL 字符串。
func NormalizeProxyURL(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", fmt.Errorf("代理地址不能为空")
	}
	if !strings.Contains(s, "://") {
		s = "http://" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", fmt.Errorf("代理地址无效：%w", err)
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "socks5", "socks5h":
	default:
		return "", fmt.Errorf("代理协议只支持 http / https / socks5，当前是 %q", u.Scheme)
	}
	if u.Hostname() == "" {
		return "", fmt.Errorf("代理地址缺少主机，如 http://192.168.1.10:7891 或 socks5://192.168.1.10:7891")
	}
	if p := u.Port(); p != "" {
		if _, err := net.LookupPort("tcp", p); err != nil {
			return "", fmt.Errorf("代理端口无效：%s", p)
		}
	}
	u.Scheme = strings.ToLower(u.Scheme)
	u.Path = strings.TrimSuffix(u.Path, "/")
	if u.Path != "" {
		return "", fmt.Errorf("代理地址不应带路径：%s", raw)
	}
	u.RawQuery = ""
	u.Fragment = ""
	return u.String(), nil
}

// MaskProxyURL 把代理 URL 里的密码打码（回显/审计用），无密码原样返回。
func MaskProxyURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.User == nil {
		return raw
	}
	if _, has := u.User.Password(); !has {
		return raw
	}
	u.User = url.UserPassword(u.User.Username(), "****")
	return strings.Replace(u.String(), "%2A%2A%2A%2A", "****", 1)
}

// ProxyHTTPClient 造一个经指定代理出网的 HTTP 客户端；proxy 为空返回默认客户端。
func ProxyHTTPClient(proxy string) (*http.Client, error) {
	if strings.TrimSpace(proxy) == "" {
		return &http.Client{}, nil
	}
	norm, err := NormalizeProxyURL(proxy)
	if err != nil {
		return nil, err
	}
	u, _ := url.Parse(norm)
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = nil
	tr.DialContext = (&net.Dialer{Timeout: 15 * time.Second}).DialContext
	switch u.Scheme {
	case "http", "https":
		tr.Proxy = http.ProxyURL(u)
	case "socks5", "socks5h":
		host := u.Host
		if u.Port() == "" {
			host = net.JoinHostPort(u.Hostname(), "1080")
		}
		var auth *xproxy.Auth
		if u.User != nil {
			pw, _ := u.User.Password()
			auth = &xproxy.Auth{User: u.User.Username(), Password: pw}
		}
		dialer, err := xproxy.SOCKS5("tcp", host, auth, &net.Dialer{Timeout: 15 * time.Second})
		if err != nil {
			return nil, fmt.Errorf("SOCKS5 代理无效：%w", err)
		}
		cd, ok := dialer.(xproxy.ContextDialer)
		if !ok {
			return nil, fmt.Errorf("SOCKS5 拨号器不支持上下文")
		}
		tr.DialContext = cd.DialContext
	}
	return &http.Client{Transport: tr}, nil
}

// TestProxy 经代理访问 Docker Hub registry 入口验证连通性。
// 返回 HTTP 状态码与耗时；401 是正常响应（未带 token），算连通。
func TestProxy(ctx context.Context, proxy string) (int, time.Duration, error) {
	client, err := ProxyHTTPClient(proxy)
	if err != nil {
		return 0, 0, err
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://registry-1.docker.io/v2/", nil)
	if err != nil {
		return 0, 0, err
	}
	start := time.Now()
	resp, err := client.Do(req)
	elapsed := time.Since(start)
	if err != nil {
		return 0, elapsed, fmt.Errorf("经代理连接 registry-1.docker.io 失败：%w", err)
	}
	defer resp.Body.Close()
	return resp.StatusCode, elapsed, nil
}
