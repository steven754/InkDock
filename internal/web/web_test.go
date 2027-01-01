package web

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/steven754/InkDock/internal/docker"
)

// mock Docker Engine API
type mockDocker struct {
	mu           sync.Mutex
	containers   []map[string]any
	actions      []string
	createdCfg   map[string]any
	remoteDigest string
	failCreate   bool
	networksMade []string
	imageList    []map[string]any
	pulls        int
	distDelay    time.Duration
	dist401      bool     // 模拟镜像加速入口对 distribution 检查返回 401
	mirrors      []string // /info RegistryConfig.Mirrors
}

func newMock() *mockDocker {
	return &mockDocker{remoteDigest: "sha256:newnewnewnew",
		imageList: []map[string]any{{"Id": "sha256:img1img1img1", "RepoTags": []string{"nginx:latest"}, "Size": 187000000, "Created": 1766500000}},
		containers: []map[string]any{
			{"Id": "aaa111aaa111aaa111", "Names": []string{"/web"}, "Image": "nginx:latest", "ImageID": "sha256:img1img1img1", "State": "running", "Status": "Up 2 hours", "Created": 1766700000,
				"Ports":  []map[string]any{{"PrivatePort": 80, "PublicPort": 8080, "Type": "tcp"}},
				"Labels": map[string]string{"com.docker.compose.project": "blog", "com.docker.compose.service": "web"}},
			{"Id": "bbb222bbb222bbb222", "Names": []string{"/db"}, "Image": "postgres:16", "ImageID": "sha256:pg16pg16pg16", "State": "exited", "Status": "Exited (0)", "Created": 1766600000,
				"Ports": []any{}, "Labels": map[string]string{"com.docker.compose.project": "blog", "com.docker.compose.service": "db"}},
		}}
}

