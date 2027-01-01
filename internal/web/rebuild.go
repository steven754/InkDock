package web

import (
	"context"
	"crypto/rand"
	"fmt"
	"net/http"
	"path"
	"strings"
	"time"
)

type rebuildPlan struct {
	id, name string
	running  bool
	config   map[string]any
	volumes  map[string]string // 不允许变更的挂载点 -> 原卷名（含匿名卷）
}

func bindTarget(b string) (target string, anonymous bool) {
	parts := strings.Split(b, ":")
	if len(parts) > 1 && strings.HasPrefix(parts[1], "/") {
		return path.Clean(parts[1]), false
	}
	return path.Clean(parts[0]), true
}

// inspect.Mounts 中的卷名才是 Docker 实际分配的卷。保留用户主动修改的
// Binds，补全 --mount 和镜像 VOLUME 隐式创建的匿名卷。
func preserveVolumes(insp, host map[string]any, edited []string) (map[string]string, error) {
	binds, _ := host["Binds"].([]any)
	old := map[string]string{}
	for _, v := range binds {
		b, ok := v.(string)
		if !ok || b == "" {
			return nil, fmt.Errorf("原容器挂载格式无效，取消重建")
		}
		dst, _ := bindTarget(b)
		old[dst] = b
	}
	if edited != nil {
		binds = make([]any, 0, len(edited))
		for _, b := range edited {
			if b = strings.TrimSpace(b); b != "" {
				binds = append(binds, b)
			}
		}
	}
	indices := map[string]int{}
	for i, v := range binds {
		dst, _ := bindTarget(v.(string))
		indices[dst] = i
	}
	mounts, _ := host["Mounts"].([]any)
	explicit := map[string]map[string]any{}
	for _, v := range mounts {
		m, _ := v.(map[string]any)
		if dst, ok := m["Target"].(string); ok {
			explicit[path.Clean(dst)] = m
		}
	}
	volumes := map[string]string{}
	actual, _ := insp["Mounts"].([]any)
	for _, v := range actual {
		m, _ := v.(map[string]any)
		if m["Type"] != "volume" {
			continue
		}
		dst, _ := m["Destination"].(string)
		name, _ := m["Name"].(string)
		if !path.IsAbs(dst) || name == "" {
			return nil, fmt.Errorf("无法识别原卷 %q 的挂载信息，取消重建", dst)
		}
		dst = path.Clean(dst)
		idx, bound := indices[dst]
		if edited != nil {
			// 仅按用户显式更改的挂载点跳过原卷校验。编辑器不展示隐式卷。
			if bound {
				if _, anonymous := bindTarget(binds[idx].(string)); !anonymous && binds[idx] != old[dst] {
					continue
				}
			} else if old[dst] != "" {
				continue
			}
		}
		volumes[dst] = name
		switch {
		case bound:
			b := binds[idx].(string)
			if _, anonymous := bindTarget(b); anonymous {
				binds[idx] = name + ":" + b
			}
		case explicit[dst] != nil:
			spec := explicit[dst]
			if spec["Type"] == "volume" && (spec["Source"] == nil || spec["Source"] == "") {
				spec["Source"] = name
			}
		default:
			// 不使用宿主机的 Source 路径，按卷名重新绑定，保留只读属性。
			mounts = append(mounts, map[string]any{"Type": "volume", "Source": name, "Target": dst, "ReadOnly": m["RW"] == false})
		}
	}
	if binds != nil {
		host["Binds"] = binds
	}
	if len(mounts) > 0 {
		host["Mounts"] = mounts
	}
	return volumes, nil
}

func (h *Handler) verifyContainer(ctx context.Context, id, name string, running bool, volumes map[string]string) error {
	var state struct {
		ID     string `json:"Id"`
		Name   string
		State  struct{ Running *bool }
		Mounts []struct{ Type, Name, Destination string }
	}
	if err := h.Docker.JSON(ctx, http.MethodGet, "/containers/"+id+"/json", nil, &state); err != nil {
		return err
	}
	if state.ID != id || strings.TrimPrefix(state.Name, "/") != name || state.State.Running == nil || *state.State.Running != running {
		return fmt.Errorf("容器 %s 的身份、名称或运行状态与预期不符", shortID(id))
	}
	found := map[string]string{}
	for _, m := range state.Mounts {
		if m.Type == "volume" {
			found[path.Clean(m.Destination)] = m.Name
		}
	}
	for dst, want := range volumes {
		if found[dst] != want {
			return fmt.Errorf("挂载 %s 未复用原卷 %s", dst, want)
		}
	}
	return nil
}

