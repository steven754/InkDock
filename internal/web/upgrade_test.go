package web

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// waitCheck 轮询异步检查任务直到完成，返回结果列表。
func waitCheck(t *testing.T, h *Handler, kind string) []updateInfo {
	t.Helper()
	for i := 0; i < 200; i++ {
		rec := adminReq(h, "GET", "/api/check-updates/status?kind="+kind, "")
		var job checkJob
		if err := json.Unmarshal(rec.Body.Bytes(), &job); err != nil {
			t.Fatal(err)
		}
		if !job.Running {
			return job.Results
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("检查任务未完成")
	return nil
}

func TestCheckUpdates(t *testing.T) {
	h, mock, _ := setup(t)
	// 本地 old vs 仓库 new -> 有更新
	adminReq(h, "POST", "/api/containers/check-updates", `{"ids":["aaa111aaa111aaa111"]}`)
	list := waitCheck(t, h, "containers")
	if len(list) < 1 || list[0].Status != "update" {
		t.Fatalf("应检出更新: %+v", list)
	}
	// 仓库 digest 与本地一致 -> 已最新
	mock.remoteDigest = "sha256:oldoldoldold"
	adminReq(h, "POST", "/api/containers/check-updates", `{"ids":["aaa111aaa111aaa111"]}`)
	list = waitCheck(t, h, "containers")
	if list[0].Status != "latest" {
		t.Fatalf("应已最新: %+v", list)
	}
	// digest 固定 / 无标签
	if got := h.checkOne(context.Background(), "nginx@sha256:abc"); got.Status != "pinned" {
		t.Fatalf("pinned 异常: %+v", got)
	}
	if got := h.checkOne(context.Background(), "sha256:abc123"); got.Status != "unknown" {
		t.Fatalf("unknown 异常: %+v", got)
	}
}

func TestUpgradePreservesConfig(t *testing.T) {
	h, mock, _ := setup(t)
	rec := adminReq(h, "POST", "/api/containers/upgrade", `{"id":"aaa111aaa111aaa111","name":"web"}`)
	if rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	cfg := mock.createdCfg
	if cfg == nil || cfg["Image"] != "nginx:latest" {
		t.Fatalf("新容器镜像异常: %v", cfg)
	}
	host, _ := cfg["HostConfig"].(map[string]any)
	if host == nil {
		t.Fatal("HostConfig 缺失")
	}
	if _, ok := host["PortBindings"]; !ok {
		t.Fatalf("端口未保留: %v", host)
	}
	if binds, _ := host["Binds"].([]any); len(binds) != 1 {
		t.Fatalf("挂载未保留: %v", host)
	}
	if rp, _ := host["RestartPolicy"].(map[string]any); rp["Name"] != "unless-stopped" {
		t.Fatalf("重启策略未保留: %v", host)
	}
	if env, _ := cfg["Env"].([]any); len(env) != 1 || env[0] != "A=1" {
		t.Fatalf("环境变量未保留: %v", cfg["Env"])
	}
	joined := strings.Join(mock.actions, ",")
	for _, want := range []string{"stop", "rename", "create", "start", "remove"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("升级动作缺 %s: %v", want, mock.actions)
		}
	}
}

func TestUpgradeRollback(t *testing.T) {
	h, mock, _ := setup(t)
	mock.failCreate = true
	rec := adminReq(h, "POST", "/api/containers/upgrade", `{"id":"aaa111aaa111aaa111","name":"web"}`)
	if rec.Code == 200 {
		t.Fatal("创建失败不应成功")
	}
	if !strings.Contains(rec.Body.String(), "回滚") {
		t.Fatalf("应报告回滚: %s", rec.Body)
	}
	joined := strings.Join(mock.actions, ",")
	// rename 两次（备份+改回）且原容器重新 start
	if strings.Count(joined, "rename") != 2 || !strings.Contains(joined, "start") {
		t.Fatalf("回滚动作异常: %v", mock.actions)
	}
}

func TestComposeParseAndDeploy(t *testing.T) {
	yamlText := "services:\n  web:\n    image: nginx:latest\n    ports:\n      - \"8080:80\"\n    environment:\n      - A=1\n    depends_on:\n      - db\n    restart: unless-stopped\n  db:\n    image: postgres:16\n    environment:\n      POSTGRES_PASSWORD: secret\n    volumes:\n      - dbdata:/var/lib/postgresql/data\n"
	services, err := parseCompose(yamlText)
	if err != nil {
		t.Fatal(err)
	}
	if len(services) != 2 || services[0].Name != "db" || services[1].Name != "web" {
		t.Fatalf("depends_on 排序异常: %+v", services)
	}
	if len(services[0].Env) != 1 || services[0].Env[0] != "POSTGRES_PASSWORD=secret" {
		t.Fatalf("environment map 解析异常: %+v", services[0].Env)
	}
	h, mock, _ := setup(t)
	body, _ := json.Marshal(map[string]any{"project": "blog", "yaml": yamlText, "pull": false})
	rec := adminReq(h, "POST", "/api/compose/deploy", string(body))
	if rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	if len(mock.networksMade) == 0 || mock.networksMade[0] != "blog_default" {
		t.Fatalf("项目网络未创建: %v", mock.networksMade)
	}
	rec = adminReq(h, "GET", "/api/compose/projects", "")
	if !strings.Contains(rec.Body.String(), "blog") {
		t.Fatalf("项目 YAML 未保存: %s", rec.Body)
	}
}

func TestCreatePruneRegistry(t *testing.T) {
	h, _, _ := setup(t)
	rec := adminReq(h, "POST", "/api/containers/create",
		`{"name":"x","image":"nginx:latest","ports":["9090:80"],"pull":true,"start":true}`)
	if rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	rec = adminReq(h, "POST", "/api/prune", `{"kind":"system"}`)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "999") {
		t.Fatalf("系统清理异常: %s", rec.Body)
	}
	rec = adminReq(h, "POST", "/api/registries",
		`{"action":"add","server":"ghcr.io","username":"u","password":"p"}`)
	if rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), `"p"`) {
		t.Fatalf("密码不应回显: %s", rec.Body)
	}
	if h.authFor("ghcr.io/owner/app:1") == "" {
		t.Fatal("私有仓库凭据未匹配")
	}
	if h.authFor("nginx:latest") != "" {
		t.Fatal("Docker Hub 不应误配 ghcr 凭据")
	}
}