func (m *mockDocker) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/v1.43")
		m.mu.Lock()
		defer m.mu.Unlock()
		j := func(v any) { w.Header().Set("Content-Type", "application/json"); json.NewEncoder(w).Encode(v) }
		switch {
		case path == "/version":
			j(map[string]any{"Version": "27.0.0", "ApiVersion": "1.43", "Os": "linux", "Arch": "amd64"})
		case path == "/info":
			j(map[string]any{"Containers": 2, "ContainersRunning": 1, "ContainersPaused": 0, "ContainersStopped": 1, "Images": 3, "NCPU": 4, "MemTotal": 8589934592,
				"RegistryConfig": map[string]any{"Mirrors": m.mirrors}})
		case path == "/system/df":
			j(map[string]any{"Images": []map[string]any{{"Size": 1000}}, "Containers": []any{}, "Volumes": []any{}})
		case path == "/containers/json":
			j(m.containers)
		case strings.HasPrefix(path, "/containers/") && strings.HasSuffix(path, "/json"):
			id := "aaa111"
			if path == "/containers/new999new999/json" {
				id = "new999new999"
			}
			j(map[string]any{"Id": id, "Name": "/web", "Image": "sha256:img1img1img1",
				"Config": map[string]any{"Image": "nginx:latest", "Env": []string{"A=1"}, "Cmd": []string{"nginx"}},
				"HostConfig": map[string]any{"Binds": []string{"/vol1/data:/data"}, "RestartPolicy": map[string]any{"Name": "unless-stopped"},
					"PortBindings": map[string]any{"80/tcp": []map[string]any{{"HostPort": "8080"}}}},
				"State":           map[string]any{"Status": "running", "Running": true},
				"Mounts":          []map[string]any{{"Source": "/vol1/data", "Destination": "/data", "RW": true}},
				"NetworkSettings": map[string]any{"Ports": map[string]any{"80/tcp": []map[string]any{{"HostPort": "8080"}}}, "Networks": map[string]any{"bridge": map[string]any{"IPAddress": "172.17.0.2"}}}})
		case strings.HasSuffix(path, "/stats"):
			j(map[string]any{
				"cpu_stats":    map[string]any{"cpu_usage": map[string]any{"total_usage": 200000000}, "system_cpu_usage": 2000000000, "online_cpus": 4},
				"precpu_stats": map[string]any{"cpu_usage": map[string]any{"total_usage": 100000000}, "system_cpu_usage": 1000000000},
				"memory_stats": map[string]any{"usage": 104857600, "limit": 1073741824, "stats": map[string]any{"inactive_file": 0}},
				"networks":     map[string]any{"eth0": map[string]any{"rx_bytes": 1000, "tx_bytes": 2000}}})
		case strings.HasSuffix(path, "/logs"):
			// 多路复用帧
			for _, line := range []string{"2026-12-25T00:00:00Z hello log\n", "2026-12-25T00:00:01Z second line\n"} {
				hdr := make([]byte, 8)
				hdr[0] = 1
				binary.BigEndian.PutUint32(hdr[4:], uint32(len(line)))
				w.Write(hdr)
				io.WriteString(w, line)
			}
		case strings.HasSuffix(path, "/exec"):
			j(map[string]any{"Id": "exec123"})
		case strings.HasPrefix(path, "/exec/") && strings.HasSuffix(path, "/start"):
			hj, ok := w.(http.Hijacker)
			if !ok {
				http.Error(w, "no hijack", 500)
				return
			}
			conn, buf, _ := hj.Hijack()
			defer conn.Close()
			io.WriteString(buf, "HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: tcp\r\n\r\n$ ")
			buf.Flush()
			// echo 输入
			sc := bufio.NewReader(conn)
			line, _ := sc.ReadString('\n')
			io.WriteString(conn, "echo:"+line+"$ ")
			// 等客户端关闭
			io.Copy(io.Discard, sc)
		case strings.HasPrefix(path, "/containers/") && r.Method == "POST":
			parts := strings.Split(path, "/")
			m.actions = append(m.actions, parts[len(parts)-1])
			if parts[len(parts)-1] == "create" {
				if m.failCreate {
					http.Error(w, `{"message":"create boom"}`, 500)
					return
				}
				var cfg map[string]any
				json.NewDecoder(r.Body).Decode(&cfg)
				m.createdCfg = cfg
				j(map[string]any{"Id": "new999new999"})
				return
			}
			w.WriteHeader(204)
		case strings.HasPrefix(path, "/containers/") && r.Method == "DELETE":
			m.actions = append(m.actions, "remove")
			w.WriteHeader(204)
		case path == "/containers/create":
			j(map[string]any{"Id": "new999new999"})
		case path == "/images/json":
			j(m.imageList)
		case path == "/images/create":
			m.pulls++
			io.WriteString(w, "{\"status\":\"Pulling from library/nginx\"}\n{\"status\":\"Download complete\",\"id\":\"abc\"}\n")
		case path == "/images/prune":
			j(map[string]any{"SpaceReclaimed": 12345})
		case strings.HasPrefix(path, "/images/") && r.Method == "DELETE":
			w.WriteHeader(200)
			j([]any{})
		case strings.HasPrefix(path, "/images/"):
			j(map[string]any{"Id": "sha256:img1", "RepoTags": []string{"nginx:latest"}, "RepoDigests": []string{"nginx@sha256:oldoldoldold"}, "Architecture": "amd64", "Os": "linux", "Size": 187000000,
				"RootFS": map[string]any{"Layers": []string{"a", "b"}}, "Config": map[string]any{"Cmd": []string{"nginx"}}})
		case path == "/volumes" && r.Method == "GET":
			j(map[string]any{"Volumes": []map[string]any{{"Name": "blog_data", "Driver": "local", "Mountpoint": "/var/lib/docker/volumes/blog_data/_data"}}})
		case path == "/volumes/create":
			j(map[string]any{"Name": "x"})
		case strings.HasPrefix(path, "/volumes/"):
			w.WriteHeader(204)
		case path == "/networks" && r.Method == "GET":
			j([]map[string]any{{"Id": "net1", "Name": "bridge", "Driver": "bridge", "Scope": "local", "Containers": map[string]any{}}})
		case path == "/networks/create":
			var body map[string]any
			json.NewDecoder(r.Body).Decode(&body)
			m.networksMade = append(m.networksMade, fmt.Sprint(body["Name"]))
			j(map[string]any{"Id": "net2"})
		case strings.HasPrefix(path, "/networks/") && r.Method == "DELETE":
			w.WriteHeader(204)
		case strings.HasPrefix(path, "/networks/"):
			j(map[string]any{"Id": "net1", "Name": "bridge", "Driver": "bridge", "Containers": map[string]any{}, "IPAM": map[string]any{"Config": []map[string]any{{"Subnet": "172.17.0.0/16", "Gateway": "172.17.0.1"}}}})
		case strings.HasPrefix(path, "/distribution/"):
			if m.dist401 {
				w.WriteHeader(401)
				j(map[string]any{"message": "unauthorized: 401 Authorization Required (openresty)"})
				return
			}
			if m.distDelay > 0 {
				d := m.distDelay
				m.mu.Unlock()
				time.Sleep(d)
				m.mu.Lock()
			}
			j(map[string]any{"Descriptor": map[string]any{"digest": m.remoteDigest}})
		case path == "/auth":
			j(map[string]any{"Status": "Login Succeeded"})
		case strings.HasSuffix(path, "/prune"):
			j(map[string]any{"SpaceReclaimed": 999})
		case path == "/events":
			io.WriteString(w, "{\"Type\":\"container\",\"Action\":\"start\",\"time\":1766700000,\"Actor\":{\"ID\":\"aaa111\",\"Attributes\":{\"name\":\"web\"}}}\n")
		default:
			http.Error(w, `{"message":"not found `+path+`"}`, 404)
		}
	})
}

