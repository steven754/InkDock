package docker

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// 直连 registry 查 manifest digest：daemon 的 /distribution 接口经镜像加速入口
// 可能对 Docker Hub 返回 401（openresty），此时由墨舱进程自己直连仓库兜底。
// HEAD 返回的 Docker-Content-Digest 是索引（manifest list）digest，
// 与本地 RepoDigest 同为索引 digest，可直接比较。

const manifestAccept = "application/vnd.oci.image.index.v1+json, " +
	"application/vnd.docker.distribution.manifest.list.v2+json, " +
	"application/vnd.oci.image.manifest.v1+json, " +
	"application/vnd.docker.distribution.manifest.v2+json"

// parseRegistryRef 把镜像引用拆成 registry 基础地址、仓库名、标签。
// Docker Hub 默认 registry-1.docker.io，官方镜像补 library/ 前缀。
func parseRegistryRef(ref string) (base, repo, tag string) {
	name, tag, _ := SplitRef(ref)
	server := RegistryServer(ref)
	switch server {
	case "", "docker.io", "index.docker.io", "registry-1.docker.io":
		repo = name
		for _, p := range []string{"docker.io/", "index.docker.io/", "registry-1.docker.io/"} {
			repo = strings.TrimPrefix(repo, p)
		}
		if !strings.Contains(repo, "/") {
			repo = "library/" + repo
		}
		return "https://registry-1.docker.io", repo, tag
	default:
		repo = strings.TrimPrefix(name, server+"/")
		scheme := "https"
		host := server
		if i := strings.LastIndex(host, ":"); i > 0 {
			host = host[:i]
		}
		if host == "localhost" || host == "127.0.0.1" || host == "::1" {
			scheme = "http"
		}
		return scheme + "://" + server, repo, tag
	}
}

// IsDockerHubRef 判断引用是否属于 Docker Hub（无 registry 前缀或 docker.io 系）。
func IsDockerHubRef(ref string) bool {
	switch RegistryServer(ref) {
	case "", "docker.io", "index.docker.io", "registry-1.docker.io":
		return true
	}
	return false
}

// NormalizeMirrorURL 把 daemon /info 里配置的镜像加速地址归一化为基础 URL：
// 可能是 "https://host"、"https://host/" 或裸 "host[:port]"；localhost 用 http。
// 无法识别返回空串。
func NormalizeMirrorURL(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if !strings.Contains(s, "://") {
		host := s
		if i := strings.Index(host, "/"); i >= 0 {
			host = host[:i]
		}
		if j := strings.LastIndex(host, ":"); j > 0 {
			host = host[:j]
		}
		scheme := "https"
		if host == "localhost" || host == "127.0.0.1" || host == "::1" {
			scheme = "http"
		}
		s = scheme + "://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return ""
	}
	return strings.TrimSuffix(s, "/")
}

// ParseRegistryMirrors 从 /info 的 RegistryConfig.Mirrors 原始列表归一化+去重。
func ParseRegistryMirrors(raw []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range raw {
		n := NormalizeMirrorURL(m)
		if n == "" || seen[n] {
			continue
		}
		seen[n] = true
		out = append(out, n)
	}
	return out
}

// DirectDigest 直连 registry 查询 tag 当前的 manifest digest（不拉取）。
// username/password 为已配置的仓库凭据（可空，匿名 token）。
// Docker Hub 直连在 NAS 上常超时（auth.docker.io TLS 握手超时 / registry-1 EOF），
// 只作兜底链最后一站，超时缩到 5s 避免拖慢整批检查。
func DirectDigest(ctx context.Context, ref, username, password string) (string, error) {
	return DirectDigestProxy(ctx, ref, username, password, "")
}

