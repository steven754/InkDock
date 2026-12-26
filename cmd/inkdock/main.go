// 墨舱 InkDock：Docker 全功能管理台，手机/电脑同功能。
// 原生应用只走飞牛统一网关 Unix Socket（信任身份头，仅管理员可进），
// 不监听任何 TCP 端口。Docker 经 /var/run/docker.sock 管理。
//
// 启动原则（0.1.1）：任何外部依赖失败都不许进程退出。docker.sock 不通、
// 网关 socket 创建失败、端口被占、数据目录不可写，全部降级运行并写日志，
// 总览页显示明确错误与修复指引；监听失败的入口后台重试直至成功。
package main

import (
	"context"
	"log"
	"net"
	"net/http"
	"os"
	"os/user"
	"strconv"
	"strings"
	"time"

	"github.com/steven754/InkDock/internal/docker"
	"github.com/steven754/InkDock/internal/web"
)

func main() {
	log.SetFlags(log.LstdFlags)
	dataDir := envOr("INK_DATA", "./data")
	socketPath := os.Getenv("INK_SOCKET")
	// 原生应用只走统一网关 Unix socket，不监听 TCP 端口，无应用账号/密码。
	dockerSock := envOr("INK_DOCKER_SOCK", "/var/run/docker.sock")
	dockerTCP := os.Getenv("INK_DOCKER_TCP") // 仅测试/mock

	diagnose(dataDir, dockerSock)

	dc := docker.New(dockerSock, dockerTCP)
	h, err := web.New(dataDir, dc)
	if err != nil {
		// web.New 已做数据目录降级，走到这里也只记录不退出
		log.Printf("警告：初始化异常（继续运行）：%v", err)
	}

	// Docker 连通性只诊断不拦截：不通时总览页报错，进程照常起来
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := dc.Version(ctx); err != nil {
			log.Printf("警告：Docker 暂不可达（不影响应用启动，总览页会显示原因）：%v", err)
		} else {
			log.Printf("Docker 连接正常（socket %s）", dockerSock)
		}
	}()

	if socketPath != "" {
		gwMux := http.NewServeMux()
		h.Register(gwMux, "/app/inkdock")
		go serveUnixWithRetry(socketPath, web.RecoverMiddleware(web.GatewayMiddleware(gwMux)))
	} else {
		log.Printf("警告：未设置 INK_SOCKET，统一网关入口未启用，应用将无法打开（检查 cmd/main 环境变量）")
	}

	// 永不因外部依赖退出；被 stop 信号终止即可
	select {}
}

func serveUnixWithRetry(socketPath string, handler http.Handler) {
	for {
		_ = os.Remove(socketPath)
		ln, err := net.Listen("unix", socketPath)
		if err != nil {
			log.Printf("警告：飞牛统一网关 Unix Socket %s 创建失败：%v（5 秒后重试）", socketPath, err)
			time.Sleep(5 * time.Second)
			continue
		}
		_ = os.Chmod(socketPath, 0o666)
		log.Printf("飞牛统一网关入口：Unix Socket %s，前缀 /app/inkdock", socketPath)
		if err := http.Serve(ln, handler); err != nil {
			log.Printf("警告：网关服务中断：%v（5 秒后重新监听）", err)
			time.Sleep(5 * time.Second)
		}
	}
}

// diagnose 把启动环境写进日志（info.log），方便在 NAS 上定位权限问题。
func diagnose(dataDir, dockerSock string) {
	uid, gid := os.Getuid(), os.Getgid()
	groups, _ := os.Getgroups()
	names := make([]string, 0, len(groups))
	for _, g := range groups {
		if grp, err := user.LookupGroupId(strconv.Itoa(g)); err == nil {
			names = append(names, grp.Name+"("+strconv.Itoa(g)+")")
		} else {
			names = append(names, strconv.Itoa(g))
		}
	}
	log.Printf("墨舱 InkDock 启动诊断：uid=%d gid=%d 附加组=[%s] 数据目录=%s Docker socket=%s",
		uid, gid, strings.Join(names, " "), dataDir, dockerSock)
	if st, err := os.Stat(dockerSock); err != nil {
		log.Printf("警告：Docker socket 不存在或不可见：%v（请确认 Docker 服务已启动）", err)
	} else {
		log.Printf("Docker socket 状态：mode=%s", st.Mode())
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		log.Printf("警告：数据目录 %s 创建失败：%v（将降级到临时目录，审计/凭据不持久）", dataDir, err)
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