// 只操作 inspect 解析出的原容器 ID 和本次创建返回的 ID。备份名冲突时不删其他容器。
func (h *Handler) recreateWithConfig(ctx context.Context, p *rebuildPlan) (string, error) {
	if _, busy := h.rebuilding.LoadOrStore(p.id, true); busy {
		return "", fmt.Errorf("容器正在重建，请等待完成")
	}
	defer h.rebuilding.Delete(p.id)
	var suffix [8]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		return "", err
	}
	backup := fmt.Sprintf("%s-inkdock-backup-%x", p.name, suffix)
	// 拉取镜像期间，原容器可能已经改名、启停或被其他操作替换。
	if err := h.verifyContainer(ctx, p.id, p.name, p.running, p.volumes); err != nil {
		return "", fmt.Errorf("原容器复查失败，未开始重建：%w", err)
	}
	var newID string
	renamed := false
	rollback := func(cause error) (string, error) {
		// 浏览器断线或拉取超时都不能取消恢复步骤。
		recovery, cancel := context.WithTimeout(context.WithoutCancel(ctx), 90*time.Second)
		defer cancel()
		var failures []string
		if newID != "" {
			if err := h.Docker.ContainerAction(recovery, newID, "remove"); err != nil {
				return "", fmt.Errorf("%w。回滚未完成，无法移除新容器 %s：%v。请先核实新容器状态，再恢复原容器 %s（备份名 %s）", cause, shortID(newID), err, shortID(p.id), backup)
			}
		}
		if renamed {
			if err := h.Docker.RenameContainer(recovery, p.id, p.name); err != nil {
				failures = append(failures, "恢复名称失败："+err.Error())
			}
		}
		if p.running {
			if err := h.Docker.ContainerAction(recovery, p.id, "start"); err != nil {
				failures = append(failures, "启动原容器失败："+err.Error())
			}
		}
		if err := h.verifyContainer(recovery, p.id, p.name, p.running, p.volumes); err != nil {
			failures = append(failures, "复查失败："+err.Error())
		}
		if len(failures) > 0 {
			return "", fmt.Errorf("%w。回滚未完成，原容器 %s，备份名 %s。%s", cause, shortID(p.id), backup, strings.Join(failures, "。"))
		}
		return "", fmt.Errorf("已回滚原容器：%w", cause)
	}
	if p.running {
		if err := h.Docker.ContainerAction(ctx, p.id, "stop"); err != nil {
			return rollback(fmt.Errorf("停止原容器失败：%w", err))
		}
	}
	if err := h.Docker.RenameContainer(ctx, p.id, backup); err != nil {
		return rollback(fmt.Errorf("备份原容器失败：%w", err))
	}
	renamed = true
	created, err := h.Docker.CreateContainer(ctx, p.name, p.config)
	if err != nil {
		return rollback(fmt.Errorf("创建新容器失败：%w", err))
	}
	if created == "" || created == p.id {
		return rollback(fmt.Errorf("新容器 ID 无效"))
	}
	newID = created
	if len(p.volumes) > 0 {
		if err := h.verifyContainer(ctx, newID, p.name, false, p.volumes); err != nil {
			return rollback(fmt.Errorf("启动前检查新容器失败：%w", err))
		}
	}
	if p.running {
		if err := h.Docker.ContainerAction(ctx, newID, "start"); err != nil {
			return rollback(fmt.Errorf("新容器启动失败：%w", err))
		}
	}
	if err := h.verifyContainer(ctx, newID, p.name, p.running, p.volumes); err != nil {
		return rollback(fmt.Errorf("新容器复查失败：%w", err))
	}
	// 已确认切换成功。仅清理本次已停止的备份，不强制删除，不删除卷。
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	if err := h.Docker.JSON(cleanup, http.MethodDelete, "/containers/"+p.id+"?v=false", nil, nil); err != nil {
		return newID, fmt.Errorf("新容器 %s 已生效，清理旧备份 %s 失败，请勿重复重建：%w", shortID(newID), backup, err)
	}
	return newID, nil
}
