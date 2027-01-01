package web

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/steven754/InkDock/internal/docker"
)

// ---------- 代理配置 ----------
// 设置页配置 http/socks5 代理：镜像更新检查与拉取经代理出网。
// 拉取由墨舱经代理下载后导入 Docker（daemon 拉取不受应用代理影响）。

type proxyConfig struct {
	Enabled bool   `json:"enabled"`
	URL     string `json:"url"`
}

func (h *Handler) proxy() proxyConfig {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.proxyCfg
}

// proxyURL 返回生效中的代理地址；未启用返回空。
func (h *Handler) proxyURL() string {
	cfg := h.proxy()
	if !cfg.Enabled {
		return ""
	}
	return cfg.URL
}

func (h *Handler) saveProxyLocked() error {
	data, _ := json.Marshal(h.proxyCfg)
	return writeFile600(filepath.Join(h.DataDir, "proxy.json"), data)
}

// restoreMaskedPassword 保存时若密码是打码占位 ****，恢复旧密码。
func restoreMaskedPassword(newURL, oldURL string) string {
	nu, err1 := url.Parse(newURL)
	ou, err2 := url.Parse(oldURL)
	if err1 != nil || err2 != nil || nu.User == nil || ou.User == nil {
		return newURL
	}
	if pw, _ := nu.User.Password(); pw != "****" {
		return newURL
	}
	oldPw, has := ou.User.Password()
	if !has {
		return newURL
	}
	nu.User = url.UserPassword(nu.User.Username(), oldPw)
	return nu.String()
}

func (h *Handler) apiProxy(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		var req struct {
			Action  string `json:"action"` // save / test
			Enabled bool   `json:"enabled"`
			URL     string `json:"url"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		raw := strings.TrimSpace(req.URL)
		if raw != "" {
			raw = restoreMaskedPassword(raw, h.proxy().URL)
			norm, err := docker.NormalizeProxyURL(raw)
			if err != nil {
				writeErr(w, err)
				return
			}
			raw = norm
		}
		switch req.Action {
		case "test":
			target := raw
			if target == "" {
				target = h.proxy().URL
			}
			if target == "" {
				writeErr(w, fmt.Errorf("请先填写代理地址"))
				return
			}
			status, elapsed, err := docker.TestProxy(r.Context(), target)
			if err != nil {
				writeErr(w, err)
				return
			}
			writeJSON(w, map[string]any{
				"ok": true, "status": status, "elapsedMs": elapsed.Milliseconds(),
				"message": fmt.Sprintf("代理连通：registry-1.docker.io 返回 %d，耗时 %dms", status, elapsed.Milliseconds()),
			})
			return
		case "save":
			if req.Enabled && raw == "" {
				writeErr(w, fmt.Errorf("启用代理时代理地址不能为空"))
				return
			}
			h.mu.Lock()
			h.proxyCfg = proxyConfig{Enabled: req.Enabled, URL: raw}
			err := h.saveProxyLocked()
			h.mu.Unlock()
			if err != nil {
				writeErr(w, fmt.Errorf("保存代理配置失败：%w", err))
				return
			}
			h.logAudit(actorOf(r), "保存代理配置", docker.MaskProxyURL(raw), nil)
		default:
			writeErr(w, fmt.Errorf("未知操作 %s", req.Action))
			return
		}
	}
	cfg := h.proxy()
	writeJSON(w, map[string]any{
		"enabled": cfg.Enabled,
		"url":     docker.MaskProxyURL(cfg.URL),
	})
}

// ---------- 拉取统一入口 ----------

// pullImage 启用代理时经代理下载导入，否则走 Docker daemon 拉取。
func (h *Handler) pullImage(ctx context.Context, ref string, w io.Writer) error {
	if proxy := h.proxyURL(); proxy != "" {
		username, password, _ := h.credsFor(ref)
		digest, err := h.Docker.PullViaRegistry(ctx, ref, username, password, proxy, h.DataDir, w)
		if err != nil {
			return err
		}
		if digest != "" {
			h.recordPulledDigest(ref, digest)
		}
		return nil
	}
	return h.Docker.PullAuth(ctx, ref, h.authFor(ref), w)
}

// recordPulledDigest 记录经代理拉取的仓库 digest：load 导入不写 RepoDigest，
// 更新检查靠这份记录与仓库对比。
func (h *Handler) recordPulledDigest(ref, digest string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.pulledDigests == nil {
		h.pulledDigests = map[string]string{}
	}
	h.pulledDigests[normalizeRef(ref)] = digest
	data, _ := json.Marshal(h.pulledDigests)
	_ = writeFile600(filepath.Join(h.DataDir, "pulled-digests.json"), data)
}

func (h *Handler) pulledDigest(ref string) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.pulledDigests[normalizeRef(ref)]
}

func loadProxyState(h *Handler) {
	if data, err := os.ReadFile(filepath.Join(h.DataDir, "proxy.json")); err == nil {
		_ = json.Unmarshal(data, &h.proxyCfg)
	}
	if data, err := os.ReadFile(filepath.Join(h.DataDir, "pulled-digests.json")); err == nil {
		_ = json.Unmarshal(data, &h.pulledDigests)
	}
}
