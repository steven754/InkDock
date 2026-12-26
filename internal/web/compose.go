package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Compose YAML 部署（常用子集）：services 下 image/container_name/restart/
// ports/volumes/environment/command/networks/depends_on。
// 项目文件保存在数据目录 compose/<项目>.yaml，可编辑后重新部署。

type composeService struct {
	Name          string
	Image         string
	ContainerName string
	Restart       string
	Command       string
	Ports         []string
	Volumes       []string
	Env           []string
	EnvFile       bool // env_file: 引用上传的 .env，整表注入
	Networks      []string
	DependsOn     []string
}

var yamlKeyRe = regexp.MustCompile(`^([A-Za-z0-9_.-]+):\s*(.*)$`)

func yamlScalar(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && ((s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'')) {
		return s[1 : len(s)-1]
	}
	// 去行尾注释（简单处理：空格+#）
	if i := strings.Index(s, " #"); i >= 0 {
		s = strings.TrimSpace(s[:i])
	}
	return s
}

func parseInlineList(s string) []string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
		inner := strings.TrimSpace(s[1 : len(s)-1])
		if inner == "" {
			return nil
		}
		parts := strings.Split(inner, ",")
		out := make([]string, 0, len(parts))
		for _, p := range parts {
			out = append(out, yamlScalar(p))
		}
		return out
	}
	return []string{yamlScalar(s)}
}

// parseCompose 解析常用子集，返回服务列表（depends_on 拓扑排序）。
func parseCompose(yamlText string) ([]composeService, error) {
	lines := strings.Split(yamlText, "\n")
	services := map[string]*composeService{}
	var order []string
	inServices := false
	var cur *composeService
	curKey := ""
	envMap := false
	for _, raw := range lines {
		if strings.TrimSpace(raw) == "" || strings.HasPrefix(strings.TrimSpace(raw), "#") {
			continue
		}
		indent := len(raw) - len(strings.TrimLeft(raw, " "))
		trimmed := strings.TrimSpace(raw)
		if indent == 0 {
			inServices = trimmed == "services:"
			cur = nil
			curKey = ""
			continue
		}
		if !inServices {
			continue
		}
		if indent == 2 && strings.HasSuffix(trimmed, ":") && !strings.HasPrefix(trimmed, "-") {
			name := strings.TrimSuffix(trimmed, ":")
			cur = &composeService{Name: name}
			services[name] = cur
			order = append(order, name)
			curKey = ""
			continue
		}
		if cur == nil {
			continue
		}
		if strings.HasPrefix(trimmed, "- ") || trimmed == "-" {
			item := yamlScalar(strings.TrimSpace(strings.TrimPrefix(trimmed, "-")))
			switch curKey {
			case "ports":
				cur.Ports = append(cur.Ports, item)
			case "volumes":
				cur.Volumes = append(cur.Volumes, item)
			case "environment":
				cur.Env = append(cur.Env, item)
			case "env_file":
				cur.EnvFile = true
			case "networks":
				cur.Networks = append(cur.Networks, item)
			case "depends_on":
				cur.DependsOn = append(cur.DependsOn, item)
			case "command":
				if cur.Command != "" {
					cur.Command += " "
				}
				cur.Command += item
			}
			continue
		}
		m := yamlKeyRe.FindStringSubmatch(trimmed)
		if m == nil {
			continue
		}
		key, val := m[1], strings.TrimSpace(m[2])
		if indent >= 6 && envMap && curKey == "environment" {
			cur.Env = append(cur.Env, key+"="+yamlScalar(val))
			continue
		}
		if indent >= 6 && curKey == "depends_on" {
			// depends_on 长语法：服务名: condition:...
			cur.DependsOn = append(cur.DependsOn, key)
			continue
		}
		curKey = key
		envMap = false
		switch key {
		case "image":
			cur.Image = yamlScalar(val)
		case "container_name":
			cur.ContainerName = yamlScalar(val)
		case "restart":
			cur.Restart = yamlScalar(val)
		case "command":
			if val != "" {
				cur.Command = strings.Join(parseInlineList(val), " ")
			}
		case "ports":
			if val != "" {
				cur.Ports = append(cur.Ports, parseInlineList(val)...)
			}
		case "volumes":
			if val != "" {
				cur.Volumes = append(cur.Volumes, parseInlineList(val)...)
			}
		case "environment":
			if val != "" {
				cur.Env = append(cur.Env, parseInlineList(val)...)
			} else {
				envMap = true
			}
		case "env_file":
			cur.EnvFile = true
		case "networks":
			if val != "" {
				cur.Networks = append(cur.Networks, parseInlineList(val)...)
			}
		case "depends_on":
			if val != "" {
				cur.DependsOn = append(cur.DependsOn, parseInlineList(val)...)
			}
		}
	}
	if len(order) == 0 {
		return nil, fmt.Errorf("未解析到 services，请检查 YAML（需顶层 services:，服务缩进 2 空格）")
	}
	// 拓扑排序（depends_on 在前），环则按原序
	var sorted []composeService
	done := map[string]bool{}
	var visit func(name string, depth int)
	visit = func(name string, depth int) {
		if done[name] || depth > 50 {
			return
		}
		done[name] = true
		svc := services[name]
		if svc == nil {
			return
		}
		for _, dep := range svc.DependsOn {
			visit(dep, depth+1)
		}
		sorted = append(sorted, *svc)
	}
	for _, name := range order {
		visit(name, 0)
	}
	for _, svc := range sorted {
		if svc.Image == "" {
			return nil, fmt.Errorf("服务 %s 缺少 image（本版不支持 build:，请先构建/拉取镜像后填 image）", svc.Name)
		}
	}
	return sorted, nil
}

