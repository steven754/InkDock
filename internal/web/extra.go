package web

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/steven754/InkDock/internal/docker"
)

func writeFile600(path string, data []byte) error {
	return os.WriteFile(path, data, 0o600)
}

// ---------- 创建容器 ----------

type createReq struct {
	Name    string            `json:"name"`
	Image   string            `json:"image"`
	Ports   []string          `json:"ports"`
	Volumes []string          `json:"volumes"`
	Env     []string          `json:"env"`
	Restart string            `json:"restart"`
	Command string            `json:"command"`
	Network string            `json:"network"`
	Pull    bool              `json:"pull"`
	Start   bool              `json:"start"`
	Labels  map[string]string `json:"labels,omitempty"`
}

func buildCreateFromReq(req createReq) map[string]any {
	cfg := map[string]any{"Image": req.Image}
	if len(req.Env) > 0 {
		env := make([]any, len(req.Env))
		for i, e := range req.Env {
			env[i] = e
		}
		cfg["Env"] = env
	}
	if req.Command != "" {
		cfg["Cmd"] = []any{"/bin/sh", "-c", req.Command}
	}
	if len(req.Labels) > 0 {
		labels := map[string]any{}
		for k, v := range req.Labels {
			labels[k] = v
		}
		cfg["Labels"] = labels
	}
	host := map[string]any{}
	bindings := map[string]any{}
	exposed := map[string]any{}
	for _, p := range req.Ports {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		proto := "tcp"
		if i := strings.LastIndex(p, "/"); i >= 0 {
			proto, p = p[i+1:], p[:i]
		}
		parts := strings.Split(p, ":")
		var hostPort, contPort string
		if len(parts) >= 2 {
			hostPort, contPort = parts[len(parts)-2], parts[len(parts)-1]
		} else {
			contPort = parts[0]
		}
		key := contPort + "/" + proto
		exposed[key] = map[string]any{}
		if hostPort != "" {
			bindings[key] = []any{map[string]any{"HostPort": hostPort}}
		}
	}
	if len(exposed) > 0 {
		cfg["ExposedPorts"] = exposed
		host["PortBindings"] = bindings
	}
	if len(req.Volumes) > 0 {
		binds := make([]any, 0, len(req.Volumes))
		for _, v := range req.Volumes {
			if v = strings.TrimSpace(v); v != "" {
				binds = append(binds, v)
			}
		}
		host["Binds"] = binds
	}
	if req.Restart != "" && req.Restart != "no" {
		host["RestartPolicy"] = map[string]any{"Name": req.Restart}
	}
	if req.Network != "" {
		host["NetworkMode"] = req.Network
	}
	cfg["HostConfig"] = host
	return cfg
}

