// Package web 是墨舱的网页界面与 API：响应式 SPA，手机/电脑同功能。
// 安全：仅飞牛统一网关管理员（X-Trim-Isadmin）可进，无应用账号/密码；非网关请求一律拒绝。
// 所有写操作记审计日志。
package web

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/steven754/InkDock/internal/docker"
)

type auditEntry struct {
	Time   string `json:"time"`
	Actor  string `json:"actor"`
	Action string `json:"action"`
	Target string `json:"target"`
	Result string `json:"result"`
}

type execSession struct {
	conn   net.Conn
	mu     sync.Mutex
	buf    []byte
	closed bool
}

type Handler struct {
	DataDir string
	Docker  *docker.Client
	// NASBrowseRoots：NAS 文件浏览器快捷入口（空则探测 /vol1 等）；INK_NAS_ROOTS 可覆盖（测试用）
	NASBrowseRoots []string

	mu            sync.Mutex
	registries    []registry
	proxyCfg      proxyConfig
	pulledDigests map[string]string
	audit         []auditEntry
	execs         map[string]*execSession
	execSeq       int
	checkMu       sync.Mutex
	checkJobs     map[string]*checkJob
	checkSeq      int
	// daemon 镜像加速地址缓存（检查兜底用），5 分钟刷新
	mirrorsMu sync.Mutex
	mirrors   []string
	mirrorsAt time.Time
}

func New(dataDir string, dc *docker.Client) (*Handler, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		// 数据目录不可写不许启动失败：降级到临时目录（审计/凭据不持久，日志已警告）
		fallback := filepath.Join(os.TempDir(), "inkdock-data")
		_ = os.MkdirAll(fallback, 0o755)
		dataDir = fallback
	}
	h := &Handler{DataDir: dataDir, Docker: dc, execs: map[string]*execSession{}}
	if v := os.Getenv("INK_NAS_ROOTS"); v != "" {
		h.NASBrowseRoots = strings.Split(v, ":")
	}
	// 0.2.4 起无应用账号/密码：清理旧版遗留凭据文件，审计与仓库凭据保留，覆盖升级不报错。
	for _, legacy := range []string{"account.json", "initial-password.txt", "initial_admin_password", "reset_admin_password"} {
		_ = os.Remove(filepath.Join(dataDir, legacy))
	}
	if data, err := os.ReadFile(filepath.Join(dataDir, "audit.json")); err == nil {
		_ = json.Unmarshal(data, &h.audit)
	}
	if data, err := os.ReadFile(filepath.Join(dataDir, "registries.json")); err == nil {
		_ = json.Unmarshal(data, &h.registries)
	}
	loadProxyState(h)
	return h, nil
}

func (h *Handler) logAudit(actor, action, target string, err error) {
	result := "成功"
	if err != nil {
		result = "失败: " + err.Error()
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.audit = append([]auditEntry{{
		Time: time.Now().Format("2006-01-02 15:04:05"), Actor: actor,
		Action: action, Target: target, Result: result,
	}}, h.audit...)
	if len(h.audit) > 500 {
		h.audit = h.audit[:500]
	}
	data, _ := json.Marshal(h.audit)
	_ = os.WriteFile(filepath.Join(h.DataDir, "audit.json"), data, 0o600)
}

// ---------- 鉴权 ----------

type gatewayKey struct{}
type baseKey struct{}

// RecoverMiddleware：任何请求 panic（包括穿透/远程打开触发的异常路径）
// 只断开该请求并记录，绝不崩进程。
func RecoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("警告：请求 %s %s panic 已恢复：%v", r.Method, r.URL.Path, rec)
				http.Error(w, "墨舱内部错误（已记录日志，进程未退出），请刷新重试", http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// dockerGuidance 把 Docker 连接错误翻译成可执行的修复指引（总览页展示）。
func dockerGuidance(err error, socket string) string {
	msg := err.Error()
	switch {
	case strings.Contains(msg, "permission denied"):
		return fmt.Sprintf("Docker Socket 权限不足：%v。本版为 root 手动安装版（socket %s），正常不应出现此错误。处理：确认Docker 服务已启动后重启墨舱；仍不行请把此页截图发给开发者，并附应用日志 info.log。", err, socket)
	case strings.Contains(msg, "no such file"):
		return fmt.Sprintf("找不到 Docker Socket（%s）：%v。请先在飞牛应用中心启动 Docker 服务，再刷新本页（不用重启墨舱）。", socket, err)
	case strings.Contains(msg, "connection refused"):
		return fmt.Sprintf("Docker 服务未响应：%v。请确认 Docker 服务已启动，再刷新本页。", err)
	default:
		return fmt.Sprintf("连接 Docker 失败：%v。请确认 Docker 服务已启动。", err)
	}
}

func GatewayMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), gatewayKey{}, true)))
	})
}