// DirectDigestProxy 同 DirectDigest，但经指定代理出网（proxy 为空即直连）。
// 走代理时 Docker Hub 不再缩短超时：代理通路本就是为绕开直连不通而设。
func DirectDigestProxy(ctx context.Context, ref, username, password, proxy string) (string, error) {
	base, repo, tag := parseRegistryRef(ref)
	timeout := 15 * time.Second
	if proxy == "" && IsDockerHubRef(ref) {
		timeout = 5 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	client, err := ProxyHTTPClient(proxy)
	if err != nil {
		return "", err
	}
	return directDigestAtClient(ctx, client, base, repo, tag, username, password)
}

// MirrorDigest 经镜像加速站查询 Docker Hub 镜像 tag 的 manifest digest。
// 加速站走与官方相同的 token+HEAD manifest 流程，返回索引 digest。
func MirrorDigest(ctx context.Context, mirror, ref, username, password string) (string, error) {
	return MirrorDigestProxy(ctx, mirror, ref, username, password, "")
}

// MirrorDigestProxy 同 MirrorDigest，但经指定代理出网。
func MirrorDigestProxy(ctx context.Context, mirror, ref, username, password, proxy string) (string, error) {
	base := NormalizeMirrorURL(mirror)
	if base == "" {
		return "", fmt.Errorf("镜像加速地址无效：%s", mirror)
	}
	_, repo, tag := parseRegistryRef(ref)
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	client, err := ProxyHTTPClient(proxy)
	if err != nil {
		return "", err
	}
	return directDigestAtClient(ctx, client, base, repo, tag, username, password)
}

func directDigestAt(ctx context.Context, base, repo, tag, username, password string) (string, error) {
	return directDigestAtClient(ctx, &http.Client{}, base, repo, tag, username, password)
}

func directDigestAtClient(ctx context.Context, client *http.Client, base, repo, tag, username, password string) (string, error) {
	manifestURL := base + "/v2/" + repo + "/manifests/" + url.PathEscape(tag)

	head := func(token string) (*http.Response, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodHead, manifestURL, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", manifestAccept)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		return client.Do(req)
	}

	resp, err := head("")
	if err != nil {
		return "", fmt.Errorf("直连仓库失败：%w", err)
	}
	if resp.StatusCode == http.StatusUnauthorized {
		challenge := resp.Header.Get("WWW-Authenticate")
		resp.Body.Close()
		token, err := fetchRegistryToken(ctx, client, challenge, repo, username, password)
		if err != nil {
			return "", err
		}
		resp, err = head(token)
		if err != nil {
			return "", fmt.Errorf("直连仓库失败：%w", err)
		}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		msg := strings.TrimSpace(string(body))
		if msg != "" {
			return "", fmt.Errorf("直连仓库返回 %s：%s", resp.Status, msg)
		}
		return "", fmt.Errorf("直连仓库返回 %s", resp.Status)
	}
	digest := resp.Header.Get("Docker-Content-Digest")
	if digest == "" {
		return "", fmt.Errorf("直连仓库未返回 Docker-Content-Digest")
	}
	return digest, nil
}

var authParamRe = regexp.MustCompile(`(\w+)="([^"]*)"`)

// fetchRegistryToken 按 WWW-Authenticate 的 realm/service/scope 取 token；
// 有仓库凭据时带 basic auth，否则匿名。
func fetchRegistryToken(ctx context.Context, client *http.Client, challenge, repo, username, password string) (string, error) {
	params := map[string]string{}
	for _, m := range authParamRe.FindAllStringSubmatch(challenge, -1) {
		params[m[1]] = m[2]
	}
	realm := params["realm"]
	if realm == "" {
		return "", fmt.Errorf("直连仓库 401 且无 token realm（WWW-Authenticate: %s）", challenge)
	}
	u, err := url.Parse(realm)
	if err != nil {
		return "", fmt.Errorf("直连仓库 token 地址无效：%w", err)
	}
	q := u.Query()
	if params["service"] != "" {
		q.Set("service", params["service"])
	}
	scope := params["scope"]
	if scope == "" {
		scope = "repository:" + repo + ":pull"
	}
	q.Set("scope", scope)
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", err
	}
	if username != "" {
		req.SetBasicAuth(username, password)
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("直连仓库取 token 失败：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return "", fmt.Errorf("直连仓库取 token 返回 %s：%s", resp.Status, strings.TrimSpace(string(body)))
	}
	var out struct {
		Token       string `json:"token"`
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", fmt.Errorf("直连仓库 token 解析失败：%w", err)
	}
	if out.Token != "" {
		return out.Token, nil
	}
	if out.AccessToken != "" {
		return out.AccessToken, nil
	}
	return "", fmt.Errorf("直连仓库 token 为空")
}