func (h *Handler) apiContainerCreate(w http.ResponseWriter, r *http.Request) {
	var req createReq
	_ = json.NewDecoder(r.Body).Decode(&req)
	if strings.TrimSpace(req.Image) == "" {
		writeErr(w, fmt.Errorf("镜像必填"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Minute)
	defer cancel()
	if req.Pull {
		if err := h.Docker.PullAuth(ctx, req.Image, h.authFor(req.Image), nil); err != nil {
			h.logAudit(actorOf(r), "创建容器", req.Name+" "+req.Image, err)
			writeErr(w, fmt.Errorf("拉取镜像失败：%w", err))
			return
		}
	}
	id, err := h.Docker.CreateContainer(ctx, req.Name, buildCreateFromReq(req))
	if err == nil && req.Start {
		err = h.Docker.ContainerAction(ctx, id, "start")
	}
	h.logAudit(actorOf(r), "创建容器", req.Name+" "+req.Image, err)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, map[string]any{"ok": true, "id": id})
}

func (h *Handler) apiContainerRename(w http.ResponseWriter, r *http.Request) {
	var req struct{ ID, Name, NewName string }
	_ = json.NewDecoder(r.Body).Decode(&req)
	err := h.Docker.RenameContainer(r.Context(), req.ID, req.NewName)
	h.logAudit(actorOf(r), "容器改名", req.Name+" → "+req.NewName, err)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (h *Handler) apiContainerCommit(w http.ResponseWriter, r *http.Request) {
	var req struct{ ID, Name, Repo, Tag string }
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.Tag == "" {
		req.Tag = "latest"
	}
	err := h.Docker.CommitContainer(r.Context(), req.ID, req.Repo, req.Tag)
	h.logAudit(actorOf(r), "容器提交为镜像", req.Name+" → "+req.Repo+":"+req.Tag, err)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (h *Handler) apiContainerExport(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	rc, err := h.Docker.ExportContainer(r.Context(), id)
	if err != nil {
		writeErr(w, err)
		return
	}
	defer rc.Close()
	w.Header().Set("Content-Type", "application/x-tar")
	w.Header().Set("Content-Disposition", "attachment; filename=container-"+shortID(id)+".tar")
	_, _ = io.Copy(w, rc)
}

// ---------- 镜像扩展 ----------

func (h *Handler) apiImageSearch(w http.ResponseWriter, r *http.Request) {
	raw, err := h.Docker.SearchImages(r.Context(), r.URL.Query().Get("q"))
	if err != nil {
		writeErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write(raw)
}

func (h *Handler) apiImageTag(w http.ResponseWriter, r *http.Request) {
	var req struct{ ID, Repo, Tag string }
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.Tag == "" {
		req.Tag = "latest"
	}
	err := h.Docker.TagImage(r.Context(), req.ID, req.Repo, req.Tag)
	h.logAudit(actorOf(r), "镜像打标签", req.Repo+":"+req.Tag, err)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (h *Handler) apiImagePush(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Ref string `json:"ref"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
	fl, _ := w.(http.Flusher)
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Minute)
	defer cancel()
	err := h.Docker.PushImage(ctx, req.Ref, h.authFor(req.Ref), &flushWriter{w: w, fl: fl})
	h.logAudit(actorOf(r), "推送镜像", req.Ref, err)
	if err != nil {
		fmt.Fprintf(w, "{\"error\":%q}\n", err.Error())
	}
}

func (h *Handler) apiImageHistory(w http.ResponseWriter, r *http.Request) {
	raw, err := h.Docker.ImageHistory(r.Context(), r.URL.Query().Get("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write(raw)
}

func (h *Handler) apiImageExport(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	rc, err := h.Docker.ExportImage(r.Context(), id)
	if err != nil {
		writeErr(w, err)
		return
	}
	defer rc.Close()
	w.Header().Set("Content-Type", "application/x-tar")
	w.Header().Set("Content-Disposition", "attachment; filename=image-"+shortID(strings.TrimPrefix(id, "sha256:"))+".tar")
	_, _ = io.Copy(w, rc)
}

func (h *Handler) apiImageImport(w http.ResponseWriter, r *http.Request) {
	// 原始 tar 流上传（前端 fetch body=file）
	w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
	fl, _ := w.(http.Flusher)
	err := h.Docker.ImportImage(r.Context(), r.Body, &flushWriter{w: w, fl: fl})
	h.logAudit(actorOf(r), "导入镜像", "tar 上传", err)
	if err != nil {
		fmt.Fprintf(w, "{\"error\":%q}\n", err.Error())
	}
}

func (h *Handler) apiImageBuild(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Dockerfile string `json:"dockerfile"`
		Tag        string `json:"tag"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.Tag == "" {
		writeErr(w, fmt.Errorf("镜像标签必填，如 myapp:latest"))
		return
	}
	w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
	fl, _ := w.(http.Flusher)
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Minute)
	defer cancel()
	err := h.Docker.BuildImage(ctx, req.Dockerfile, req.Tag, &flushWriter{w: w, fl: fl})
	h.logAudit(actorOf(r), "构建镜像", req.Tag, err)
	if err != nil {
		fmt.Fprintf(w, "{\"error\":%q}\n", err.Error())
	}
}

// ---------- 清理 ----------

func (h *Handler) apiPrune(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Kind string `json:"kind"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.Kind == "system" {
		// 系统清理 = 停止容器 + 未用镜像 + 未用网络 + 构建缓存（不含卷，卷单独确认）
		results := map[string]json.RawMessage{}
		var firstErr error
		for _, k := range []string{"containers", "images", "networks", "build"} {
			raw, err := h.Docker.Prune(r.Context(), k)
			if err != nil && firstErr == nil {
				firstErr = err
			}
			results[k] = raw
		}
		h.logAudit(actorOf(r), "系统清理", "容器/镜像/网络/构建缓存", firstErr)
		writeJSON(w, map[string]any{"ok": firstErr == nil, "results": results})
		return
	}
	raw, err := h.Docker.Prune(r.Context(), req.Kind)
	h.logAudit(actorOf(r), "清理"+req.Kind, "", err)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, map[string]any{"ok": true, "result": raw})
}

// ---------- 卷/网络扩展 ----------

func (h *Handler) apiVolumeInspect(w http.ResponseWriter, r *http.Request) {
	raw, err := h.Docker.InspectVolume(r.Context(), r.URL.Query().Get("name"))
	if err != nil {
		writeErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write(raw)
}

func (h *Handler) apiNetworkConnect(w http.ResponseWriter, r *http.Request) {
	var req struct {
		NetworkID   string `json:"networkId"`
		ContainerID string `json:"containerId"`
		Action      string `json:"action"` // connect / disconnect
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	var err error
	if req.Action == "disconnect" {
		err = h.Docker.NetworkDisconnect(r.Context(), req.NetworkID, req.ContainerID)
	} else {
		err = h.Docker.NetworkConnect(r.Context(), req.NetworkID, req.ContainerID)
	}
	h.logAudit(actorOf(r), "网络"+req.Action, shortID(req.ContainerID), err)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

var _ = filepath.Join
var _ = docker.SplitRef
