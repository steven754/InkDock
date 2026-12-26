package docker

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// DoH 带额外请求头（如 X-Registry-Auth）的 API 请求。
func (c *Client) DoH(ctx context.Context, method, path string, body any, headers map[string]string) (*http.Response, error) {
	var rdr io.Reader
	if body != nil {
		switch b := body.(type) {
		case io.Reader:
			rdr = b
		case []byte:
			rdr = bytes.NewReader(b)
		default:
			data, err := json.Marshal(body)
			if err != nil {
				return nil, err
			}
			rdr = bytes.NewReader(data)
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base()+"/"+apiVersion+path, rdr)
	if err != nil {
		return nil, err
	}
	if body != nil {
		if _, isReader := body.(io.Reader); !isReader {
			if _, isBytes := body.([]byte); !isBytes {
				req.Header.Set("Content-Type", "application/json")
			}
		}
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("连接 Docker 失败（socket %s）：%w。请确认 Docker 服务已启动", c.SocketPath, err)
	}
	return resp, nil
}

func (c *Client) jsonH(ctx context.Context, method, path string, body, out any, headers map[string]string) error {
	resp, err := c.DoH(ctx, method, path, body, headers)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if resp.StatusCode >= 300 {
		var e struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(data, &e)
		if e.Message != "" {
			return fmt.Errorf("Docker: %s", e.Message)
		}
		return fmt.Errorf("Docker 返回 %s: %s", resp.Status, strings.TrimSpace(string(data)))
	}
	if out != nil && len(data) > 0 {
		return json.Unmarshal(data, out)
	}
	return nil
}

// RegistryAuthHeader 生成 X-Registry-Auth 头值。
func RegistryAuthHeader(username, password, server string) string {
	data, _ := json.Marshal(map[string]string{
		"username": username, "password": password, "serveraddress": server,
	})
	return base64.URLEncoding.EncodeToString(data)
}

// SplitRef 拆镜像引用为 name/tag；digest 引用返回 digest 非空。
func SplitRef(ref string) (name, tag, digest string) {
	ref = strings.TrimSpace(ref)
	if i := strings.Index(ref, "@"); i >= 0 {
		return ref[:i], "", ref[i+1:]
	}
	if i := strings.LastIndex(ref, ":"); i > strings.LastIndex(ref, "/") && i >= 0 {
		return ref[:i], ref[i+1:], ""
	}
	return ref, "latest", ""
}

// RegistryServer 从镜像引用推断 registry 地址（Docker Hub 返回空）。
func RegistryServer(ref string) string {
	name, _, _ := SplitRef(ref)
	first := name
	if i := strings.Index(name, "/"); i >= 0 {
		first = name[:i]
	} else {
		return ""
	}
	if strings.Contains(first, ".") || strings.Contains(first, ":") || first == "localhost" {
		return first
	}
	return ""
}

type Distribution struct {
	Descriptor struct {
		Digest string `json:"digest"`
	} `json:"Descriptor"`
}

// DistributionDigest 查询 registry 上该 tag 当前的 manifest digest（不拉取）。
func (c *Client) DistributionDigest(ctx context.Context, ref, authHeader string) (string, error) {
	headers := map[string]string{}
	if authHeader != "" {
		headers["X-Registry-Auth"] = authHeader
	}
	var d Distribution
	// distribution 接口的 name 需 URL 编码但保留斜杠层级用 PathEscape 逐段
	name, tag, _ := SplitRef(ref)
	full := name + ":" + tag
	escaped := strings.ReplaceAll(url.PathEscape(full), "%2F", "/")
	if err := c.jsonH(ctx, "GET", "/distribution/"+escaped+"/json", nil, &d, headers); err != nil {
		return "", err
	}
	if d.Descriptor.Digest == "" {
		return "", fmt.Errorf("registry 未返回 digest")
	}
	return d.Descriptor.Digest, nil
}

// PullAuth 带仓库凭据拉取，进度 JSON 行写入 w；流内 error 视为失败。
func (c *Client) PullAuth(ctx context.Context, ref, authHeader string, w io.Writer) error {
	name, tag, digest := SplitRef(ref)
	p := url.Values{"fromImage": {name}}
	if digest != "" {
		p.Set("tag", digest)
	} else {
		p.Set("tag", tag)
	}
	headers := map[string]string{}
	if authHeader != "" {
		headers["X-Registry-Auth"] = authHeader
	}
	resp, err := c.DoH(ctx, "POST", "/images/create?"+p.Encode(), nil, headers)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		data, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("Docker 返回 %s: %s", resp.Status, strings.TrimSpace(string(data)))
	}
	dec := json.NewDecoder(resp.Body)
	for {
		var line struct {
			Status string `json:"status"`
			ID     string `json:"id"`
			Error  string `json:"error"`
		}
		if err := dec.Decode(&line); err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
		if w != nil {
			data, _ := json.Marshal(line)
			_, _ = w.Write(append(data, '\n'))
		}
		if line.Error != "" {
			return fmt.Errorf("拉取失败：%s", line.Error)
		}
	}
}

