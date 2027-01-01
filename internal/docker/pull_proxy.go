package docker

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// 经代理拉取：Docker daemon 的拉取不受应用内代理配置影响（daemon 独立进程、
// 拉取接口无代理参数），所以启用代理时由墨舱自己经代理从 registry 下载
// manifest + 配置 + 各层，组装成 docker save 格式 tar 后经 /images/load 导入。
// 返回仓库索引 digest（供更新检查对比；load 不写 RepoDigest）。

type registryClient struct {
	client   *http.Client
	base     string
	repo     string
	username string
	password string
	token    string
}

func (rc *registryClient) get(ctx context.Context, path, accept string) (*http.Response, error) {
	do := func() (*http.Response, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rc.base+path, nil)
		if err != nil {
			return nil, err
		}
		if accept != "" {
			req.Header.Set("Accept", accept)
		}
		if rc.token != "" {
			req.Header.Set("Authorization", "Bearer "+rc.token)
		}
		return rc.client.Do(req)
	}
	resp, err := do()
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusUnauthorized && rc.token == "" {
		challenge := resp.Header.Get("WWW-Authenticate")
		resp.Body.Close()
		token, err := fetchRegistryToken(ctx, rc.client, challenge, rc.repo, rc.username, rc.password)
		if err != nil {
			return nil, err
		}
		rc.token = token
		return do()
	}
	return resp, nil
}

type manifestDoc struct {
	MediaType string `json:"mediaType"`
	Config    struct {
		Digest    string `json:"digest"`
		MediaType string `json:"mediaType"`
	} `json:"config"`
	Layers []struct {
		Digest    string `json:"digest"`
		MediaType string `json:"mediaType"`
		Size      int64  `json:"size"`
	} `json:"layers"`
	Manifests []struct {
		Digest    string `json:"digest"`
		MediaType string `json:"mediaType"`
		Platform  *struct {
			OS           string `json:"os"`
			Architecture string `json:"architecture"`
			Variant      string `json:"variant"`
		} `json:"platform"`
	} `json:"manifests"`
}

func pullProgress(w io.Writer, status, id string) {
	if w == nil {
		return
	}
	data, _ := json.Marshal(map[string]string{"status": status, "id": id})
	_, _ = w.Write(append(data, '\n'))
}

// PullViaRegistry 经代理从 registry 下载镜像并导入 Docker，进度 JSON 行写入 w。
// workDir 为临时文件目录（层文件落盘，避免大镜像占内存）。
func (c *Client) PullViaRegistry(ctx context.Context, ref, username, password, proxy, workDir string, w io.Writer) (string, error) {
	base, repo, tag := parseRegistryRef(ref)
	name, _, digestRef := SplitRef(ref)
	refTag := tag
	if digestRef != "" {
		refTag = digestRef
	}
	client, err := ProxyHTTPClient(proxy)
	if err != nil {
		return "", err
	}
	rc := &registryClient{client: client, base: base, repo: repo, username: username, password: password}

	pullProgress(w, "经代理拉取 "+ref, "")
	manifest, indexDigest, err := rc.fetchManifest(ctx, refTag)
	if err != nil {
		return "", err
	}
	// 索引（manifest list）：按本机架构选子 manifest
	if len(manifest.Manifests) > 0 {
		child := ""
		for _, m := range manifest.Manifests {
			if m.Platform != nil && m.Platform.OS == "linux" && m.Platform.Architecture == runtime.GOARCH {
				child = m.Digest
				if m.Platform.Variant == "" {
					break
				}
			}
		}
		if child == "" {
			return "", fmt.Errorf("镜像没有 linux/%s 架构版本，无法经代理拉取", runtime.GOARCH)
		}
		manifest, _, err = rc.fetchManifest(ctx, child)
		if err != nil {
			return "", err
		}
	}
	if manifest.Config.Digest == "" {
		return "", fmt.Errorf("registry 返回的 manifest 缺少 config")
	}

	if workDir == "" {
		workDir = os.TempDir()
	}
	tmp, err := os.MkdirTemp(workDir, "inkdock-pull-")
	if err != nil {
		return "", fmt.Errorf("创建拉取临时目录失败：%w", err)
	}
	defer os.RemoveAll(tmp)

	configName := strings.TrimPrefix(manifest.Config.Digest, "sha256:") + ".json"
	if err := rc.downloadBlob(ctx, manifest.Config.Digest, filepath.Join(tmp, configName), false); err != nil {
		return "", fmt.Errorf("下载镜像配置失败：%w", err)
	}
	var layerPaths []string
	for i, layer := range manifest.Layers {
		id := fmt.Sprintf("layer%d", i)
		dir := filepath.Join(tmp, id)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
		pullProgress(w, fmt.Sprintf("下载层 %d/%d（%.1f MB）", i+1, len(manifest.Layers), float64(layer.Size)/1048576), shortID(layer.Digest))
		gz := strings.Contains(layer.MediaType, "gzip") || layer.MediaType == ""
		if strings.Contains(layer.MediaType, "zstd") {
			return "", fmt.Errorf("镜像层为 zstd 压缩，经代理拉取暂不支持；请关闭代理走 Docker 拉取")
		}
		if err := rc.downloadBlob(ctx, layer.Digest, filepath.Join(dir, "layer.tar"), gz); err != nil {
			return "", fmt.Errorf("下载镜像层 %d 失败：%w", i+1, err)
		}
		layerPaths = append(layerPaths, id+"/layer.tar")
	}

	repoTags := []string{}
	if digestRef == "" {
		repoTags = []string{name + ":" + tag}
	}
	manifestJSON, _ := json.Marshal([]map[string]any{{
		"Config": configName, "RepoTags": repoTags, "Layers": layerPaths,
	}})
	tarPath := filepath.Join(tmp, "image.tar")
	if err := writeImageTar(tarPath, tmp, manifestJSON, configName, layerPaths); err != nil {
		return "", err
	}
	pullProgress(w, "导入 Docker", "")
	f, err := os.Open(tarPath)
	if err != nil {
		return "", err
	}
	defer f.Close()
	var importOut strings.Builder
	if err := c.ImportImage(ctx, f, &importOut); err != nil {
		return "", fmt.Errorf("导入镜像失败：%w", err)
	}
	if strings.Contains(importOut.String(), `"error"`) {
		return "", fmt.Errorf("导入镜像失败：%s", strings.TrimSpace(importOut.String()))
	}
	pullProgress(w, "拉取完成（经代理）", "")
	return indexDigest, nil
}