// 镜像已更新但容器未应用：tag 指向新镜像 ID，容器还用旧 ID（都是 latest 也能区分）
func TestNotAppliedDetection(t *testing.T) {
	h, mock, _ := setup(t)
	mock.remoteDigest = "sha256:oldoldoldold" // 仓库无新版，排除镜像更新干扰
	mock.imageList[0]["Id"] = "sha256:img2img2img2"
	adminReq(h, "POST", "/api/containers/check-updates", `{"ids":["aaa111aaa111aaa111"]}`)
	list := waitCheck(t, h, "containers")
	if len(list) != 1 || !list[0].NotApplied || list[0].ImageUpdate || list[0].Status != "not-applied" {
		t.Fatalf("应检出未应用: %+v", list)
	}
	if list[0].ContainerImageID != "img1img1img1" || list[0].TagImageID != "img2img2img2" {
		t.Fatalf("短 ID 对比异常: %+v", list[0])
	}
	// 容器列表免检查直接标未应用
	rec := adminReq(h, "GET", "/api/containers", "")
	if !strings.Contains(rec.Body.String(), `"notApplied":true`) {
		t.Fatalf("容器列表应标未应用: %s", rec.Body)
	}
	// 镜像列表带未应用容器数
	rec = adminReq(h, "GET", "/api/images", "")
	if !strings.Contains(rec.Body.String(), `"containersNotApplied":1`) {
		t.Fatalf("镜像列表应带未应用数: %s", rec.Body)
	}
	// 两状态同时成立：仓库有新版 + 未应用本地最新
	mock.remoteDigest = "sha256:newnewnewnew"
	adminReq(h, "POST", "/api/containers/check-updates", `{"ids":["aaa111aaa111aaa111"]}`)
	list = waitCheck(t, h, "containers")
	if !list[0].ImageUpdate || !list[0].NotApplied || list[0].Status != "update-not-applied" {
		t.Fatalf("双状态异常: %+v", list[0])
	}
}

// 应用新镜像只重建不拉取；已应用时拒绝
func TestApplyImageNoPull(t *testing.T) {
	h, mock, _ := setup(t)
	mock.imageList[0]["Id"] = "sha256:img2img2img2"
	rec := adminReq(h, "POST", "/api/containers/apply-image", `{"id":"aaa111aaa111aaa111","name":"web"}`)
	if rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	if mock.pulls != 0 {
		t.Fatalf("应用不应拉取镜像，pulls=%d", mock.pulls)
	}
	if mock.createdCfg == nil || mock.createdCfg["Image"] != "nginx:latest" {
		t.Fatalf("应用重建配置异常: %v", mock.createdCfg)
	}
	// tag 与容器同 ID（已应用）应拒绝
	mock.imageList[0]["Id"] = "sha256:img1img1img1"
	rec = adminReq(h, "POST", "/api/containers/apply-image", `{"id":"aaa111aaa111aaa111","name":"web"}`)
	if rec.Code == 200 || !strings.Contains(rec.Body.String(), "无需应用") {
		t.Fatalf("已应用应拒绝: %d %s", rec.Code, rec.Body)
	}
	// 一键升级拉取一次
	rec = adminReq(h, "POST", "/api/containers/upgrade", `{"id":"aaa111aaa111aaa111","name":"web"}`)
	if rec.Code != 200 || mock.pulls != 1 {
		t.Fatalf("一键升级应拉取一次: %d pulls=%d %s", rec.Code, mock.pulls, rec.Body)
	}
}