// ImageDigests 返回本地镜像的 RepoDigests 中的 digest 集合。
func (c *Client) ImageDigests(ctx context.Context, imageRefOrID string) ([]string, error) {
	raw, err := c.InspectImage(ctx, imageRefOrID)
	if err != nil {
		return nil, err
	}
	var insp struct {
		RepoDigests []string `json:"RepoDigests"`
		RepoTags    []string `json:"RepoTags"`
	}
	if err := json.Unmarshal(raw, &insp); err != nil {
		return nil, err
	}
	var out []string
	for _, rd := range insp.RepoDigests {
		if i := strings.Index(rd, "@"); i >= 0 {
			out = append(out, rd[i+1:])
		}
	}
	return out, nil
}

func (c *Client) SearchImages(ctx context.Context, term string) (json.RawMessage, error) {
	return c.RawJSON(ctx, "/images/search?term="+url.QueryEscape(term)+"&limit=25")
}

func (c *Client) TagImage(ctx context.Context, id, repo, tag string) error {
	p := url.Values{"repo": {repo}, "tag": {tag}}
	return c.JSON(ctx, "POST", "/images/"+url.PathEscape(id)+"/tag?"+p.Encode(), nil, nil)
}

func (c *Client) PushImage(ctx context.Context, ref, authHeader string, w io.Writer) error {
	name, tag, _ := SplitRef(ref)
	escaped := strings.ReplaceAll(url.PathEscape(name), "%2F", "/")
	headers := map[string]string{}
	if authHeader != "" {
		headers["X-Registry-Auth"] = authHeader
	}
	resp, err := c.DoH(ctx, "POST", "/images/"+escaped+"/push?tag="+url.QueryEscape(tag), nil, headers)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		data, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("Docker 返回 %s: %s", resp.Status, strings.TrimSpace(string(data)))
	}
	dec := json.NewDecoder(resp.Body)
	for {
		var line struct {
			Status string `json:"status"`
			Error  string `json:"error"`
		}
		if err := dec.Decode(&line); err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
		if w != nil {
			data, _ := json.Marshal(line)
			_, _ = w.Write(append(data, '\n'))
		}
		if line.Error != "" {
			return fmt.Errorf("推送失败：%s", line.Error)
		}
	}
}

func (c *Client) ImageHistory(ctx context.Context, id string) (json.RawMessage, error) {
	return c.RawJSON(ctx, "/images/"+url.PathEscape(id)+"/history")
}

// ExportImage 返回镜像 tar 流。
func (c *Client) ExportImage(ctx context.Context, id string) (io.ReadCloser, error) {
	resp, err := c.Do(ctx, "GET", "/images/"+url.PathEscape(id)+"/get", nil)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		data, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return nil, fmt.Errorf("Docker 返回 %s: %s", resp.Status, strings.TrimSpace(string(data)))
	}
	return resp.Body, nil
}