func setup(t *testing.T) (*Handler, *mockDocker, string) {
	t.Helper()
	mock := newMock()
	srv := httptest.NewServer(mock.handler())
	t.Cleanup(srv.Close)
	addr := strings.TrimPrefix(srv.URL, "http://")
	dir := t.TempDir()
	h, err := New(dir, docker.New("/var/run/docker.sock", addr))
	if err != nil {
		t.Fatal(err)
	}
	return h, mock, dir
}

func req(h *Handler, method, path, body string, gateway bool, headers map[string]string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	prefix := ""
	if gateway {
		prefix = "/app/inkdock"
	}
	h.Register(mux, prefix)
	var handler http.Handler = mux
	if gateway {
		handler = GatewayMiddleware(mux)
	}
	r := httptest.NewRequest(method, prefix+path, strings.NewReader(body))
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, r)
	return rec
}

func adminReq(h *Handler, method, path, body string) *httptest.ResponseRecorder {
	return req(h, method, path, body, true, map[string]string{"X-Trim-Isadmin": "true", "X-Trim-Username": "mary"})
}

func TestAuth(t *testing.T) {
	h, _, _ := setup(t)
	// 网关普通用户：所有入口 403 且不泄露数据
	for _, path := range []string{"/", "/api/overview", "/api/containers", "/api/images", "/api/audit", "/api/settings", "/api/registries"} {
		rec := req(h, "GET", path, "", true, map[string]string{"X-Trim-Isadmin": "false", "X-Trim-Username": "bob"})
		if rec.Code != 403 {
			t.Fatalf("普通用户 %s 应 403，得 %d", path, rec.Code)
		}
		if strings.Contains(rec.Body.String(), "nginx") || strings.Contains(rec.Body.String(), "mary") {
			t.Fatalf("普通用户 %s 泄露数据: %s", path, rec.Body)
		}
	}
	// 网关无身份头同样拒绝
	if rec := req(h, "GET", "/api/overview", "", true, nil); rec.Code != 403 {
		t.Fatalf("无身份头应 403，得 %d", rec.Code)
	}
	// 网关管理员放行
	if rec := adminReq(h, "GET", "/api/overview", ""); rec.Code != 200 {
		t.Fatalf("管理员应 200，得 %d %s", rec.Code, rec.Body)
	}
	// 非网关伪造身份头 / Basic Auth 一律 403（无应用密码）
	if rec := req(h, "GET", "/api/overview", "", false, map[string]string{"X-Trim-Isadmin": "true"}); rec.Code != 403 {
		t.Fatalf("非网关伪造头应 403，得 %d", rec.Code)
	}
	mux := http.NewServeMux()
	h.Register(mux, "")
	rq := httptest.NewRequest("GET", "/api/overview", nil)
	rq.SetBasicAuth("admin", "secret123")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, rq)
	if rec.Code != 403 {
		t.Fatalf("Basic Auth 应 403，得 %d", rec.Code)
	}
}

func TestLegacyAccountCleanup(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"account.json", "initial-password.txt", "initial_admin_password", "reset_admin_password"} {
		os.WriteFile(filepath.Join(dir, name), []byte("legacy"), 0o600)
	}
	os.WriteFile(filepath.Join(dir, "audit.json"), []byte(`[{"time":"t","actor":"mary","action":"容器start","target":"web","result":"成功"}]`), 0o600)
	h, err := New(dir, docker.New("/var/run/docker.sock", "127.0.0.1:1"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"account.json", "initial-password.txt", "initial_admin_password", "reset_admin_password"} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Fatalf("旧凭据文件 %s 未清理", name)
		}
	}
	if rec := adminReq(h, "GET", "/api/audit", ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), "容器start") {
		t.Fatalf("覆盖升级后审计应保留: %d %s", rec.Code, rec.Body)
	}
	if rec := adminReq(h, "POST", "/api/settings/account", `{}`); rec.Code != 404 {
		t.Fatalf("账号接口应已删除，得 %d", rec.Code)
	}
}

