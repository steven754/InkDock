package web

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func nasSetup(t *testing.T) (*Handler, string) {
	t.Helper()
	h, _, _ := setup(t)
	root := t.TempDir()
	proj := filepath.Join(root, "blog")
	if err := os.MkdirAll(filepath.Join(proj, "data"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		filepath.Join(proj, "docker-compose.yml"): "services:\n  web:\n    image: nginx:latest\n",
		filepath.Join(proj, ".env"):               "TAG=latest\n",
		filepath.Join(proj, "notes.txt"):          "secret notes",
		filepath.Join(proj, "app.yaml"):           "services: {}\n",
		filepath.Join(root, "top.yml"):            "services: {}\n",
	}
	for p, c := range files {
		if err := os.WriteFile(p, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	h.NASBrowseRoots = []string{root}
	return h, root
}

func TestNASListAndRead(t *testing.T) {
	h, root := nasSetup(t)
	// 默认路径 = 第一个快捷入口，只列目录 + yaml
	rec := adminReq(h, "GET", "/api/nas/list?kind=yaml", "")
	if rec.Code != 200 {
		t.Fatalf("list 应 200，得 %d %s", rec.Code, rec.Body)
	}
	var list struct {
		Path    string     `json:"path"`
		Parent  string     `json:"parent"`
		Roots   []string   `json:"roots"`
		Entries []nasEntry `json:"entries"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	realRoot, _ := filepath.EvalSymlinks(root)
	if list.Path != realRoot || len(list.Roots) != 1 {
		t.Fatalf("默认路径/roots 不对: %+v", list)
	}
	names := map[string]bool{}
	for _, e := range list.Entries {
		names[e.Name] = e.IsDir
	}
	if !names["blog"] || names["top.yml"] != false {
		t.Fatalf("应含目录 blog 与 top.yml: %+v", list.Entries)
	}
	// 进项目目录：yaml 模式不显示 .env/txt
	rec = adminReq(h, "GET", "/api/nas/list?kind=yaml&path="+url.QueryEscape(filepath.Join(root, "blog")), "")
	var l2 struct {
		Entries []nasEntry `json:"entries"`
		Parent  string     `json:"parent"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &l2)
	for _, e := range l2.Entries {
		if e.Name == ".env" || e.Name == "notes.txt" {
			t.Fatalf("yaml 模式不应显示 %s", e.Name)
		}
	}
	if l2.Parent != realRoot {
		t.Fatalf("parent 应为 root，得 %s", l2.Parent)
	}
	// env 模式只显示 .env
	rec = adminReq(h, "GET", "/api/nas/list?kind=env&path="+url.QueryEscape(filepath.Join(root, "blog")), "")
	_ = json.Unmarshal(rec.Body.Bytes(), &l2)
	foundEnv := false
	for _, e := range l2.Entries {
		if e.Name == ".env" {
			foundEnv = true
		}
		if strings.HasSuffix(e.Name, ".yml") {
			t.Fatalf("env 模式不应显示 %s", e.Name)
		}
	}
	if !foundEnv {
		t.Fatal("env 模式应显示 .env")
	}
	// 读取 yaml 与 .env
	for _, tc := range []struct{ kind, file, want string }{
		{"yaml", "blog/docker-compose.yml", "nginx:latest"},
		{"env", "blog/.env", "TAG=latest"},
	} {
		rec = adminReq(h, "GET", "/api/nas/read?kind="+tc.kind+"&path="+url.QueryEscape(filepath.Join(root, tc.file)), "")
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), tc.want) {
			t.Fatalf("read %s 应 200 含 %s，得 %d %s", tc.file, tc.want, rec.Code, rec.Body)
		}
	}
}

func TestNASReadSecurity(t *testing.T) {
	h, root := nasSetup(t)
	// 非 yaml/env 扩展名拒绝
	rec := adminReq(h, "GET", "/api/nas/read?kind=yaml&path="+url.QueryEscape(filepath.Join(root, "blog/notes.txt")), "")
	if rec.Code == 200 || strings.Contains(rec.Body.String(), "secret notes") {
		t.Fatalf("txt 不应可读，得 %d %s", rec.Code, rec.Body)
	}
	// kind 不匹配拒绝（拿 env 模式读 yaml）
	rec = adminReq(h, "GET", "/api/nas/read?kind=env&path="+url.QueryEscape(filepath.Join(root, "blog/docker-compose.yml")), "")
	if rec.Code == 200 {
		t.Fatal("env 模式不应读 yaml")
	}
	// 系统敏感目录拒绝浏览与读取
	for _, p := range []string{"/etc", "/etc/shadow", "/proc", "/sys"} {
		rec = adminReq(h, "GET", "/api/nas/list?kind=yaml&path="+url.QueryEscape(p), "")
		if rec.Code == 200 {
			t.Fatalf("%s 不应可浏览", p)
		}
		rec = adminReq(h, "GET", "/api/nas/read?kind=yaml&path="+url.QueryEscape(p), "")
		if rec.Code == 200 {
			t.Fatalf("%s 不应可读", p)
		}
	}
	// symlink 改名绕过：link.yml -> notes.txt，真实扩展名不符拒绝
	link := filepath.Join(root, "link.yml")
	if err := os.Symlink(filepath.Join(root, "blog/notes.txt"), link); err == nil {
		rec = adminReq(h, "GET", "/api/nas/read?kind=yaml&path="+url.QueryEscape(link), "")
		if rec.Code == 200 || strings.Contains(rec.Body.String(), "secret notes") {
			t.Fatalf("symlink 绕过不应可读，得 %d %s", rec.Code, rec.Body)
		}
	}
	// 超大小拒绝
	big := filepath.Join(root, "big.yml")
	if err := os.WriteFile(big, make([]byte, nasFileMaxSize+1), 0o644); err != nil {
		t.Fatal(err)
	}
	rec = adminReq(h, "GET", "/api/nas/read?kind=yaml&path="+url.QueryEscape(big), "")
	if rec.Code == 200 {
		t.Fatal("超大小文件不应可读")
	}
	// 相对路径拒绝
	rec = adminReq(h, "GET", "/api/nas/list?kind=yaml&path="+url.QueryEscape("../../etc"), "")
	if rec.Code == 200 {
		t.Fatal("相对路径不应可浏览")
	}
	// 普通用户 403
	rec = req(h, "GET", "/api/nas/list?kind=yaml", "", true, map[string]string{"X-Trim-Isadmin": "false"})
	if rec.Code != 403 {
		t.Fatalf("普通用户应 403，得 %d", rec.Code)
	}
}