// ImportImage 导入镜像 tar 流，进度写入 w。
func (c *Client) ImportImage(ctx context.Context, tarStream io.Reader, w io.Writer) error {
	resp, err := c.DoH(ctx, "POST", "/images/load?quiet=false", tarStream,
		map[string]string{"Content-Type": "application/x-tar"})
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		data, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("Docker 返回 %s: %s", resp.Status, strings.TrimSpace(string(data)))
	}
	_, err = io.Copy(w, resp.Body)
	return err
}

// BuildImage 用 Dockerfile 文本构建镜像（上下文 tar 内存生成）。
func (c *Client) BuildImage(ctx context.Context, dockerfile, tag string, w io.Writer) error {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	_ = tw.WriteHeader(&tar.Header{Name: "Dockerfile", Mode: 0o644, Size: int64(len(dockerfile))})
	_, _ = tw.Write([]byte(dockerfile))
	_ = tw.Close()
	p := url.Values{"t": {tag}, "dockerfile": {"Dockerfile"}, "rm": {"true"}}
	resp, err := c.DoH(ctx, "POST", "/build?"+p.Encode(), &buf,
		map[string]string{"Content-Type": "application/x-tar"})
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		data, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("Docker 返回 %s: %s", resp.Status, strings.TrimSpace(string(data)))
	}
	dec := json.NewDecoder(resp.Body)
	for {
		var line struct {
			Stream string `json:"stream"`
			Error  string `json:"error"`
		}
		if err := dec.Decode(&line); err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
		if w != nil && line.Stream != "" {
			_, _ = io.WriteString(w, line.Stream)
		}
		if line.Error != "" {
			return fmt.Errorf("构建失败：%s", line.Error)
		}
	}
}

// ExportContainer 返回容器文件系统 tar 流。
func (c *Client) ExportContainer(ctx context.Context, id string) (io.ReadCloser, error) {
	resp, err := c.Do(ctx, "GET", "/containers/"+url.PathEscape(id)+"/export", nil)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		data, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return nil, fmt.Errorf("Docker 返回 %s: %s", resp.Status, strings.TrimSpace(string(data)))
	}
	return resp.Body, nil
}

func (c *Client) CommitContainer(ctx context.Context, id, repo, tag string) error {
	p := url.Values{"container": {id}, "repo": {repo}, "tag": {tag}}
	return c.JSON(ctx, "POST", "/commit?"+p.Encode(), map[string]any{}, nil)
}

func (c *Client) InspectVolume(ctx context.Context, name string) (json.RawMessage, error) {
	return c.RawJSON(ctx, "/volumes/"+url.PathEscape(name))
}

func (c *Client) NetworkConnect(ctx context.Context, networkID, containerID string) error {
	return c.JSON(ctx, "POST", "/networks/"+url.PathEscape(networkID)+"/connect",
		map[string]any{"Container": containerID}, nil)
}

func (c *Client) NetworkDisconnect(ctx context.Context, networkID, containerID string) error {
	return c.JSON(ctx, "POST", "/networks/"+url.PathEscape(networkID)+"/disconnect",
		map[string]any{"Container": containerID, "Force": true}, nil)
}

// Prune 清理类接口：kind = containers/images/volumes/networks/build/system
func (c *Client) Prune(ctx context.Context, kind string) (json.RawMessage, error) {
	var raw json.RawMessage
	var path string
	switch kind {
	case "containers":
		path = "/containers/prune"
	case "images":
		path = "/images/prune?filters=" + url.QueryEscape(`{"dangling":["false"]}`)
	case "volumes":
		path = "/volumes/prune"
	case "networks":
		path = "/networks/prune"
	case "build":
		path = "/build/prune"
	default:
		return nil, fmt.Errorf("未知清理类型 %s", kind)
	}
	err := c.JSON(ctx, "POST", path, nil, &raw)
	return raw, err
}

// AuthRegistry 验证仓库凭据（/auth）。
func (c *Client) AuthRegistry(ctx context.Context, username, password, server string) error {
	return c.JSON(ctx, "POST", "/auth", map[string]string{
		"username": username, "password": password, "serveraddress": server,
	}, nil)
}