func isGateway(r *http.Request) bool { return r.Context().Value(gatewayKey{}) == true }

func baseOf(r *http.Request) string {
	if v, ok := r.Context().Value(baseKey{}).(string); ok {
		return v
	}
	return ""
}

// actor 返回操作者标识；ok=false 表示拒绝进入。
func (h *Handler) actor(r *http.Request) (string, bool) {
	if isGateway(r) {
		// 网关入口：仅飞牛管理员。身份头只在 socket 入口可信。
		isAdmin := strings.ToLower(strings.TrimSpace(r.Header.Get("X-Trim-Isadmin")))
		if isAdmin == "true" || isAdmin == "1" {
			name := r.Header.Get("X-Trim-Username")
			if name == "" {
				name = "飞牛管理员"
			}
			return name + "（飞牛管理员）", true
		}
		// 记录身份头到达情况，便于定位 Connect/穿透下网关头是否完整（不记敏感值）
		log.Printf("网关请求被拒：X-Trim-Isadmin=%q X-Trim-Userid 存在=%v X-Trim-Username 存在=%v path=%s",
			isAdmin, r.Header.Get("X-Trim-Userid") != "", r.Header.Get("X-Trim-Username") != "", r.URL.Path)
		return "", false
	}
	// 非网关入口（伪造身份头/Basic Auth/直连）一律拒绝，不泄露任何数据。
	return "", false
}

func (h *Handler) auth(fn http.HandlerFunc, base string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actor, ok := h.actor(r)
		if !ok {
			http.Error(w, "墨舱仅限飞牛管理员账号使用：Docker 管理等同整机最高权限，普通用户不能进入。请用管理员账号登录飞牛后重试。", http.StatusForbidden)
			return
		}
		ctx := context.WithValue(r.Context(), baseKey{}, base)
		ctx = context.WithValue(ctx, actorKey{}, actor)
		fn(w, r.WithContext(ctx))
	}
}

type actorKey struct{}

func actorOf(r *http.Request) string {
	if v, ok := r.Context().Value(actorKey{}).(string); ok {
		return v
	}
	return "unknown"
}

// ---------- 路由 ----------

