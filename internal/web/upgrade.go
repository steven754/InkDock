package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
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

// credsFor 按镜像所属 registry 匹配已配置凭据（无匹配返回空）。
func (h *Handler) credsFor(ref string) (username, password, server string) {
	srv := docker.RegistryServer(ref)
	hub := srv == "" || srv == "docker.io" || srv == "index.docker.io" || srv == "registry-1.docker.io"
	for _, rg := range h.loadRegistries() {
		s := strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(rg.Server, "https://"), "http://"), "/")
		if hub && (s == "" || strings.Contains(s, "docker.io")) {
			return rg.Username, rg.Password, rg.Server
		}
		if !hub && s == srv {
			return rg.Username, rg.Password, rg.Server
		}
	}
	return "", "", ""
}

// authFor 按镜像所属 registry 匹配凭据，返回 X-Registry-Auth 头（无匹配返回空）。
func (h *Handler) authFor(ref string) string {
	username, password, server := h.credsFor(ref)
	if username == "" {
		return ""
	}
	return docker.RegistryAuthHeader(username, password, server)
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

// resolveContainerRef 返回容器创建时用的镜像引用。
// 拉取新镜像后 tag 移到新镜像、旧镜像变无标签，容器列表的 Image 只剩 sha256 摘要，
// 但 inspect 的 Config.Image 仍是原始 tag（如 dysync 升级失败回滚后）；
// 不找回 tag，未应用判定和升级入口都会误报「无标签」。
func (h *Handler) resolveContainerRef(ctx context.Context, id, listImage string) string {
	if listImage != "" && !strings.HasPrefix(listImage, "sha256:") && !strings.HasPrefix(listImage, "<none>") {
		return listImage
	}
	raw, err := h.Docker.InspectContainer(ctx, id)
	if err != nil {
		return listImage
	}
	var insp struct {
		Config struct {
			Image string `json:"Image"`
		} `json:"Config"`
	}
	if json.Unmarshal(raw, &insp) == nil && insp.Config.Image != "" {
		return insp.Config.Image
	}
	return listImage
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

// directDigest / mirrorDigest 查 digest（变量便于测试替换）。
var directDigest = docker.DirectDigestProxy
var mirrorDigest = docker.MirrorDigestProxy

// builtinHubMirrors Docker Hub 内置镜像加速兜底，顺序固定：daocloud → 1ms。
// NAS 实测两站都能查 Docker Hub digest；daemon 配置的加速站排在其后，
// 直连官方（registry-1/auth.docker.io）在 NAS 上必超时，只作最后一站。
var builtinHubMirrors = []string{
	"https://docker.m.daocloud.io",
	"https://docker.1ms.run",
}

// 检查并发与单项超时：并发太高会触发加速站限流（全量 71 个曾 30 个失败），
// 降到 3；单项要容纳多站重试，放宽到 75s。
const (
	checkConcurrency  = 3
	checkItemTimeout  = 75 * time.Second
	directHubTimeout  = 5 * time.Second // 直连官方最后一站的超时
	directHubMinSlack = 6 * time.Second // 剩余时间不足这个数就跳过直连
)

// mirrorRetryDelay 加速站失败重试间隔（变量便于测试置零）。
var mirrorRetryDelay = time.Second

// hubMirrorChain 组装 Docker Hub 兜底加速站顺序：
// 内置站（daocloud → 1ms）→ daemon 配置的加速站，归一化去重。
func hubMirrorChain(daemonMirrors []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, mirror := range append(append([]string{}, builtinHubMirrors...), daemonMirrors...) {
		n := docker.NormalizeMirrorURL(mirror)
		if n == "" || seen[n] {
			continue
		}
		seen[n] = true
		out = append(out, n)
	}
	return out
}

// registryMirrors 取 daemon 配置的镜像加速地址（缓存 5 分钟，失败返回空）。
func (h *Handler) registryMirrors(ctx context.Context) []string {
	h.mirrorsMu.Lock()
	defer h.mirrorsMu.Unlock()
	if !h.mirrorsAt.IsZero() && time.Since(h.mirrorsAt) < 5*time.Minute {
		return h.mirrors
	}
	mctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	mirrors, err := h.Docker.RegistryMirrors(mctx)
	if err != nil {
		return h.mirrors
	}
	h.mirrors = mirrors
	h.mirrorsAt = time.Now()
	return mirrors
}

// fallbackDigest daemon distribution 检查失败后的兜底链：
// Docker Hub 依次试内置加速站（daocloud → 1ms）→ daemon 配置的加速站（去重），
// 每站失败自动重试 1 次（间隔 1s，单站超时 15s）；最后才直连官方，
// 且仅当剩余时间充足时试（超时 5s，NAS 上直连必超时，不能拖垮整批）。
// 非 Docker Hub 保持直连其 registry。任一成功即返回 digest；
// 全失败按入口汇总每个入口的失败类型。
func (h *Handler) fallbackDigest(ctx context.Context, ref, username, password string) (string, error) {
	proxy := h.proxyURL()
	if !docker.IsDockerHubRef(ref) {
		return directDigest(ctx, ref, username, password, proxy)
	}
	var fails []string
	// 启用代理：先经代理直连官方 registry（代理就是为绕开直连不通而设）
	if proxy != "" {
		digest, err := directDigest(ctx, ref, username, password, proxy)
		if err == nil {
			return digest, nil
		}
		fails = append(fails, "经代理直连 registry-1.docker.io："+shortErr(err))
	}
	for _, mirror := range hubMirrorChain(h.registryMirrors(ctx)) {
		digest, err := mirrorDigestRetry(ctx, mirror, ref, username, password, proxy)
		if err == nil {
			return digest, nil
		}
		fails = append(fails, mirrorLabel(mirror)+"："+shortErr(err))
	}
	if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) < directHubMinSlack {
		fails = append(fails, "registry-1.docker.io 直连：剩余时间不足，跳过")
	} else if proxy != "" {
		// 已在链首经代理直连过，不重复
	} else {
		dctx, cancel := context.WithTimeout(ctx, directHubTimeout)
		digest, err := directDigest(dctx, ref, username, password, proxy)
		cancel()
		if err == nil {
			return digest, nil
		}
		fails = append(fails, "registry-1.docker.io 直连："+shortErr(err))
	}
	return "", fmt.Errorf("兜底全失败（%s）", strings.Join(fails, "；"))
}

// mirrorDigestRetry 经加速站查 digest，失败间隔 mirrorRetryDelay 重试 1 次。
func mirrorDigestRetry(ctx context.Context, mirror, ref, username, password, proxy string) (string, error) {
	digest, err := mirrorDigest(ctx, mirror, ref, username, password, proxy)
	if err == nil {
		return digest, nil
	}
	if mirrorRetryDelay > 0 {
		select {
		case <-ctx.Done():
			return "", err
		case <-time.After(mirrorRetryDelay):
		}
	}
	return mirrorDigest(ctx, mirror, ref, username, password, proxy)
}

// mirrorLabel 加速站入口短名（去 scheme），供失败汇总定位是哪个入口。
func mirrorLabel(mirror string) string {
	return strings.TrimPrefix(strings.TrimPrefix(mirror, "https://"), "http://")
}

// shortErr 把兜底错误压成一句简洁原因，保留关键尾部（失败类型），
// 不要只剩 URL 前缀、把 TLS 超时/EOF 这类尾巴截掉。
func shortErr(err error) string {
	msg := err.Error()
	switch {
	case strings.Contains(msg, "TLS handshake timeout"):
		return "TLS 握手超时"
	case strings.Contains(msg, "context deadline exceeded"),
		strings.Contains(msg, "i/o timeout"),
		strings.Contains(msg, "Client.Timeout"):
		return "超时"
	case strings.Contains(msg, "connection refused"):
		return "连接被拒绝"
	case strings.Contains(msg, "no such host"):
		return "DNS 解析失败"
	case strings.HasSuffix(msg, "EOF") || strings.Contains(msg, ": EOF"):
		return "连接被关闭（EOF）"
	}
	if i := strings.Index(msg, ": dial"); i > 0 {
		msg = msg[:i] + " 连接失败"
	}
	if len(msg) > 120 {
		msg = "…" + msg[len(msg)-117:]
	}
	return msg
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
	var remote string
	if h.proxyURL() != "" {
		// 启用代理：检查经代理出网，不走 daemon（daemon 不受应用代理影响）
		username, password, _ := h.credsFor(ref)
		remote, err = h.fallbackDigest(ctx, ref, username, password)
		if err != nil {
			err = fmt.Errorf("经代理检查失败（%v）", err)
		}
	} else {
		remote, err = h.Docker.DistributionDigest(ctx, ref, h.authFor(ref))
		if err != nil {
			// daemon 经镜像加速入口可能对 Docker Hub 返回 401，且 NAS 直连
			// registry-1 常不通：走加速站兜底链查 digest（见 fallbackDigest）
			username, password, _ := h.credsFor(ref)
			if direct, derr := h.fallbackDigest(ctx, ref, username, password); derr == nil {
				remote, err = direct, nil
			} else {
				err = fmt.Errorf("%w（%v）", err, derr)
			}
		}
	}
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
		// 经代理拉取导入的镜像无 RepoDigest，用拉取时记录的仓库 digest 对比
		if rec := h.pulledDigest(ref); rec != "" {
			local = []string{rec}
			info.LocalDigest = shortDigest(rec)
		} else {
			info.Status = "unknown"
			info.Message = "本地镜像无 RepoDigest（本地构建），无法对比；可直接拉取最新镜像"
			return info
		}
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
		sem := make(chan struct{}, checkConcurrency) // 并发上限，避免加速站限流
		var wg sync.WaitGroup
		for _, ref := range refs {
			wg.Add(1)
			go func(ref string) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				// daemon 检查 + 多站兜底重试都要时间，单项给 75s
				ctx, cancel := context.WithTimeout(context.Background(), checkItemTimeout)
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
		ref := h.resolveContainerRef(ctx, ct.ID, ct.Image)
		if _, ok := byImage[ref]; !ok {
			refs = append(refs, ref)
		}
		byImage[ref] = append(byImage[ref], ct)
	}
	tagIDs := h.tagImageIDs(ctx)
	job := h.startCheckJob("containers", refs, func(ref string, res updateInfo) []updateInfo {
		var rows []updateInfo
		for _, ct := range byImage[ref] {
			row := res
			row.ID = ct.ID
			row.Name = ct.Name()
			markNotApplied(&row, ref, ct.ImageID, tagIDs)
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

// stripImageDefaults 升级重建时去掉与旧镜像默认配置相同的字段，让新镜像的默认值生效。
// 容器 inspect 的 Config 是「旧镜像默认 + 用户覆盖」的合并结果：整份照抄到新镜像上，
// 会把旧 Entrypoint/Cmd/Env(PATH 等) 强加给新镜像——新镜像换了运行时/入口时就起不来
// （如 dysync 新镜像已无 dotnet，旧 Cmd 还在 exec dotnet）。与旧镜像相同的视为默认、删除；
// 不同的视为用户覆盖、保留。Env/Labels/ExposedPorts/Volumes 按条目比对。
func stripImageDefaults(createCfg, oldImageCfg map[string]any) {
	if oldImageCfg == nil {
		return
	}
	delete(createCfg, "OnBuild")
	for _, k := range []string{"Entrypoint", "Cmd", "WorkingDir", "User", "Healthcheck", "StopSignal", "Shell"} {
		if v, ok := createCfg[k]; ok && reflect.DeepEqual(v, oldImageCfg[k]) {
			delete(createCfg, k)
		}
	}
	// Env：只保留用户新增/改过的条目，旧镜像自带的（如 PATH）交给新镜像
	if env, ok := createCfg["Env"].([]any); ok {
		old := map[string]bool{}
		if oe, ok := oldImageCfg["Env"].([]any); ok {
			for _, e := range oe {
				old[fmt.Sprint(e)] = true
			}
		}
		var keep []any
		for _, e := range env {
			if !old[fmt.Sprint(e)] {
				keep = append(keep, e)
			}
		}
		if len(keep) == 0 {
			delete(createCfg, "Env")
		} else {
			createCfg["Env"] = keep
		}
	}
	// Labels/ExposedPorts/Volumes：只保留用户新增/改过的键
	for _, k := range []string{"Labels", "ExposedPorts", "Volumes"} {
		m, ok := createCfg[k].(map[string]any)
		if !ok {
			continue
		}
		old, _ := oldImageCfg[k].(map[string]any)
		for key, v := range m {
			if ov, exists := old[key]; exists && reflect.DeepEqual(v, ov) {
				delete(m, key)
			}
		}
		if len(m) == 0 {
			delete(createCfg, k)
		}
	}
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
	// 拉取前先记下旧镜像的默认配置，重建时据此区分用户覆盖与镜像默认（见 stripImageDefaults）
	var oldImageCfg map[string]any
	if usedID, _ := insp["Image"].(string); usedID != "" {
		if rawImg, err := h.Docker.InspectImage(ctx, usedID); err == nil {
			var img map[string]any
			if json.Unmarshal(rawImg, &img) == nil {
				oldImageCfg, _ = img["Config"].(map[string]any)
			}
		}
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
		if err := h.pullImage(ctx, imageRef, nil); err != nil {
			return nil, fmt.Errorf("拉取新镜像失败（原容器未动）：%w", err)
		}
		steps = append(steps, "第 2 步：镜像拉取完成，按原配置重建容器应用新镜像（端口/挂载/环境变量/网络/重启策略保留）")
	}
	stripImageDefaults(createCfg, oldImageCfg)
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
