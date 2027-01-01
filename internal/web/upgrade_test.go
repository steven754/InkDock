package web

import (
	"context"
	"encoding/json"
	"errors"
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

// 升级重建：旧镜像默认的 Cmd/Env(PATH) 不能强加给新镜像，用户覆盖要保留（dysync dotnet 故障）
func TestStripImageDefaults(t *testing.T) {
	createCfg := map[string]any{
		"Image":      "app:latest",
		"Entrypoint": []any{"dotnet"},
		"Cmd":        []any{"App.dll"},
		"WorkingDir": "/app",
		"User":       "1000",
		"Env":        []any{"PATH=/usr/share/dotnet:/usr/bin", "ASPNETCORE_URLS=http://+:10101", "MY_TOKEN=abc"},
		"Labels":     map[string]any{"org.opencontainers.image.title": "app", "my.label": "keep"},
	}
	oldImageCfg := map[string]any{
		"Entrypoint": []any{"dotnet"},
		"Cmd":        []any{"App.dll"},
		"WorkingDir": "/app",
		"Env":        []any{"PATH=/usr/share/dotnet:/usr/bin", "ASPNETCORE_URLS=http://+:80"},
		"Labels":     map[string]any{"org.opencontainers.image.title": "app"},
	}
	stripImageDefaults(createCfg, oldImageCfg)
	for _, k := range []string{"Entrypoint", "Cmd", "WorkingDir"} {
		if _, ok := createCfg[k]; ok {
			t.Fatalf("旧镜像默认 %s 应删除，让新镜像默认生效: %v", k, createCfg)
		}
	}
	if createCfg["User"] != "1000" {
		t.Fatalf("用户覆盖的 User 应保留: %v", createCfg)
	}
	env, _ := createCfg["Env"].([]any)
	if len(env) != 2 || env[0] != "ASPNETCORE_URLS=http://+:10101" || env[1] != "MY_TOKEN=abc" {
		t.Fatalf("Env 应只保留用户改过/新增的条目（旧 PATH 删除）: %v", env)
	}
	labels, _ := createCfg["Labels"].(map[string]any)
	if len(labels) != 1 || labels["my.label"] != "keep" {
		t.Fatalf("Labels 应只保留用户新增键: %v", labels)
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

// 拉取后旧镜像变无标签：列表 Image 只剩摘要，也要找回原始 tag 标未应用（dysync 回滚情形）
func TestNotAppliedUntaggedOldImage(t *testing.T) {
	h, mock, _ := setup(t)
	mock.containers[0]["Image"] = "sha256:img1img1img1"
	mock.imageList[0]["Id"] = "sha256:img2img2img2"
	rec := adminReq(h, "GET", "/api/containers", "")
	body := rec.Body.String()
	if !strings.Contains(body, `"imageDisplay":"nginx:latest"`) || !strings.Contains(body, `"notApplied":true`) {
		t.Fatalf("无标签旧镜像应找回 tag 并标未应用: %s", body)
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

// 镜像使用状态：容器 ImageID == 镜像 ID 算使用中（无标签旧镜像也算），名称去前导斜杠
func TestImageUsedBy(t *testing.T) {
	h, mock, _ := setup(t)
	// db 容器用的是无标签旧镜像 pg16；再加一个没人用的镜像
	mock.imageList = append(mock.imageList,
		map[string]any{"Id": "sha256:pg16pg16pg16", "RepoTags": []string{"<none>:<none>"}, "Size": 1000, "Created": 1766400000},
		map[string]any{"Id": "sha256:unusedunused", "RepoTags": []string{"redis:7"}, "Size": 2000, "Created": 1766300000},
	)
	rec := adminReq(h, "GET", "/api/images", "")
	if rec.Code != 200 {
		t.Fatal(rec.Body.String())
	}
	var views []imageView
	if err := json.Unmarshal(rec.Body.Bytes(), &views); err != nil {
		t.Fatal(err)
	}
	byID := map[string]imageView{}
	for _, v := range views {
		byID[v.ID] = v
	}
	nginx := byID["sha256:img1img1img1"]
	if nginx.UsedByCount != 1 || len(nginx.UsedByNames) != 1 || nginx.UsedByNames[0] != "web" {
		t.Fatalf("nginx 应被 web 使用中: %+v", nginx)
	}
	old := byID["sha256:pg16pg16pg16"]
	if old.UsedByCount != 1 || len(old.UsedByNames) != 1 || old.UsedByNames[0] != "db" {
		t.Fatalf("无标签旧镜像应被 db 使用中: %+v", old)
	}
	unused := byID["sha256:unusedunused"]
	if unused.UsedByCount != 0 || len(unused.UsedByNames) != 0 {
		t.Fatalf("redis 应未被使用: %+v", unused)
	}
	if !strings.Contains(rec.Body.String(), `"usedByCount":0`) {
		t.Fatalf("未使用镜像也应输出 usedByCount:0: %s", rec.Body)
	}
}

// daemon distribution 经加速入口 401、加速站也查不到时，直连 registry 兜底查 digest
func TestCheckOneDirectFallback(t *testing.T) {
	h, mock, _ := setup(t)
	mock.dist401 = true
	old, oldMirror, oldDelay := directDigest, mirrorDigest, mirrorRetryDelay
	mirrorRetryDelay = 0
	defer func() { directDigest, mirrorDigest, mirrorRetryDelay = old, oldMirror, oldDelay }()
	mirrorDigest = func(ctx context.Context, mirror, ref, username, password, proxy string) (string, error) {
		return "", errors.New("加速站返回 502")
	}

	// 直连查到新 digest -> 有更新（本地 oldoldoldold）
	directDigest = func(ctx context.Context, ref, username, password, proxy string) (string, error) {
		if ref != "nginx:latest" {
			t.Errorf("直连 ref 异常: %s", ref)
		}
		return "sha256:newnewnewnew", nil
	}
	got := h.checkOne(context.Background(), "nginx:latest")
	if !got.ImageUpdate || got.Status != "update" || got.RemoteDigest != "newnewnewnew" {
		t.Fatalf("兜底应检出更新: %+v", got)
	}

	// 直连与本地一致 -> 已最新
	directDigest = func(ctx context.Context, ref, username, password, proxy string) (string, error) {
		return "sha256:oldoldoldold", nil
	}
	got = h.checkOne(context.Background(), "nginx:latest")
	if got.Status != "latest" || got.ImageUpdate {
		t.Fatalf("兜底一致应已最新: %+v", got)
	}

	// 全失败 -> error 且原因汇总试过的入口
	directDigest = func(ctx context.Context, ref, username, password, proxy string) (string, error) {
		return "", errors.New("直连仓库返回 404 Not Found")
	}
	got = h.checkOne(context.Background(), "nginx:latest")
	if got.Status != "error" || !strings.Contains(got.Message, "401") ||
		!strings.Contains(got.Message, "兜底全失败") ||
		!strings.Contains(got.Message, "docker.m.daocloud.io") ||
		!strings.Contains(got.Message, "registry-1.docker.io 直连") {
		t.Fatalf("全失败应明示汇总原因: %+v", got)
	}
}

// Docker Hub 兜底链顺序：内置 daocloud -> 1ms -> daemon 配置的加速站（去重）-> 直连；
// 每站失败重试 1 次，任一成功即判定
func TestCheckOneMirrorFallback(t *testing.T) {
	h, mock, _ := setup(t)
	mock.dist401 = true
	mock.mirrors = []string{"mirror.example.com", "https://mirror.example.com/", "https://docker.m.daocloud.io/"}
	old, oldMirror, oldDelay := directDigest, mirrorDigest, mirrorRetryDelay
	mirrorRetryDelay = 0
	defer func() { directDigest, mirrorDigest, mirrorRetryDelay = old, oldMirror, oldDelay }()

	// daocloud 两次都失败 -> 1ms 成功；不应试 daemon 站、不应直连
	var tried []string
	mirrorDigest = func(ctx context.Context, mirror, ref, username, password, proxy string) (string, error) {
		tried = append(tried, mirror)
		if mirror == "https://docker.m.daocloud.io" {
			return "", errors.New("daocloud 挂了")
		}
		return "sha256:newnewnewnew", nil // 1ms 成功
	}
	directDigest = func(ctx context.Context, ref, username, password, proxy string) (string, error) {
		t.Error("加速站成功后不应再直连")
		return "", errors.New("不应到达")
	}
	got := h.checkOne(context.Background(), "nginx:latest")
	if !got.ImageUpdate || got.RemoteDigest != "newnewnewnew" {
		t.Fatalf("加速站兜底应检出更新: %+v", got)
	}
	want := []string{"https://docker.m.daocloud.io", "https://docker.m.daocloud.io", "https://docker.1ms.run"}
	if len(tried) != len(want) {
		t.Fatalf("兜底顺序/重试异常: %v", tried)
	}
	for i := range want {
		if tried[i] != want[i] {
			t.Fatalf("兜底顺序/重试异常: %v", tried)
		}
	}

	// 内置两站都挂 -> daemon 配置的加速站成功（与本地一致 -> 已最新），且去重只试一次该站
	h.mirrorsAt = h.mirrorsAt.Add(-time.Hour) // 强制刷新 mirrors 缓存
	tried = nil
	mirrorDigest = func(ctx context.Context, mirror, ref, username, password, proxy string) (string, error) {
		tried = append(tried, mirror)
		if mirror == "https://mirror.example.com" {
			return "sha256:oldoldoldold", nil
		}
		return "", errors.New("内置站挂了")
	}
	got = h.checkOne(context.Background(), "nginx:latest")
	want = []string{
		"https://docker.m.daocloud.io", "https://docker.m.daocloud.io",
		"https://docker.1ms.run", "https://docker.1ms.run",
		"https://mirror.example.com",
	}
	if got.Status != "latest" || len(tried) != len(want) {
		t.Fatalf("daemon 站兜底应已最新: %+v tried=%v", got, tried)
	}
	for i := range want {
		if tried[i] != want[i] {
			t.Fatalf("兜底顺序/去重异常: %v", tried)
		}
	}

	// 首站第一次失败、重试成功 -> 不再试后面的站
	tried = nil
	mirrorDigest = func(ctx context.Context, mirror, ref, username, password, proxy string) (string, error) {
		tried = append(tried, mirror)
		if len(tried) == 1 {
			return "", errors.New("第一次抖动")
		}
		return "sha256:newnewnewnew", nil
	}
	got = h.checkOne(context.Background(), "nginx:latest")
	if !got.ImageUpdate || len(tried) != 2 || tried[0] != tried[1] {
		t.Fatalf("重试成功应检出更新且只试首站两次: %+v tried=%v", got, tried)
	}

	// 非 Docker Hub 不走加速站，只直连
	mirrorDigest = func(ctx context.Context, mirror, ref, username, password, proxy string) (string, error) {
		t.Error("非 Docker Hub 不应走加速站")
		return "", errors.New("不应到达")
	}
	directDigest = func(ctx context.Context, ref, username, password, proxy string) (string, error) {
		return "sha256:newnewnewnew", nil
	}
	got = h.checkOne(context.Background(), "ghcr.io/fish2018/pansou-web:latest")
	if !got.ImageUpdate {
		t.Fatalf("GHCR 直连兜底应检出更新: %+v", got)
	}
}

// 兜底链参数：并发 3、单项 75s、直连官方 5s 且剩余不足跳过
func TestFallbackChainParams(t *testing.T) {
	if checkConcurrency != 3 {
		t.Fatalf("检查并发应为 3，实际 %d", checkConcurrency)
	}
	if checkItemTimeout != 75*time.Second {
		t.Fatalf("单项超时应为 75s，实际 %v", checkItemTimeout)
	}
	if directHubTimeout != 5*time.Second {
		t.Fatalf("直连官方超时应为 5s，实际 %v", directHubTimeout)
	}
	chain := hubMirrorChain([]string{"https://docker.1ms.run/", "mirror.example.com", "docker.m.daocloud.io"})
	want := []string{"https://docker.m.daocloud.io", "https://docker.1ms.run", "https://mirror.example.com"}
	if len(chain) != len(want) {
		t.Fatalf("兜底链去重异常: %v", chain)
	}
	for i := range want {
		if chain[i] != want[i] {
			t.Fatalf("兜底链顺序异常: %v", chain)
		}
	}
}

// 全失败汇总按入口标明失败类型，尾部关键信息不被截掉
func TestFallbackFailureSummary(t *testing.T) {
	h, mock, _ := setup(t)
	mock.dist401 = true
	old, oldMirror, oldDelay := directDigest, mirrorDigest, mirrorRetryDelay
	mirrorRetryDelay = 0
	defer func() { directDigest, mirrorDigest, mirrorRetryDelay = old, oldMirror, oldDelay }()
	mirrorDigest = func(ctx context.Context, mirror, ref, username, password, proxy string) (string, error) {
		if strings.Contains(mirror, "daocloud") {
			return "", errors.New(`直连仓库失败：Head "https://docker.m.daocloud.io/v2/library/nginx/manifests/latest": net/http: TLS handshake timeout`)
		}
		return "", errors.New(`直连仓库取 token 失败：Get "https://docker.1ms.run/token": EOF`)
	}
	directDigest = func(ctx context.Context, ref, username, password, proxy string) (string, error) {
		return "", errors.New("context deadline exceeded")
	}
	got := h.checkOne(context.Background(), "nginx:latest")
	for _, want := range []string{
		"docker.m.daocloud.io：TLS 握手超时",
		"docker.1ms.run：连接被关闭（EOF）",
		"registry-1.docker.io 直连：超时",
	} {
		if !strings.Contains(got.Message, want) {
			t.Fatalf("失败汇总应含 %q，实际: %s", want, got.Message)
		}
	}

	// 剩余时间不足：跳过直连官方，不调用 directDigest
	directDigest = func(ctx context.Context, ref, username, password, proxy string) (string, error) {
		t.Error("剩余时间不足时不应直连官方")
		return "", errors.New("不应到达")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if _, err := h.fallbackDigest(ctx, "nginx:latest", "", ""); err == nil ||
		!strings.Contains(err.Error(), "剩余时间不足，跳过") {
		t.Fatalf("剩余时间不足应跳过直连: %v", err)
	}
}