func (h *Handler) Register(mux *http.ServeMux, prefix string) {
	base := strings.TrimSuffix(prefix, "/")
	reg := func(pattern string, fn http.HandlerFunc) {
		mux.HandleFunc(base+pattern, h.auth(fn, base))
	}
	reg("/", h.index)
	reg("/manifest.webmanifest", h.manifest)
	reg("/icon-192.png", h.icon)
	reg("/api/overview", h.apiOverview)
	reg("/api/containers", h.apiContainers)
	reg("/api/containers/action", h.apiContainerAction)
	reg("/api/containers/inspect", h.apiContainerInspect)
	reg("/api/containers/logs", h.apiContainerLogs)
	reg("/api/containers/recreate", h.apiContainerRecreate)
	reg("/api/exec/start", h.apiExecStart)
	reg("/api/exec/output", h.apiExecOutput)
	reg("/api/exec/input", h.apiExecInput)
	reg("/api/exec/close", h.apiExecClose)
	reg("/api/images", h.apiImages)
	reg("/api/images/pull", h.apiImagePull)
	reg("/api/images/action", h.apiImageAction)
	reg("/api/images/inspect", h.apiImageInspect)
	reg("/api/compose", h.apiCompose)
	reg("/api/compose/action", h.apiComposeAction)
	reg("/api/volumes", h.apiVolumes)
	reg("/api/volumes/action", h.apiVolumeAction)
	reg("/api/networks", h.apiNetworks)
	reg("/api/networks/action", h.apiNetworkAction)
	reg("/api/networks/inspect", h.apiNetworkInspect)
	reg("/api/events", h.apiEvents)
	reg("/api/audit", h.apiAudit)
	reg("/api/settings", h.apiSettings)
	reg("/api/settings/proxy", h.apiProxy)
	reg("/api/containers/check-updates", h.apiCheckUpdates)
	reg("/api/containers/upgrade", h.apiContainerUpgrade)
	reg("/api/containers/upgrade-all", h.apiUpgradeAll)
	reg("/api/containers/apply-image", h.apiContainerApplyImage)
	reg("/api/images/check-updates", h.apiImageCheckUpdates)
	reg("/api/check-updates/status", h.apiCheckStatus)
	reg("/api/containers/create", h.apiContainerCreate)
	reg("/api/containers/rename", h.apiContainerRename)
	reg("/api/containers/commit", h.apiContainerCommit)
	reg("/api/containers/export", h.apiContainerExport)
	reg("/api/images/search", h.apiImageSearch)
	reg("/api/images/tag", h.apiImageTag)
	reg("/api/images/push", h.apiImagePush)
	reg("/api/images/history", h.apiImageHistory)
	reg("/api/images/export", h.apiImageExport)
	reg("/api/images/import", h.apiImageImport)
	reg("/api/images/build", h.apiImageBuild)
	reg("/api/prune", h.apiPrune)
	reg("/api/volumes/inspect", h.apiVolumeInspect)
	reg("/api/networks/connect", h.apiNetworkConnect)
	reg("/api/registries", h.apiRegistries)
	reg("/api/compose/projects", h.apiComposeProjects)
	reg("/api/compose/deploy", h.apiComposeDeploy)
	reg("/api/compose/delete", h.apiComposeDelete)
	reg("/api/nas/list", h.apiNASList)
	reg("/api/nas/read", h.apiNASRead)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, err error) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusBadGateway)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

func (h *Handler) index(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != baseOf(r)+"/" && r.URL.Path != baseOf(r) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = io.WriteString(w, strings.ReplaceAll(indexHTML, "__BASE__", baseOf(r)))
}

func (h *Handler) manifest(w http.ResponseWriter, r *http.Request) {
	base := baseOf(r)
	writeJSON(w, map[string]any{
		"name": "墨舱 InkDock", "short_name": "墨舱", "start_url": base + "/",
		"scope": base + "/", "display": "standalone",
		"background_color": "#1e262c", "theme_color": "#1e262c",
		"icons": []map[string]string{{"src": base + "/icon-192.png", "sizes": "192x192", "type": "image/png"}},
	})
}

func (h *Handler) icon(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "image/png")
	_, _ = w.Write(iconPNG)
}

// ---------- API ----------

