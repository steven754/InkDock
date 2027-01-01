package web

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/steven754/InkDock/internal/docker"
)

// 代理配置保存持久化、密码打码、重启恢复
func TestProxySavePersistMask(t *testing.T) {
	h, _, dir := setup(t)
	rec := adminReq(h, "POST", "/api/settings/proxy",
		`{"action":"save","enabled":true,"url":"socks5://user:secret@192.168.1.10:7891"}`)
	if rec.Code != 200 {
		t.Fatalf("保存代理失败: %d %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), "secret") {
		t.Fatalf("响应不应回显密码: %s", rec.Body)
	}
	if h.proxyURL() != "socks5://user:secret@192.168.1.10:7891" {
		t.Fatalf("生效代理异常: %s", h.proxyURL())
	}
	st, err := os.Stat(filepath.Join(dir, "proxy.json"))
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("proxy.json 应 600 权限: %v %v", st, err)
	}
	// 重启（新 Handler 读同一数据目录）恢复
	h2, err := New(dir, docker.New("/var/run/docker.sock", "127.0.0.1:1"))
	if err != nil {
		t.Fatal(err)
	}
	if h2.proxyURL() != "socks5://user:secret@192.168.1.10:7891" {
		t.Fatalf("重启后代理未恢复: %s", h2.proxyURL())
	}
	// 打码保存不改密码
	rec = adminReq(h2, "POST", "/api/settings/proxy",
		`{"action":"save","enabled":true,"url":"socks5://user:****@192.168.1.10:7891"}`)
	if rec.Code != 200 || h2.proxyURL() != "socks5://user:secret@192.168.1.10:7891" {
		t.Fatalf("打码保存应保留旧密码: %d %s %s", rec.Code, rec.Body, h2.proxyURL())
	}
	// 非法代理拒绝、启用无地址拒绝
	if rec := adminReq(h, "POST", "/api/settings/proxy", `{"action":"save","enabled":true,"url":"ftp://x:21"}`); rec.Code == 200 {
		t.Fatal("ftp 代理应拒绝")
	}
	if rec := adminReq(h, "POST", "/api/settings/proxy", `{"action":"save","enabled":true,"url":""}`); rec.Code == 200 {
		t.Fatal("启用无地址应拒绝")
	}
	// 关闭后不生效
	adminReq(h, "POST", "/api/settings/proxy", `{"action":"save","enabled":false,"url":"http://192.168.1.10:7891"}`)
	if h.proxyURL() != "" {
		t.Fatalf("关闭后不应生效: %s", h.proxyURL())
	}
}

// 设置页含代理配置卡（桌面/手机同页）
func TestSettingsPageHasProxy(t *testing.T) {
	h, _, _ := setup(t)
	rec := adminReq(h, "GET", "/", "")
	for _, want := range []string{"代理配置", "pxenabled", "pxurl", "proxySave", "proxyTest", "测试连接"} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Fatalf("设置页缺少 %q", want)
		}
	}
}