// parseDotEnv 解析 .env 内容（KEY=VALUE，支持 export 前缀、引号、# 注释）。
func parseDotEnv(text string) (map[string]string, []string) {
	vars := map[string]string{}
	var order []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		i := strings.Index(line, "=")
		if i <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:i])
		val := strings.TrimSpace(line[i+1:])
		if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'')) {
			val = val[1 : len(val)-1]
		} else if j := strings.Index(val, " #"); j >= 0 {
			val = strings.TrimSpace(val[:j])
		}
		if _, seen := vars[key]; !seen {
			order = append(order, key)
		}
		vars[key] = val
	}
	return vars, order
}

var (
	envBraceRe = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)(:?-[^}]*)?\}`)
	envBareRe  = regexp.MustCompile(`\$([A-Za-z_][A-Za-z0-9_]*)`)
)

// substituteEnv 把 YAML 里的 ${VAR} / ${VAR:-默认} / $VAR 用 .env 变量替换（$$ 为转义）。
func substituteEnv(yamlText string, vars map[string]string) string {
	const placeholder = "\x00inkdock-dollar\x00"
	yamlText = strings.ReplaceAll(yamlText, "$$", placeholder)
	yamlText = envBraceRe.ReplaceAllStringFunc(yamlText, func(m string) string {
		parts := envBraceRe.FindStringSubmatch(m)
		if v, ok := vars[parts[1]]; ok && v != "" {
			return v
		}
		if parts[2] != "" {
			return strings.TrimPrefix(strings.TrimPrefix(parts[2], ":-"), "-")
		}
		return vars[parts[1]]
	})
	yamlText = envBareRe.ReplaceAllStringFunc(yamlText, func(m string) string {
		return vars[envBareRe.FindStringSubmatch(m)[1]]
	})
	return strings.ReplaceAll(yamlText, placeholder, "$")
}

func (h *Handler) composeDir() string {
	dir := filepath.Join(h.DataDir, "compose")
	_ = os.MkdirAll(dir, 0o755)
	return dir
}

var projectNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)

func (h *Handler) apiComposeProjects(w http.ResponseWriter, r *http.Request) {
	// 已保存项目 + 运行中分组合并在前端；这里返回保存的 YAML 列表
	entries, _ := os.ReadDir(h.composeDir())
	type proj struct {
		Name string `json:"name"`
		YAML string `json:"yaml"`
		Env  string `json:"env,omitempty"`
	}
	out := []proj{}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".yaml") {
			data, _ := os.ReadFile(filepath.Join(h.composeDir(), e.Name()))
			name := strings.TrimSuffix(e.Name(), ".yaml")
			envData, _ := os.ReadFile(filepath.Join(h.composeDir(), name+".env"))
			out = append(out, proj{Name: name, YAML: string(data), Env: string(envData)})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	writeJSON(w, out)
}

func (h *Handler) apiComposeDeploy(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Project string `json:"project"`
		YAML    string `json:"yaml"`
		Env     string `json:"env"` // .env 文件内容（可选）：变量替换 + env_file 注入
		Pull    bool   `json:"pull"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if !projectNameRe.MatchString(req.Project) {
		writeErr(w, fmt.Errorf("项目名只能用字母/数字/._-"))
		return
	}
	vars, varOrder := parseDotEnv(req.Env)
	services, err := parseCompose(substituteEnv(req.YAML, vars))
	if err != nil {
		writeErr(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Minute)
	defer cancel()
	// 保存项目文件
	_ = os.WriteFile(filepath.Join(h.composeDir(), req.Project+".yaml"), []byte(req.YAML), 0o600)
	if strings.TrimSpace(req.Env) != "" {
		_ = os.WriteFile(filepath.Join(h.composeDir(), req.Project+".env"), []byte(req.Env), 0o600)
	} else {
		_ = os.Remove(filepath.Join(h.composeDir(), req.Project+".env"))
	}
	// 项目默认网络
	netName := req.Project + "_default"
	_ = h.Docker.CreateNetwork(ctx, netName, "bridge") // 已存在则忽略错误
	steps := []string{}
	for _, svc := range services {
		if req.Pull {
			if err := h.Docker.PullAuth(ctx, svc.Image, h.authFor(svc.Image), nil); err != nil {
				h.logAudit(actorOf(r), "Compose部署", req.Project+"/"+svc.Name, err)
				writeErr(w, fmt.Errorf("服务 %s 拉取镜像 %s 失败：%w", svc.Name, svc.Image, err))
				return
			}
			steps = append(steps, svc.Name+": 镜像已拉取")
		}
		cname := svc.ContainerName
		if cname == "" {
			cname = req.Project + "-" + svc.Name + "-1"
		}
		// 同名旧容器先停删（重新部署语义，卷保留）
		_ = h.Docker.ContainerAction(ctx, cname, "remove")
		network := netName
		if len(svc.Networks) > 0 && svc.Networks[0] != "default" {
			network = svc.Networks[0]
			_ = h.Docker.CreateNetwork(ctx, network, "bridge")
		}
		env := svc.Env
		if svc.EnvFile && len(varOrder) > 0 {
			// env_file 整表注入在前，environment 显式值在后（同名以后者为准）
			merged := make([]string, 0, len(varOrder)+len(svc.Env))
			for _, k := range varOrder {
				merged = append(merged, k+"="+vars[k])
			}
			env = append(merged, svc.Env...)
		}
		id, err := h.Docker.CreateContainer(ctx, cname, buildCreateFromReq(createReq{
			Name: cname, Image: svc.Image, Ports: svc.Ports, Volumes: svc.Volumes,
			Env: env, Restart: svc.Restart, Command: svc.Command, Network: network,
			Labels: map[string]string{
				"com.docker.compose.project": req.Project,
				"com.docker.compose.service": svc.Name,
			},
		}))
		if err != nil {
			h.logAudit(actorOf(r), "Compose部署", req.Project+"/"+svc.Name, err)
			writeErr(w, fmt.Errorf("服务 %s 创建失败：%w", svc.Name, err))
			return
		}
		if err := h.Docker.ContainerAction(ctx, id, "start"); err != nil {
			h.logAudit(actorOf(r), "Compose部署", req.Project+"/"+svc.Name, err)
			writeErr(w, fmt.Errorf("服务 %s 启动失败：%w", svc.Name, err))
			return
		}
		steps = append(steps, svc.Name+": 已创建并启动 ("+cname+")")
	}
	h.logAudit(actorOf(r), "Compose部署", req.Project, nil)
	writeJSON(w, map[string]any{"ok": true, "steps": steps})
}

func (h *Handler) apiComposeDelete(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Project string `json:"project"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	ctx := r.Context()
	list, err := h.Docker.Containers(ctx)
	if err != nil {
		writeErr(w, err)
		return
	}
	count := 0
	for _, ct := range list {
		if ct.Labels["com.docker.compose.project"] == req.Project {
			_ = h.Docker.ContainerAction(ctx, ct.ID, "remove")
			count++
		}
	}
	_ = os.Remove(filepath.Join(h.composeDir(), req.Project+".yaml"))
	_ = os.Remove(filepath.Join(h.composeDir(), req.Project+".env"))
	h.logAudit(actorOf(r), "Compose删除项目", req.Project, nil)
	writeJSON(w, map[string]any{"ok": true, "removed": count})
}