func (h *Handler) apiOverview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	ver, err := h.Docker.Version(ctx)
	if err != nil {
		writeErr(w, fmt.Errorf("%s", dockerGuidance(err, h.Docker.SocketPath)))
		return
	}
	info, _ := h.Docker.Info(ctx)
	df, _ := h.Docker.DiskUsage(ctx)
	vols, _ := h.Docker.Volumes(ctx)
	nets, _ := h.Docker.Networks(ctx)
	// 容器未应用新镜像数：本地镜像 ID 对比，总览直接给数，不依赖进过容器页
	notApplied := 0
	if cts, err := h.Docker.Containers(ctx); err == nil {
		tagIDs := h.tagImageIDs(ctx)
		for _, ct := range cts {
			var probe updateInfo
			markNotApplied(&probe, h.resolveContainerRef(ctx, ct.ID, ct.Image), ct.ImageID, tagIDs)
			if probe.NotApplied {
				notApplied++
			}
		}
	}
	writeJSON(w, map[string]any{
		"version": ver, "info": info, "df": df,
		"volumes": len(vols), "networks": len(nets),
		"notApplied": notApplied,
		"socket":     h.Docker.SocketPath, "actor": actorOf(r),
	})
}

type containerView struct {
	docker.Container
	Name         string        `json:"name"`
	ImageDisplay string        `json:"imageDisplay"`
	Project      string        `json:"project,omitempty"`
	Service      string        `json:"service,omitempty"`
	Stats        *docker.Stats `json:"stats,omitempty"`
	// NotApplied：本地 tag 已指向新镜像，但容器创建时用的镜像 ID 与 tag 当前 ID 不一致。
	// 只比镜像 ID 不看 tag 名，latest 也能区分；列表直接给出，不必先点检查更新。
	NotApplied       bool   `json:"notApplied,omitempty"`
	ContainerImageID string `json:"containerImageId,omitempty"`
	TagImageID       string `json:"tagImageId,omitempty"`
}

func (h *Handler) apiContainers(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	list, err := h.Docker.Containers(ctx)
	if err != nil {
		writeErr(w, err)
		return
	}
	withStats := r.URL.Query().Get("stats") == "1"
	// 镜像 ID -> 标签映射：容器 Image 为 sha256 摘要时显示镜像名:tag
	tagByID := map[string]string{}
	tagIDs := map[string]string{} // tag -> 当前镜像 ID
	if imgs, err := h.Docker.Images(ctx); err == nil {
		for _, im := range imgs {
			for _, t := range im.RepoTags {
				if t != "<none>:<none>" && tagByID[im.ID] == "" {
					tagByID[im.ID] = t
				}
				if t != "" && t != "<none>:<none>" {
					tagIDs[normalizeRef(t)] = im.ID
				}
			}
		}
	}
	views := make([]containerView, 0, len(list))
	var wg sync.WaitGroup
	for _, ct := range list {
		// 旧镜像被新 tag 顶掉变无标签时，列表 Image 只剩摘要；找回创建时的原始 tag，
		// 显示和未应用判定都用它（dysync 升级回滚后即此情形）。
		ref := h.resolveContainerRef(ctx, ct.ID, ct.Image)
		display := ref
		if strings.HasPrefix(display, "sha256:") {
			if t := tagByID[ct.ImageID]; t != "" {
				display = t
			} else if t := tagByID[ct.Image]; t != "" {
				display = t
			}
		}
		v := containerView{Container: ct, Name: ct.Name(), ImageDisplay: display,
			Project: ct.Labels["com.docker.compose.project"],
			Service: ct.Labels["com.docker.compose.service"]}
		var probe updateInfo
		markNotApplied(&probe, ref, ct.ImageID, tagIDs)
		v.NotApplied = probe.NotApplied
		v.ContainerImageID = probe.ContainerImageID
		v.TagImageID = probe.TagImageID
		views = append(views, v)
	}
	if withStats {
		for i := range views {
			if views[i].State != "running" {
				continue
			}
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				sctx, cancel := context.WithTimeout(ctx, 4*time.Second)
				defer cancel()
				if s, err := h.Docker.ContainerStats(sctx, views[i].ID); err == nil {
					views[i].Stats = s
				}
			}(i)
		}
		wg.Wait()
	}
	sort.Slice(views, func(i, j int) bool {
		if (views[i].State == "running") != (views[j].State == "running") {
			return views[i].State == "running"
		}
		return views[i].Name < views[j].Name
	})
	writeJSON(w, views)
}

