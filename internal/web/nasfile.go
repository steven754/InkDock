package web

// NAS 文件选择：Compose 部署时除从电脑上传外，可直接浏览 NAS 上的目录，
// 选中 .yml/.yaml/.env 读入编辑框。root 运行可读全盘，因此做硬限制：
// 只读、只允许 yaml/env 扩展名、大小上限、拒绝系统敏感目录、
// 符号链接按真实路径再校验一遍。入口仍是网关管理员鉴权（Register 统一 auth）。

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const nasFileMaxSize = 1 << 20 // 1 MiB，compose/.env 足够

// 系统敏感目录：不浏览、不读取（扩展名限制之外的第二道防线）
var nasDeniedPrefixes = []string{
	"/etc", "/proc", "/sys", "/dev", "/run/secrets",
	"/root/.ssh", "/root/.gnupg",
}

type nasEntry struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	IsDir   bool   `json:"isDir"`
	Size    int64  `json:"size,omitempty"`
	ModTime string `json:"modTime,omitempty"`
}

// nasRoots 返回快捷入口：优先 Handler 注入（测试/INK_NAS_ROOTS），
// 否则探测飞牛常见存储位置 /vol1../vol4 等，存在的才给。
func (h *Handler) nasRoots() []string {
	if len(h.NASBrowseRoots) > 0 {
		return h.NASBrowseRoots
	}
	var roots []string
	for _, p := range []string{"/vol1", "/vol2", "/vol3", "/vol4", "/volume1", "/volume2", "/mnt", "/home"} {
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			roots = append(roots, p)
		}
	}
	roots = append(roots, "/")
	return roots
}

func nasDenied(path string) bool {
	for _, pre := range nasDeniedPrefixes {
		if path == pre || strings.HasPrefix(path, pre+"/") {
			return true
		}
	}
	return false
}

// kind: "yaml" 只认 .yml/.yaml；"env" 只认 .env / *.env；"" 两者都认。
func nasFileAllowed(name, kind string) bool {
	lower := strings.ToLower(name)
	isYAML := strings.HasSuffix(lower, ".yml") || strings.HasSuffix(lower, ".yaml")
	isEnv := lower == ".env" || strings.HasSuffix(lower, ".env")
	switch kind {
	case "yaml":
		return isYAML
	case "env":
		return isEnv
	default:
		return isYAML || isEnv
	}
}

// resolveNASPath 清理并校验路径：必须绝对路径、存在、解析符号链接后不在敏感目录。
func resolveNASPath(p string) (string, os.FileInfo, error) {
	if p == "" || !filepath.IsAbs(p) {
		return "", nil, fmt.Errorf("路径无效")
	}
	clean := filepath.Clean(p)
	if nasDenied(clean) {
		return "", nil, fmt.Errorf("系统目录不开放浏览：%s", clean)
	}
	real, err := filepath.EvalSymlinks(clean)
	if err != nil {
		return "", nil, fmt.Errorf("路径不存在或不可访问：%s", clean)
	}
	if nasDenied(real) {
		return "", nil, fmt.Errorf("系统目录不开放浏览：%s", clean)
	}
	st, err := os.Stat(real)
	if err != nil {
		return "", nil, fmt.Errorf("路径不可访问：%s", clean)
	}
	return real, st, nil
}

func (h *Handler) apiNASList(w http.ResponseWriter, r *http.Request) {
	kind := r.URL.Query().Get("kind")
	p := r.URL.Query().Get("path")
	roots := h.nasRoots()
	if p == "" {
		p = roots[0]
	}
	dir, st, err := resolveNASPath(p)
	if err != nil {
		writeErr(w, err)
		return
	}
	if !st.IsDir() {
		writeErr(w, fmt.Errorf("不是目录：%s", dir))
		return
	}
	des, err := os.ReadDir(dir)
	if err != nil {
		writeErr(w, fmt.Errorf("无法读取目录 %s：%v", dir, err))
		return
	}
	entries := []nasEntry{}
	for _, de := range des {
		full := filepath.Join(dir, de.Name())
		if de.IsDir() {
			if nasDenied(full) {
				continue
			}
			entries = append(entries, nasEntry{Name: de.Name(), Path: full, IsDir: true})
			continue
		}
		// 符号链接指向目录的也当目录进；指向文件的按文件名过滤、读取时再校验真实路径
		if de.Type()&os.ModeSymlink != 0 {
			if tgt, err := os.Stat(full); err == nil && tgt.IsDir() {
				if !nasDenied(full) {
					entries = append(entries, nasEntry{Name: de.Name(), Path: full, IsDir: true})
				}
				continue
			}
		}
		if !nasFileAllowed(de.Name(), kind) {
			continue
		}
		e := nasEntry{Name: de.Name(), Path: full}
		if info, err := de.Info(); err == nil {
			e.Size = info.Size()
			e.ModTime = info.ModTime().Format("2006-01-02 15:04")
		}
		entries = append(entries, e)
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].IsDir != entries[j].IsDir {
			return entries[i].IsDir
		}
		return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
	})
	truncated := false
	if len(entries) > 500 {
		entries = entries[:500]
		truncated = true
	}
	parent := ""
	if dir != "/" {
		parent = filepath.Dir(dir)
	}
	writeJSON(w, map[string]any{
		"path": dir, "parent": parent, "roots": roots,
		"entries": entries, "truncated": truncated,
		"checkedAt": time.Now().Format("15:04:05"),
	})
}

func (h *Handler) apiNASRead(w http.ResponseWriter, r *http.Request) {
	kind := r.URL.Query().Get("kind")
	p := r.URL.Query().Get("path")
	real, st, err := resolveNASPath(p)
	if err != nil {
		writeErr(w, err)
		return
	}
	if st.IsDir() || !st.Mode().IsRegular() {
		writeErr(w, fmt.Errorf("不是普通文件：%s", real))
		return
	}
	// 扩展名按请求路径与真实路径双查，防 symlink 改名绕过
	if !nasFileAllowed(filepath.Base(p), kind) || !nasFileAllowed(filepath.Base(real), kind) {
		writeErr(w, fmt.Errorf("只允许读取 .yml/.yaml/.env 文件"))
		return
	}
	if st.Size() > nasFileMaxSize {
		writeErr(w, fmt.Errorf("文件过大（%d 字节，上限 %d），请确认选的是 compose/.env 文件", st.Size(), nasFileMaxSize))
		return
	}
	f, err := os.Open(real)
	if err != nil {
		writeErr(w, fmt.Errorf("无法打开文件：%v", err))
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, nasFileMaxSize+1))
	if err != nil {
		writeErr(w, fmt.Errorf("读取文件失败：%v", err))
		return
	}
	if len(data) > nasFileMaxSize {
		writeErr(w, fmt.Errorf("文件过大，上限 %d 字节", nasFileMaxSize))
		return
	}
	h.logAudit(actorOf(r), "读取NAS文件", real, nil)
	writeJSON(w, map[string]any{
		"path": real, "name": filepath.Base(real),
		"content": string(data), "size": len(data),
	})
}