// 镜像页检查更新
func TestImageCheckUpdates(t *testing.T) {
	h, mock, _ := setup(t)
	adminReq(h, "POST", "/api/images/check-updates", `{"refs":[]}`)
	list := waitCheck(t, h, "images")
	if len(list) != 1 || !list[0].ImageUpdate || list[0].Name != "nginx:latest" {
		t.Fatalf("镜像检查异常: %+v", list)
	}
	mock.remoteDigest = "sha256:oldoldoldold"
	adminReq(h, "POST", "/api/images/check-updates", `{"refs":["nginx:latest"]}`)
	list = waitCheck(t, h, "images")
	if list[0].Status != "latest" || list[0].ImageUpdate {
		t.Fatalf("镜像应已最新: %+v", list[0])
	}
}

// Compose 上传 .env：变量替换 + env_file 注入 + 保存回读
func TestComposeEnvUpload(t *testing.T) {
	h, mock, _ := setup(t)
	yamlText := "services:\n  web:\n    image: nginx:${TAG:-stable}\n    ports:\n      - \"${PORT}:80\"\n    env_file:\n      - .env\n    environment:\n      - MODE=prod\n"
	envText := "# 注释\nTAG=1.27\nPORT=9090\nDB_PASSWORD='s3cret'\nexport EXTRA=hello\n"
	body, _ := json.Marshal(map[string]any{"project": "envtest", "yaml": yamlText, "env": envText, "pull": false})
	rec := adminReq(h, "POST", "/api/compose/deploy", string(body))
	if rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	cfg := mock.createdCfg
	if cfg == nil || cfg["Image"] != "nginx:1.27" {
		t.Fatalf(".env 变量替换镜像异常: %v", cfg)
	}
	env, _ := cfg["Env"].([]any)
	joined := ""
	for _, e := range env {
		joined += e.(string) + ";"
	}
	for _, want := range []string{"TAG=1.27", "DB_PASSWORD=s3cret", "EXTRA=hello", "MODE=prod"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("env_file 注入缺 %s: %s", want, joined)
		}
	}
	host, _ := cfg["HostConfig"].(map[string]any)
	if _, ok := host["PortBindings"]; !ok {
		t.Fatalf("端口变量替换异常: %v", host)
	}
	rec = adminReq(h, "GET", "/api/compose/projects", "")
	if !strings.Contains(rec.Body.String(), "DB_PASSWORD") {
		t.Fatalf(".env 应保存可回读: %s", rec.Body)
	}
	// 无 .env 时 ${VAR:-默认} 生效
	vars, _ := parseDotEnv("")
	if got := substituteEnv("image: nginx:${TAG:-stable} $$HOME $MISSING", vars); got != "image: nginx:stable $HOME " {
		t.Fatalf("默认替换异常: %q", got)
	}
}

// 慢 registry：POST 立即返回（不撞网关超时），进度可轮询，结果缓存带完成时间
func TestCheckUpdatesAsyncSlowRegistry(t *testing.T) {
	h, mock, _ := setup(t)
	mock.distDelay = 1500 * time.Millisecond
	start := time.Now()
	rec := adminReq(h, "POST", "/api/containers/check-updates", `{"ids":[]}`)
	if rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	if elapsed := time.Since(start); elapsed > 700*time.Millisecond {
		t.Fatalf("POST 应立即返回，实际 %v", elapsed)
	}
	var job checkJob
	json.Unmarshal(rec.Body.Bytes(), &job)
	if !job.Running || job.Total < 1 {
		t.Fatalf("应返回进行中任务: %+v", job)
	}
	// 进行中重复点不新建任务
	rec = adminReq(h, "POST", "/api/containers/check-updates", `{"ids":[]}`)
	var job2 checkJob
	json.Unmarshal(rec.Body.Bytes(), &job2)
	if job2.ID != job.ID {
		t.Fatalf("进行中应复用任务: %s vs %s", job.ID, job2.ID)
	}
	list := waitCheck(t, h, "containers")
	if len(list) < 1 || list[0].Status != "update" {
		t.Fatalf("慢检查结果异常: %+v", list)
	}
	// 缓存：status 直接给上次结果与完成时间
	rec = adminReq(h, "GET", "/api/check-updates/status?kind=containers", "")
	json.Unmarshal(rec.Body.Bytes(), &job)
	if job.Running || job.Done != job.Total || job.Updates < 1 || job.FinishedAt == "" || len(job.Results) < 1 {
		t.Fatalf("缓存状态异常: %+v", job)
	}
}