func TestContainersAndStats(t *testing.T) {
	h, mock, _ := setup(t)
	rec := adminReq(h, "GET", "/api/containers?stats=1", "")
	if rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	var list []map[string]any
	json.Unmarshal(rec.Body.Bytes(), &list)
	if len(list) != 2 || list[0]["name"] != "web" {
		t.Fatalf("容器列表异常: %s", rec.Body)
	}
	stats, _ := list[0]["stats"].(map[string]any)
	if stats == nil || stats["cpuPercent"].(float64) <= 0 {
		t.Fatalf("stats 异常: %v", list[0]["stats"])
	}
	// 启停 + 审计
	rec = adminReq(h, "POST", "/api/containers/action", `{"ID":"bbb222","Action":"start","Name":"db"}`)
	if rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	if len(mock.actions) == 0 || mock.actions[len(mock.actions)-1] != "start" {
		t.Fatalf("mock 未收到 start: %v", mock.actions)
	}
	rec = adminReq(h, "GET", "/api/audit", "")
	if !strings.Contains(rec.Body.String(), "容器start") {
		t.Fatalf("审计缺失: %s", rec.Body)
	}
}

func TestLogsDemux(t *testing.T) {
	h, _, _ := setup(t)
	rec := adminReq(h, "GET", "/api/containers/logs?id=aaa111&tail=10", "")
	body := rec.Body.String()
	if !strings.Contains(body, "hello log") || !strings.Contains(body, "second line") {
		t.Fatalf("日志解复用失败: %q", body)
	}
}

func TestExecSession(t *testing.T) {
	h, _, _ := setup(t)
	rec := adminReq(h, "POST", "/api/exec/start", `{"id":"aaa111","cmd":"/bin/sh"}`)
	if rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	var d struct{ Session string }
	json.Unmarshal(rec.Body.Bytes(), &d)
	adminReq(h, "POST", "/api/exec/input", fmt.Sprintf(`{"session":%q,"data":"ls\n"}`, d.Session))
	var out struct {
		Data   string
		Offset int
	}
	for i := 0; i < 5; i++ {
		rec = adminReq(h, "GET", fmt.Sprintf("/api/exec/output?session=%s&offset=%d", d.Session, out.Offset), "")
		json.Unmarshal(rec.Body.Bytes(), &out)
		if strings.Contains(out.Data, "echo:ls") {
			break
		}
	}
	if !strings.Contains(out.Data, "echo:ls") {
		t.Fatalf("exec 输出异常: %+v", out)
	}
	adminReq(h, "POST", "/api/exec/close", fmt.Sprintf(`{"session":%q}`, d.Session))
}

func TestRecreateAndCompose(t *testing.T) {
	h, mock, _ := setup(t)
	rec := adminReq(h, "POST", "/api/containers/recreate",
		`{"id":"aaa111aaa111aaa111","ports":["9090:80"],"volumes":["/vol1/data:/data:ro"],"env":["A=2"],"restart":"always"}`)
	if rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	joined := strings.Join(mock.actions, ",")
	if !strings.Contains(joined, "rename") || !strings.Contains(joined, "remove") {
		t.Fatalf("重建动作异常: %v", mock.actions)
	}
	rec = adminReq(h, "GET", "/api/compose", "")
	if !strings.Contains(rec.Body.String(), `"blog"`) {
		t.Fatalf("compose 分组异常: %s", rec.Body)
	}
	rec = adminReq(h, "POST", "/api/compose/action", `{"Project":"blog","Action":"restart"}`)
	if rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
}

func TestImagesVolumesNetworksEvents(t *testing.T) {
	h, _, _ := setup(t)
	for _, p := range []string{"/api/images", "/api/volumes", "/api/networks", "/api/events", "/api/settings", "/manifest.webmanifest"} {
		if rec := adminReq(h, "GET", p, ""); rec.Code != 200 {
			t.Fatalf("%s 应 200，得 %d %s", p, rec.Code, rec.Body)
		}
	}
	rec := adminReq(h, "POST", "/api/images/pull", `{"ref":"redis:7"}`)
	if !strings.Contains(rec.Body.String(), "Pulling") {
		t.Fatalf("拉取进度异常: %s", rec.Body)
	}
	rec = adminReq(h, "POST", "/api/images/action", `{"Action":"prune","Name":"悬空"}`)
	if rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	// 首页含底部导航（手机）与 PWA
	rec = adminReq(h, "GET", "/", "")
	if !strings.Contains(rec.Body.String(), "bottomnav") || !strings.Contains(rec.Body.String(), "manifest") {
		t.Fatal("首页缺响应式/PWA 标记")
	}
}

var _ = net.IPv4len