func shortID(digest string) string {
	d := strings.TrimPrefix(digest, "sha256:")
	if len(d) > 12 {
		return d[:12]
	}
	return d
}

func (rc *registryClient) fetchManifest(ctx context.Context, ref string) (*manifestDoc, string, error) {
	resp, err := rc.get(ctx, "/v2/"+rc.repo+"/manifests/"+url.PathEscape(ref), manifestAccept)
	if err != nil {
		return nil, "", fmt.Errorf("经代理获取 manifest 失败：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, "", fmt.Errorf("registry 返回 %s：%s", resp.Status, strings.TrimSpace(string(body)))
	}
	var doc manifestDoc
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&doc); err != nil {
		return nil, "", fmt.Errorf("manifest 解析失败：%w", err)
	}
	return &doc, resp.Header.Get("Docker-Content-Digest"), nil
}

// downloadBlob 下载 blob 到 dest 并校验 sha256；gzip 时解压后落盘（校验压缩前数据）。
func (rc *registryClient) downloadBlob(ctx context.Context, digest, dest string, gz bool) error {
	resp, err := rc.get(ctx, "/v2/"+rc.repo+"/blobs/"+digest, "")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("registry 返回 %s：%s", resp.Status, strings.TrimSpace(string(body)))
	}
	out, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer out.Close()
	h := sha256.New()
	var src io.Reader = io.TeeReader(resp.Body, h)
	if gz {
		zr, err := gzip.NewReader(src)
		if err != nil {
			// 不是 gzip（未压缩层）：回退按原样写，但 TeeReader 已消费头部，
			// 这种情况靠 mediaType 判定基本不会发生，直接报错更安全
			return fmt.Errorf("层解压失败：%w", err)
		}
		defer zr.Close()
		src = zr
	}
	if _, err := io.Copy(out, src); err != nil {
		return err
	}
	if want := strings.TrimPrefix(digest, "sha256:"); hex.EncodeToString(h.Sum(nil)) != want {
		return fmt.Errorf("blob 校验失败（digest 不一致），下载可能损坏，请重试")
	}
	return nil
}

func writeImageTar(tarPath, root string, manifestJSON []byte, configName string, layerPaths []string) error {
	f, err := os.Create(tarPath)
	if err != nil {
		return err
	}
	defer f.Close()
	tw := tar.NewWriter(f)
	add := func(name string, data []byte) error {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(data))}); err != nil {
			return err
		}
		_, err := tw.Write(data)
		return err
	}
	if err := add("manifest.json", manifestJSON); err != nil {
		return err
	}
	config, err := os.ReadFile(filepath.Join(root, configName))
	if err != nil {
		return err
	}
	if err := add(configName, config); err != nil {
		return err
	}
	for _, lp := range layerPaths {
		lf, err := os.Open(filepath.Join(root, lp))
		if err != nil {
			return err
		}
		st, err := lf.Stat()
		if err != nil {
			lf.Close()
			return err
		}
		if err := tw.WriteHeader(&tar.Header{Name: lp, Mode: 0o644, Size: st.Size()}); err != nil {
			lf.Close()
			return err
		}
		_, err = io.Copy(tw, lf)
		lf.Close()
		if err != nil {
			return err
		}
	}
	return tw.Close()
}