func (h *Handler) apiContainerAction(w http.ResponseWriter, r *http.Request) {
	var req struct{ ID, Action, Name string }
	_ = json.NewDecoder(r.Body).Decode(&req)
	err := h.Docker.ContainerAction(r.Context(), req.ID, req.Action)
	h.logAudit(actorOf(r), "容器"+req.Action, req.Name+" ("+shortID(req.ID)+")", err)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func shortID(id string) string {
	if len(id) > 12 {
		return id[:12]
	}
	return id
}

func (h *Handler) apiContainerInspect(w http.ResponseWriter, r *http.Request) {
	raw, err := h.Docker.InspectContainer(r.Context(), r.URL.Query().Get("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write(raw)
}

func (h *Handler) apiContainerLogs(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	tail := r.URL.Query().Get("tail")
	if tail == "" {
		tail = "500"
	}
	follow := r.URL.Query().Get("follow") == "1"
	download := r.URL.Query().Get("download") == "1"
	rc, err := h.Docker.Logs(r.Context(), id, tail, follow && !download)
	if err != nil {
		writeErr(w, err)
		return
	}
	defer rc.Close()
	if download {
		w.Header().Set("Content-Disposition", "attachment; filename=container-"+shortID(id)+".log")
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	fl, _ := w.(http.Flusher)
	buf := make([]byte, 4096)
	for {
		n, err := rc.Read(buf)
		if n > 0 {
			_, _ = w.Write(buf[:n])
			if fl != nil {
				fl.Flush()
			}
		}
		if err != nil {
			return
		}
	}
}

// recreate：改端口/挂载/环境变量/重启策略后保留其余配置重建，失败回滚。
func (h *Handler) apiContainerRecreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID      string   `json:"id"`
		Env     []string `json:"env"`
		Ports   []string `json:"ports"`   // "宿主:容器[/tcp]"
		Volumes []string `json:"volumes"` // "宿主路径:容器路径[:ro]"
		Restart string   `json:"restart"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	ctx := r.Context()
	raw, err := h.Docker.InspectContainer(ctx, req.ID)
	if err != nil {
		writeErr(w, err)
		return
	}
	var insp map[string]any
	if err := json.Unmarshal(raw, &insp); err != nil {
		writeErr(w, err)
		return
	}
	name := strings.TrimPrefix(fmt.Sprint(insp["Name"]), "/")
	cfg, _ := insp["Config"].(map[string]any)
	host, _ := insp["HostConfig"].(map[string]any)
	if cfg == nil {
		cfg = map[string]any{}
	}
	if host == nil {
		host = map[string]any{}
	}
	// 清理创建时不接受的字段
	for _, k := range []string{"Hostname", "Domainname", "MacAddress"} {
		delete(cfg, k)
	}
	if req.Env != nil {
		env := make([]any, len(req.Env))
		for i, e := range req.Env {
			env[i] = e
		}
		cfg["Env"] = env
	}
	if req.Ports != nil {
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
			if len(parts) == 2 {
				hostPort, contPort = parts[0], parts[1]
			} else {
				contPort = parts[0]
			}
			key := contPort + "/" + proto
			exposed[key] = map[string]any{}
			if hostPort != "" {
				bindings[key] = []any{map[string]any{"HostPort": hostPort}}
			}
		}
		cfg["ExposedPorts"] = exposed
		host["PortBindings"] = bindings
	}
	if req.Volumes != nil {
		binds := make([]any, 0, len(req.Volumes))
		for _, v := range req.Volumes {
			if v = strings.TrimSpace(v); v != "" {
				binds = append(binds, v)
			}
		}
		host["Binds"] = binds
	}
	if req.Restart != "" {
		host["RestartPolicy"] = map[string]any{"Name": req.Restart}
	}
	createCfg := map[string]any{}
	for k, v := range cfg {
		createCfg[k] = v
	}
	createCfg["HostConfig"] = host
	// 网络：保留原网络模式的自定义网络连接
	if netSettings, ok := insp["NetworkSettings"].(map[string]any); ok {
		if nets, ok := netSettings["Networks"].(map[string]any); ok && len(nets) > 0 {
			endpoints := map[string]any{}
			for n := range nets {
				endpoints[n] = map[string]any{}
			}
			createCfg["NetworkingConfig"] = map[string]any{"EndpointsConfig": endpoints}
		}
	}
	wasRunning := false
	if st, ok := insp["State"].(map[string]any); ok {
		wasRunning, _ = st["Running"].(bool)
	}
	newID, err := h.recreateWithConfig(ctx, req.ID, name, createCfg, wasRunning)
	if err != nil {
		h.logAudit(actorOf(r), "容器重建", name, err)
		writeErr(w, fmt.Errorf("重建失败：%w", err))
		return
	}
	h.logAudit(actorOf(r), "容器重建", name, nil)
	writeJSON(w, map[string]any{"ok": true, "id": newID})
}

// ---------- 终端 exec（长轮询）----------

func (h *Handler) apiExecStart(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID  string `json:"id"`
		Cmd string `json:"cmd"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.Cmd == "" {
		req.Cmd = "/bin/sh"
	}
	execID, err := h.Docker.ExecCreate(r.Context(), req.ID, []string{req.Cmd})
	if err != nil {
		// 常见原因：容器无 /bin/sh，试 /bin/bash
		execID, err = h.Docker.ExecCreate(r.Context(), req.ID, []string{"/bin/bash"})
		if err != nil {
			writeErr(w, err)
			return
		}
	}
	conn, err := h.Docker.ExecStart(execID)
	if err != nil {
		writeErr(w, err)
		return
	}
	h.mu.Lock()
	h.execSeq++
	sid := "exec-" + strconv.Itoa(h.execSeq)
	sess := &execSession{conn: conn}
	h.execs[sid] = sess
	h.mu.Unlock()
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := conn.Read(buf)
			if n > 0 {
				sess.mu.Lock()
				sess.buf = append(sess.buf, buf[:n]...)
				if len(sess.buf) > 512<<10 {
					sess.buf = sess.buf[len(sess.buf)-(512<<10):]
				}
				sess.mu.Unlock()
			}
			if err != nil {
				sess.mu.Lock()
				sess.closed = true
				sess.mu.Unlock()
				return
			}
		}
	}()
	// 会话兜底清理：穿透断开/页面关闭未调 close 时，30 分钟后自动回收，不泄漏连接
	time.AfterFunc(30*time.Minute, func() {
		conn.Close()
		h.mu.Lock()
		delete(h.execs, sid)
		h.mu.Unlock()
	})
	h.logAudit(actorOf(r), "终端exec", shortID(req.ID)+" "+req.Cmd, nil)
	writeJSON(w, map[string]string{"session": sid})
}

func (h *Handler) getExec(sid string) *execSession {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.execs[sid]
}

func (h *Handler) apiExecOutput(w http.ResponseWriter, r *http.Request) {
	sess := h.getExec(r.URL.Query().Get("session"))
	if sess == nil {
		writeErr(w, fmt.Errorf("终端会话不存在"))
		return
	}
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	// 长轮询最多等 2 秒有新输出
	deadline := time.Now().Add(2 * time.Second)
	for {
		sess.mu.Lock()
		total := len(sess.buf)
		closed := sess.closed
		var chunk []byte
		if offset < total {
			chunk = append(chunk, sess.buf[offset:]...)
		}
		sess.mu.Unlock()
		if len(chunk) > 0 || closed || time.Now().After(deadline) {
			writeJSON(w, map[string]any{"data": string(chunk), "offset": total, "closed": closed})
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func (h *Handler) apiExecInput(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Session string `json:"session"`
		Data    string `json:"data"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	sess := h.getExec(req.Session)
	if sess == nil {
		writeErr(w, fmt.Errorf("终端会话不存在"))
		return
	}
	if _, err := io.WriteString(sess.conn, req.Data); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (h *Handler) apiExecClose(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Session string `json:"session"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if sess := h.getExec(req.Session); sess != nil {
		sess.conn.Close()
		h.mu.Lock()
		delete(h.execs, req.Session)
		h.mu.Unlock()
	}
	writeJSON(w, map[string]bool{"ok": true})
}

// ---------- 镜像 ----------

type imageView struct {
	docker.Image
	// ContainersNotApplied：镜像已更新（tag 指向本镜像）但仍在用旧镜像的容器数。
	ContainersNotApplied int `json:"containersNotApplied,omitempty"`
	// UsedByCount/UsedByNames：正使用本镜像（容器 ImageID == 镜像 ID）的容器数与名称，
	// 无标签旧镜像同样算使用中（靠 ID 对，不靠标签）。
	UsedByCount int      `json:"usedByCount"`
	UsedByNames []string `json:"usedByNames,omitempty"`
}

func (h *Handler) apiImages(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	list, err := h.Docker.Images(ctx)
	if err != nil {
		writeErr(w, err)
		return
	}
	views := make([]imageView, 0, len(list))
	for _, im := range list {
		views = append(views, imageView{Image: im})
	}
	if cts, err := h.Docker.Containers(ctx); err == nil {
		for i := range views {
			tags := map[string]bool{}
			for _, t := range views[i].RepoTags {
				tags[normalizeRef(t)] = true
			}
			for _, ct := range cts {
				if ct.ImageID != "" && ct.ImageID == views[i].ID {
					views[i].UsedByCount++
					views[i].UsedByNames = append(views[i].UsedByNames, ct.Name())
				}
				if tags[normalizeRef(ct.Image)] && ct.ImageID != "" && ct.ImageID != views[i].ID {
					views[i].ContainersNotApplied++
				}
			}
		}
	}
	writeJSON(w, views)
}

func (h *Handler) apiImagePull(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Ref string `json:"ref"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
	fl, _ := w.(http.Flusher)
	err := h.pullImage(r.Context(), req.Ref, &flushWriter{w: w, fl: fl})
	h.logAudit(actorOf(r), "拉取镜像", req.Ref, err)
	if err != nil {
		fmt.Fprintf(w, "{\"error\":%q}\n", err.Error())
	}
}

type flushWriter struct {
	w  io.Writer
	fl http.Flusher
}

func (f *flushWriter) Write(p []byte) (int, error) {
	n, err := f.w.Write(p)
	if f.fl != nil {
		f.fl.Flush()
	}
	return n, err
}

func (h *Handler) apiImageAction(w http.ResponseWriter, r *http.Request) {
	var req struct{ ID, Action, Name string }
	_ = json.NewDecoder(r.Body).Decode(&req)
	var err error
	var extra json.RawMessage
	switch req.Action {
	case "remove":
		err = h.Docker.RemoveImage(r.Context(), req.ID)
	case "prune":
		extra, err = h.Docker.PruneImages(r.Context())
	default:
		err = fmt.Errorf("未知操作 %s", req.Action)
	}
	h.logAudit(actorOf(r), "镜像"+req.Action, req.Name, err)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, map[string]any{"ok": true, "result": extra})
}

func (h *Handler) apiImageInspect(w http.ResponseWriter, r *http.Request) {
	raw, err := h.Docker.InspectImage(r.Context(), r.URL.Query().Get("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write(raw)
}

// ---------- Compose ----------

func (h *Handler) apiCompose(w http.ResponseWriter, r *http.Request) {
	list, err := h.Docker.Containers(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	type project struct {
		Name       string          `json:"name"`
		Containers []containerView `json:"containers"`
		Running    int             `json:"running"`
	}
	groups := map[string]*project{}
	var order []string
	for _, ct := range list {
		p := ct.Labels["com.docker.compose.project"]
		if p == "" {
			continue
		}
		g, ok := groups[p]
		if !ok {
			g = &project{Name: p}
			groups[p] = g
			order = append(order, p)
		}
		g.Containers = append(g.Containers, containerView{Container: ct, Name: ct.Name(),
			Project: p, Service: ct.Labels["com.docker.compose.service"]})
		if ct.State == "running" {
			g.Running++
		}
	}
	sort.Strings(order)
	out := []project{}
	for _, name := range order {
		out = append(out, *groups[name])
	}
	writeJSON(w, out)
}

func (h *Handler) apiComposeAction(w http.ResponseWriter, r *http.Request) {
	var req struct{ Project, Action string }
	_ = json.NewDecoder(r.Body).Decode(&req)
	list, err := h.Docker.Containers(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	var firstErr error
	count := 0
	for _, ct := range list {
		if ct.Labels["com.docker.compose.project"] != req.Project {
			continue
		}
		count++
		if err := h.Docker.ContainerAction(r.Context(), ct.ID, req.Action); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	h.logAudit(actorOf(r), "Compose"+req.Action, req.Project, firstErr)
	if firstErr != nil {
		writeErr(w, firstErr)
		return
	}
	writeJSON(w, map[string]any{"ok": true, "count": count})
}

// ---------- 卷 / 网络 ----------

func (h *Handler) apiVolumes(w http.ResponseWriter, r *http.Request) {
	list, err := h.Docker.Volumes(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, list)
}

func (h *Handler) apiVolumeAction(w http.ResponseWriter, r *http.Request) {
	var req struct{ Name, Action string }
	_ = json.NewDecoder(r.Body).Decode(&req)
	var err error
	switch req.Action {
	case "create":
		err = h.Docker.CreateVolume(r.Context(), req.Name)
	case "remove":
		err = h.Docker.RemoveVolume(r.Context(), req.Name)
	default:
		err = fmt.Errorf("未知操作 %s", req.Action)
	}
	h.logAudit(actorOf(r), "卷"+req.Action, req.Name, err)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (h *Handler) apiNetworks(w http.ResponseWriter, r *http.Request) {
	list, err := h.Docker.Networks(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, list)
}

func (h *Handler) apiNetworkAction(w http.ResponseWriter, r *http.Request) {
	var req struct{ ID, Name, Driver, Action string }
	_ = json.NewDecoder(r.Body).Decode(&req)
	var err error
	switch req.Action {
	case "create":
		err = h.Docker.CreateNetwork(r.Context(), req.Name, req.Driver)
	case "remove":
		err = h.Docker.RemoveNetwork(r.Context(), req.ID)
	default:
		err = fmt.Errorf("未知操作 %s", req.Action)
	}
	h.logAudit(actorOf(r), "网络"+req.Action, req.Name, err)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (h *Handler) apiNetworkInspect(w http.ResponseWriter, r *http.Request) {
	raw, err := h.Docker.InspectNetwork(r.Context(), r.URL.Query().Get("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write(raw)
}

// ---------- 事件 / 审计 / 设置 ----------

func (h *Handler) apiEvents(w http.ResponseWriter, r *http.Request) {
	events, err := h.Docker.Events(r.Context(), time.Now().Add(-24*time.Hour))
	if err != nil {
		writeErr(w, err)
		return
	}
	// 最新在前，最多 200 条
	for i, j := 0, len(events)-1; i < j; i, j = i+1, j-1 {
		events[i], events[j] = events[j], events[i]
	}
	if len(events) > 200 {
		events = events[:200]
	}
	writeJSON(w, events)
}

func (h *Handler) apiAudit(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := h.audit
	if out == nil {
		out = []auditEntry{}
	}
	writeJSON(w, out)
}

func (h *Handler) apiSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{
		"socket": h.Docker.SocketPath, "actor": actorOf(r),
		"gateway": isGateway(r),
	})
}
