package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/steven754/InkDock/internal/docker"
)

// ---------- 仓库凭据 ----------

type registry struct {
	Server   string `json:"server"`
	Username string `json:"username"`
	Password string `json:"password,omitempty"`
}

func (h *Handler) loadRegistries() []registry {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]registry, len(h.registries))
	copy(out, h.registries)
	return out
}

func (h *Handler) saveRegistriesLocked() {
	data, _ := json.Marshal(h.registries)
	_ = writeFile600(h.DataDir+"/registries.json", data)
}

// authFor 按镜像所属 registry 匹配凭据，返回 X-Registry-Auth 头（无匹配返回空）。
func (h *Handler) authFor(ref string) string {
	server := docker.RegistryServer(ref)
	for _, rg := range h.loadRegistries() {
		s := strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(rg.Server, "https://"), "http://"), "/")
		if server == "" && (s == "" || strings.Contains(s, "docker.io") || strings.Contains(s, "registry-1.docker.io")) {
			return docker.RegistryAuthHeader(rg.Username, rg.Password, rg.Server)
		}
		if server != "" && s == server {
			return docker.RegistryAuthHeader(rg.Username, rg.Password, rg.Server)
		}
	}
	return ""
}

func (h *Handler) apiRegistries(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		var req struct {
			Action   string `json:"action"` // add / remove / test
			Server   string `json:"server"`
			Username string `json:"username"`
			Password string `json:"password"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		switch req.Action {
		case "add":
			if req.Username == "" || req.Password == "" {
				writeErr(w, fmt.Errorf("用户名和密码必填"))
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
			err := h.Docker.AuthRegistry(ctx, req.Username, req.Password, req.Server)
			cancel()
			if err != nil {
				writeErr(w, fmt.Errorf("仓库登录验证失败（未保存）：%w", err))
				return
			}
			h.mu.Lock()
			found := false
			for i := range h.registries {
				if h.registries[i].Server == req.Server && h.registries[i].Username == req.Username {
					h.registries[i].Password = req.Password
					found = true
				}
			}
			if !found {
				h.registries = append(h.registries, registry{Server: req.Server, Username: req.Username, Password: req.Password})
			}
			h.saveRegistriesLocked()
			h.mu.Unlock()
			h.logAudit(actorOf(r), "添加仓库凭据", req.Server+" "+req.Username, nil)
		case "remove":
			h.mu.Lock()
			out := h.registries[:0]
			for _, rg := range h.registries {
				if !(rg.Server == req.Server && rg.Username == req.Username) {
					out = append(out, rg)
				}
			}
			h.registries = out
			h.saveRegistriesLocked()
			h.mu.Unlock()
			h.logAudit(actorOf(r), "删除仓库凭据", req.Server+" "+req.Username, nil)
		default:
			writeErr(w, fmt.Errorf("未知操作 %s", req.Action))
			return
		}
	}
	regs := h.loadRegistries()
	for i := range regs {
		regs[i].Password = "" // 永不回显密码
	}
	writeJSON(w, regs)
}

// ---------- 更新检查 ----------

// updateInfo 区分两种状态（升级的是镜像，容器是应用镜像）：
//   - ImageUpdate：仓库有新版本，本地 tag 镜像 digest 与 registry 不一致，操作=拉取新镜像；
//   - NotApplied：本地 tag 已指向新镜像，但容器创建时用的镜像 ID 与 tag 当前 ID 不一致，
//     操作=应用新镜像（按原配置重建）。两者可同时成立。
type updateInfo struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	Image            string `json:"image"`
	Status           string `json:"status"` // update / not-applied / update-not-applied / latest / pinned / unknown / error
	Message          string `json:"message"`
	ImageUpdate      bool   `json:"imageUpdate,omitempty"`
	NotApplied       bool   `json:"notApplied,omitempty"`
	ContainerImageID string `json:"containerImageId,omitempty"` // 容器创建时用的镜像短 ID
	TagImageID       string `json:"tagImageId,omitempty"`       // tag 当前指向的镜像短 ID
	LocalDigest      string `json:"localDigest,omitempty"`
	RemoteDigest     string `json:"remoteDigest,omitempty"`
}

// normalizeRef 把镜像引用补全为 name:tag（latest 也写明，便于与 RepoTags 对比）。
func normalizeRef(ref string) string {
	name, tag, digest := docker.SplitRef(ref)
	if digest != "" {
		return name + "@" + digest
	}
	return name + ":" + tag
}

// tagImageIDs 返回本地每个 tag 当前指向的镜像 ID。
func (h *Handler) tagImageIDs(ctx context.Context) map[string]string {
	out := map[string]string{}
	if imgs, err := h.Docker.Images(ctx); err == nil {
		for _, im := range imgs {
			for _, t := range im.RepoTags {
				if t != "" && t != "<none>:<none>" {
					out[normalizeRef(t)] = im.ID
				}
			}
		}
	}
	return out
}

// markNotApplied 按镜像 ID 判定容器是否未应用 tag 的最新镜像（不看 tag 名，latest 也能区分）。
// containerImageID 为容器创建时用的镜像 ID（列表 ImageID / inspect 的 Image 字段）。
func markNotApplied(info *updateInfo, imageRef, containerImageID string, tagIDs map[string]string) {
	if imageRef == "" || strings.HasPrefix(imageRef, "sha256:") || containerImageID == "" {
		return
	}
	if _, _, digest := docker.SplitRef(imageRef); digest != "" {
		return // digest 固定引用不存在「tag 已更新」
	}
	tagID := tagIDs[normalizeRef(imageRef)]
	if tagID == "" {
		return
	}
	info.ContainerImageID = shortDigest(containerImageID)
	info.TagImageID = shortDigest(tagID)
	if tagID != containerImageID {
		info.NotApplied = true
	}
}

// finalizeStatus 把 ImageUpdate/NotApplied 合成为 Status 与文案。
func (info *updateInfo) finalizeStatus() {
	switch {
	case info.ImageUpdate && info.NotApplied:
		info.Status = "update-not-applied"
		info.Message = "镜像有新版本，且容器未应用本地最新镜像（容器用 " + info.ContainerImageID + "，本地最新 " + info.TagImageID + "）；先拉取新镜像，再应用重建"
	case info.NotApplied:
		info.Status = "not-applied"
		info.Message = "镜像已更新，容器未应用（容器用 " + info.ContainerImageID + "，最新 " + info.TagImageID + "）；点「应用新镜像」按原配置重建"
	case info.ImageUpdate:
		info.Status = "update"
		info.Message = "镜像有新版本；先拉取新镜像，再应用到容器"
	}
}

func shortDigest(d string) string {
	d = strings.TrimPrefix(d, "sha256:")
	if len(d) > 12 {
		return d[:12]
	}
	return d
}

// checkOne 检查单个镜像引用是否有更新。
func (h *Handler) checkOne(ctx context.Context, ref string) updateInfo {
	info := updateInfo{Image: ref}
	name, tag, digest := docker.SplitRef(ref)
	if ref == "" || strings.HasPrefix(ref, "sha256:") || name == "<none>" || tag == "<none>" {
		info.Status = "unknown"
		info.Message = "无镜像名/标签（本地构建或已删标签），无法检查更新"
		return info
	}
	if digest != "" {
		info.Status = "pinned"
		info.Message = "镜像以 digest 固定版本，不随标签更新"
		info.LocalDigest = shortDigest(digest)
		return info
	}
	local, err := h.Docker.ImageDigests(ctx, ref)
	if err != nil {
		info.Status = "error"
		info.Message = "读取本地镜像失败：" + err.Error()
		return info
	}
	if len(local) > 0 {
		info.LocalDigest = shortDigest(local[0])
	}
	remote, err := h.Docker.DistributionDigest(ctx, ref, h.authFor(ref))
	if err != nil {
		msg := err.Error()
		info.Status = "error"
		if strings.Contains(msg, "unauthorized") || strings.Contains(msg, "denied") || strings.Contains(msg, "401") {
			info.Message = "仓库需要登录或无权限：请在「设置 → 镜像仓库」添加凭据后重试（" + msg + "）"
		} else if strings.Contains(msg, "not found") || strings.Contains(msg, "404") || strings.Contains(msg, "manifest unknown") {
			info.Message = "仓库上找不到该镜像/标签（私有镜像或标签已删除）：" + msg
		} else {
			info.Message = "查询仓库失败（网络/代理问题？）：" + msg
		}
		return info
	}
	info.RemoteDigest = shortDigest(remote)
	if len(local) == 0 {
		info.Status = "unknown"
		info.Message = "本地镜像无 RepoDigest（本地构建），无法对比；可直接拉取最新镜像"
		return info
	}
	for _, d := range local {
		if d == remote {
			info.Status = "latest"
			info.Message = "已是最新"
			return info
		}
	}
	info.ImageUpdate = true
	info.finalizeStatus()
	return info
}

// ---------- 异步检查任务 ----------
// 68 个镜像逐个查 registry 可能几分钟，同步请求会撞网关/穿透超时（504）。
// 检查改后台任务：POST 立即返回任务，前端轮询 status 看进度，结果缓存供下次打开直接显示。

type checkJob struct {
	ID         string       `json:"id"`
	Kind       string       `json:"kind"` // containers / images
	Running    bool         `json:"running"`
	Total      int          `json:"total"` // 待查镜像数（去重后）
	Done       int          `json:"done"`
	Updates    int          `json:"updates"` // 已发现有更新的镜像数
	Errors     int          `json:"errors"`
	StartedAt  string       `json:"startedAt"`
	FinishedAt string       `json:"finishedAt,omitempty"`
	Results    []updateInfo `json:"results"`
}

func (j *checkJob) snapshot() checkJob {
	cp := *j
	cp.Results = append([]updateInfo{}, j.Results...)
	return cp
}

// startCheckJob 启动（或复用同类进行中）检查任务，立即返回快照。
// items: 每个待查镜像 -> 结果展开函数（容器按镜像分组展开，镜像页一对一）。
func (h *Handler) startCheckJob(kind string, refs []string, expand func(ref string, res updateInfo) []updateInfo) checkJob {
	h.checkMu.Lock()
	if h.checkJobs == nil {
		h.checkJobs = map[string]*checkJob{}
	}
	if cur := h.checkJobs[kind]; cur != nil && cur.Running {
		snap := cur.snapshot()
		h.checkMu.Unlock()
		return snap
	}
	h.checkSeq++
	job := &checkJob{
		ID: fmt.Sprintf("%s-%d", kind, h.checkSeq), Kind: kind, Running: true,
		Total: len(refs), StartedAt: time.Now().Format("2006-01-02 15:04:05"),
		Results: []updateInfo{},
	}
	h.checkJobs[kind] = job
	snap := job.snapshot()
	h.checkMu.Unlock()

	go func() {
		sem := make(chan struct{}, 5) // 并发上限，避免打爆 registry/网络
		var wg sync.WaitGroup
		for _, ref := range refs {
			wg.Add(1)
			go func(ref string) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
				res := h.checkOne(ctx, ref) // 单项失败只标该项 error，不整批失败
				cancel()
				rows := expand(ref, res)
				h.checkMu.Lock()
				job.Done++
				if res.ImageUpdate {
					job.Updates++
				}
				if res.Status == "error" {
					job.Errors++
				}
				job.Results = append(job.Results, rows...)
				h.checkMu.Unlock()
			}(ref)
		}
		wg.Wait()
		h.checkMu.Lock()
		sort.Slice(job.Results, func(i, j int) bool { return job.Results[i].Name < job.Results[j].Name })
		job.Running = false
		job.FinishedAt = time.Now().Format("2006-01-02 15:04:05")
		h.checkMu.Unlock()
	}()
	return snap
}

// apiCheckStatus 轮询进度 / 取上次缓存结果：?kind=containers|images
func (h *Handler) apiCheckStatus(w http.ResponseWriter, r *http.Request) {
	kind := r.URL.Query().Get("kind")
	h.checkMu.Lock()
	job := h.checkJobs[kind]
	var snap *checkJob
	if job != nil {
		s := job.snapshot()
		snap = &s
	}
	h.checkMu.Unlock()
	if snap == nil {
		writeJSON(w, map[string]any{"kind": kind, "running": false, "total": 0, "done": 0, "results": []updateInfo{}})
		return
	}
	writeJSON(w, snap)
}

func (h *Handler) apiCheckUpdates(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs []string `json:"ids"` // 空=全部容器
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	list, err := h.Docker.Containers(ctx)
	if err != nil {
		writeErr(w, err)
		return
	}
	want := map[string]bool{}
	for _, id := range req.IDs {
		want[id] = true
	}
	byImage := map[string][]docker.Container{}
	var refs []string
	for _, ct := range list {
		if len(want) > 0 && !want[ct.ID] {
			continue
		}
		if _, ok := byImage[ct.Image]; !ok {
			refs = append(refs, ct.Image)
		}
		byImage[ct.Image] = append(byImage[ct.Image], ct)
	}
	tagIDs := h.tagImageIDs(ctx)
	job := h.startCheckJob("containers", refs, func(ref string, res updateInfo) []updateInfo {
		var rows []updateInfo
		for _, ct := range byImage[ref] {
			row := res
			row.ID = ct.ID
			row.Name = ct.Name()
			markNotApplied(&row, ct.Image, ct.ImageID, tagIDs)
			row.finalizeStatus()
			rows = append(rows, row)
		}
		return rows
	})
	writeJSON(w, job)
}

// apiImageCheckUpdates 镜像页检查更新（异步）：refs 空=全部带 tag 的本地镜像。
func (h *Handler) apiImageCheckUpdates(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Refs []string `json:"refs"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	refs := req.Refs
	ids := map[string]string{}
	if len(refs) == 0 {
		imgs, err := h.Docker.Images(ctx)
		if err != nil {
			writeErr(w, err)
			return
		}
		seen := map[string]bool{}
		for _, im := range imgs {
			for _, t := range im.RepoTags {
				if t == "" || t == "<none>:<none>" || seen[normalizeRef(t)] {
					continue
				}
				seen[normalizeRef(t)] = true
				refs = append(refs, normalizeRef(t))
				ids[normalizeRef(t)] = im.ID
			}
		}
	}
	job := h.startCheckJob("images", refs, func(ref string, res updateInfo) []updateInfo {
		res.ID = ids[normalizeRef(ref)]
		res.Name = normalizeRef(ref)
		return []updateInfo{res}
	})
	writeJSON(w, job)
}

// ---------- 重建（编辑/升级共用） ----------

// recreateWithConfig 停旧容器→改名备份→按 createCfg 建新→启动（原运行中）→删备份。
// 任一步失败回滚：删新容器、备份改回原名并按原状态启动。
func (h *Handler) recreateWithConfig(ctx context.Context, id, name string, createCfg map[string]any, wasRunning bool) (string, error) {
	backup := name + "-inkdock-backup"
	_ = h.Docker.ContainerAction(ctx, id, "stop")
	// 清理可能残留的同名备份
	_ = h.Docker.ContainerAction(ctx, backup, "remove")
	if err := h.Docker.RenameContainer(ctx, id, backup); err != nil {
		if wasRunning {
			_ = h.Docker.ContainerAction(ctx, id, "start")
		}
		return "", fmt.Errorf("备份原容器失败：%w", err)
	}
	rollback := func(cause error) (string, error) {
		_ = h.Docker.RenameContainer(ctx, id, name)
		if wasRunning {
			_ = h.Docker.ContainerAction(ctx, id, "start")
		}
		return "", fmt.Errorf("已回滚原容器：%w", cause)
	}
	newID, err := h.Docker.CreateContainer(ctx, name, createCfg)
	if err != nil {
		return rollback(fmt.Errorf("创建新容器失败：%w", err))
	}
	if wasRunning {
		if err := h.Docker.ContainerAction(ctx, newID, "start"); err != nil {
			_ = h.Docker.ContainerAction(ctx, newID, "remove")
			return rollback(fmt.Errorf("新容器启动失败：%w", err))
		}
	}
	_ = h.Docker.ContainerAction(ctx, id, "remove")
	return newID, nil
}

// buildCreateCfg 从 inspect 提取可复用的创建配置（保留端口/挂载/环境/网络/重启策略等）。
func buildCreateCfg(insp map[string]any) (map[string]any, string, bool) {
	name := strings.TrimPrefix(fmt.Sprint(insp["Name"]), "/")
	cfg, _ := insp["Config"].(map[string]any)
	host, _ := insp["HostConfig"].(map[string]any)
	if cfg == nil {
		cfg = map[string]any{}
	}
	if host == nil {
		host = map[string]any{}
	}
	for _, k := range []string{"Hostname", "Domainname", "MacAddress"} {
		delete(cfg, k)
	}
	createCfg := map[string]any{}
	for k, v := range cfg {
		createCfg[k] = v
	}
	createCfg["HostConfig"] = host
	if netSettings, ok := insp["NetworkSettings"].(map[string]any); ok {
		if nets, ok := netSettings["Networks"].(map[string]any); ok && len(nets) > 0 {
			endpoints := map[string]any{}
			for n, v := range nets {
				ep := map[string]any{}
				if m, ok := v.(map[string]any); ok {
					if aliases, ok := m["Aliases"]; ok && aliases != nil {
						ep["Aliases"] = aliases
					}
					if ipam, ok := m["IPAMConfig"]; ok && ipam != nil {
						ep["IPAMConfig"] = ipam
					}
				}
				endpoints[n] = ep
			}
			createCfg["NetworkingConfig"] = map[string]any{"EndpointsConfig": endpoints}
		}
	}
	wasRunning := false
	if st, ok := insp["State"].(map[string]any); ok {
		wasRunning, _ = st["Running"].(bool)
	}
	return createCfg, name, wasRunning
}

// ---------- 升级 ----------

// upgradeOne mode=upgrade：拉取新镜像→重建应用（一键连做，分步文案）；
// mode=apply：本地镜像已更新，只按原配置重建应用，不拉取。
func (h *Handler) upgradeOne(ctx context.Context, id, mode string) (map[string]any, error) {
	raw, err := h.Docker.InspectContainer(ctx, id)
	if err != nil {
		return nil, err
	}
	var insp map[string]any
	if err := json.Unmarshal(raw, &insp); err != nil {
		return nil, err
	}
	createCfg, name, wasRunning := buildCreateCfg(insp)
	cfg, _ := createCfg["Config"].(map[string]any)
	_ = cfg
	imageRef := ""
	if c, ok := insp["Config"].(map[string]any); ok {
		imageRef, _ = c["Image"].(string)
	}
	if imageRef == "" || strings.HasPrefix(imageRef, "sha256:") {
		return nil, fmt.Errorf("容器镜像无标签，无法拉取/应用新镜像")
	}
	if _, _, digest := docker.SplitRef(imageRef); digest != "" {
		return nil, fmt.Errorf("镜像以 digest 固定版本，无法按标签更新")
	}
	var steps []string
	if mode == "apply" {
		// 校验确实未应用：容器 inspect 的 Image 是创建时用的镜像 ID，
		// 与 tag 当前指向的镜像 ID 一致说明已是最新，无需重建。
		usedID, _ := insp["Image"].(string)
		tagID := h.tagImageIDs(ctx)[normalizeRef(imageRef)]
		if usedID != "" && tagID != "" && usedID == tagID {
			return nil, fmt.Errorf("容器已在用最新镜像（%s），无需应用", shortDigest(usedID))
		}
		steps = append(steps, "镜像已是本地最新（容器用 "+shortDigest(usedID)+" → 最新 "+shortDigest(tagID)+"），按原配置重建应用")
	} else {
		steps = append(steps, "第 1 步：拉取新镜像 "+imageRef)
		if err := h.Docker.PullAuth(ctx, imageRef, h.authFor(imageRef), nil); err != nil {
			return nil, fmt.Errorf("拉取新镜像失败（原容器未动）：%w", err)
		}
		steps = append(steps, "第 2 步：镜像拉取完成，按原配置重建容器应用新镜像（端口/挂载/环境变量/网络/重启策略保留）")
	}
	createCfg["Image"] = imageRef
	newID, err := h.recreateWithConfig(ctx, id, name, createCfg, wasRunning)
	if err != nil {
		return nil, err
	}
	steps = append(steps, "应用完成：容器已重建"+map[bool]string{true: "并已启动", false: "（原容器未运行，保持停止）"}[wasRunning])
	return map[string]any{"ok": true, "id": newID, "name": name, "image": imageRef, "steps": steps}, nil
}

func (h *Handler) apiContainerUpgrade(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		Mode string `json:"mode"` // upgrade=拉取+应用（默认）；apply=只应用本地最新镜像
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Minute)
	defer cancel()
	res, err := h.upgradeOne(ctx, req.ID, req.Mode)
	action := "容器升级(拉取+应用)"
	if req.Mode == "apply" {
		action = "容器应用新镜像"
	}
	h.logAudit(actorOf(r), action, req.Name+" ("+shortID(req.ID)+")", err)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, res)
}

// apiContainerApplyImage 只应用本地最新镜像（重建），不拉取。
func (h *Handler) apiContainerApplyImage(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Minute)
	defer cancel()
	res, err := h.upgradeOne(ctx, req.ID, "apply")
	h.logAudit(actorOf(r), "容器应用新镜像", req.Name+" ("+shortID(req.ID)+")", err)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, res)
}

func (h *Handler) apiUpgradeAll(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs []string `json:"ids"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	results := []map[string]any{}
	for _, id := range req.IDs {
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Minute)
		res, err := h.upgradeOne(ctx, id, "upgrade")
		cancel()
		h.logAudit(actorOf(r), "容器升级(全部,拉取+应用)", shortID(id), err)
		if err != nil {
			results = append(results, map[string]any{"id": id, "ok": false, "error": err.Error()})
		} else {
			results = append(results, res)
		}
	}
	writeJSON(w, results)
}
