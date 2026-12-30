// Package docker 是 Docker Engine API 的极简客户端（标准库零依赖）。
// 通过 unix socket（默认 /var/run/docker.sock）或 TCP（测试/mock）通信。
package docker

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const apiVersion = "v1.43"

type Client struct {
	SocketPath string // unix socket 路径
	TCPAddr    string // 非空时用 TCP（mock 测试）
	http       *http.Client
}

func New(socketPath, tcpAddr string) *Client {
	c := &Client{SocketPath: socketPath, TCPAddr: tcpAddr}
	tr := &http.Transport{}
	if tcpAddr == "" {
		tr.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", socketPath)
		}
	}
	c.http = &http.Client{Transport: tr}
	return c
}

func (c *Client) base() string {
	if c.TCPAddr != "" {
		return "http://" + c.TCPAddr
	}
	return "http://docker"
}

// Do 发起 API 请求，path 以 / 开头（不含版本前缀）。
func (c *Client) Do(ctx context.Context, method, path string, body any) (*http.Response, error) {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base()+"/"+apiVersion+path, rdr)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("连接 Docker 失败（socket %s）：%w。请确认 Docker 服务已启动", c.SocketPath, err)
	}
	return resp, nil
}

// JSON 请求并解码 JSON；非 2xx 返回 Docker 的 message。
func (c *Client) JSON(ctx context.Context, method, path string, body, out any) error {
	resp, err := c.Do(ctx, method, path, body)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if resp.StatusCode >= 300 {
		var e struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(data, &e)
		if e.Message != "" {
			return fmt.Errorf("Docker: %s", e.Message)
		}
		return fmt.Errorf("Docker 返回 %s: %s", resp.Status, strings.TrimSpace(string(data)))
	}
	if out != nil && len(data) > 0 {
		return json.Unmarshal(data, out)
	}
	return nil
}

// RawJSON 返回原始 JSON（透传给前端做详情展示）。
func (c *Client) RawJSON(ctx context.Context, path string) (json.RawMessage, error) {
	var raw json.RawMessage
	err := c.JSON(ctx, http.MethodGet, path, nil, &raw)
	return raw, err
}

func q(params url.Values) string {
	if len(params) == 0 {
		return ""
	}
	return "?" + params.Encode()
}

// ---- 类型（只取界面需要的字段，其余透传 inspect）----

type Version struct {
	Version    string `json:"Version"`
	APIVersion string `json:"ApiVersion"`
	Os         string `json:"Os"`
	Arch       string `json:"Arch"`
}

type Info struct {
	Containers        int    `json:"Containers"`
	ContainersRunning int    `json:"ContainersRunning"`
	ContainersPaused  int    `json:"ContainersPaused"`
	ContainersStopped int    `json:"ContainersStopped"`
	Images            int    `json:"Images"`
	ServerVersion     string `json:"ServerVersion"`
	NCPU              int    `json:"NCPU"`
	MemTotal          int64  `json:"MemTotal"`
}

type Port struct {
	IP          string `json:"IP,omitempty"`
	PrivatePort int    `json:"PrivatePort"`
	PublicPort  int    `json:"PublicPort,omitempty"`
	Type        string `json:"Type"`
}

type Container struct {
	ID      string            `json:"Id"`
	Names   []string          `json:"Names"`
	Image   string            `json:"Image"`
	ImageID string            `json:"ImageID"`
	Command string            `json:"Command"`
	Created int64             `json:"Created"`
	State   string            `json:"State"`
	Status  string            `json:"Status"`
	Ports   []Port            `json:"Ports"`
	Labels  map[string]string `json:"Labels"`
}

func (ct *Container) Name() string {
	if len(ct.Names) > 0 {
		return strings.TrimPrefix(ct.Names[0], "/")
	}
	return ct.ID[:12]
}

type Image struct {
	ID          string   `json:"Id"`
	RepoTags    []string `json:"RepoTags"`
	RepoDigests []string `json:"RepoDigests"`
	Created     int64    `json:"Created"`
	Size        int64    `json:"Size"`
	Containers  int      `json:"Containers"`
}

type Volume struct {
	Name       string            `json:"Name"`
	Driver     string            `json:"Driver"`
	Mountpoint string            `json:"Mountpoint"`
	CreatedAt  string            `json:"CreatedAt"`
	Labels     map[string]string `json:"Labels"`
	UsageData  *struct {
		Size     int64 `json:"Size"`
		RefCount int   `json:"RefCount"`
	} `json:"UsageData,omitempty"`
}

type Network struct {
	ID         string `json:"Id"`
	Name       string `json:"Name"`
	Driver     string `json:"Driver"`
	Scope      string `json:"Scope"`
	Internal   bool   `json:"Internal"`
	Containers map[string]struct {
		Name        string `json:"Name"`
		IPv4Address string `json:"IPv4Address"`
	} `json:"Containers"`
}

type Stats struct {
	CPUPercent float64 `json:"cpuPercent"`
	MemUsage   int64   `json:"memUsage"`
	MemLimit   int64   `json:"memLimit"`
	MemPercent float64 `json:"memPercent"`
	NetRx      int64   `json:"netRx"`
	NetTx      int64   `json:"netTx"`
}

type rawStats struct {
	CPUStats struct {
		CPUUsage struct {
			TotalUsage  uint64   `json:"total_usage"`
			PercpuUsage []uint64 `json:"percpu_usage"`
		} `json:"cpu_usage"`
		SystemCPUUsage uint64 `json:"system_cpu_usage"`
		OnlineCPUs     int    `json:"online_cpus"`
	} `json:"cpu_stats"`
	PreCPUStats struct {
		CPUUsage struct {
			TotalUsage uint64 `json:"total_usage"`
		} `json:"cpu_usage"`
		SystemCPUUsage uint64 `json:"system_cpu_usage"`
	} `json:"precpu_stats"`
	MemoryStats struct {
		Usage int64 `json:"usage"`
		Limit int64 `json:"limit"`
		Stats struct {
			InactiveFile int64 `json:"inactive_file"`
		} `json:"stats"`
	} `json:"memory_stats"`
	Networks map[string]struct {
		RxBytes int64 `json:"rx_bytes"`
		TxBytes int64 `json:"tx_bytes"`
	} `json:"networks"`
}

func computeStats(r *rawStats) Stats {
	s := Stats{MemUsage: r.MemoryStats.Usage - r.MemoryStats.Stats.InactiveFile, MemLimit: r.MemoryStats.Limit}
	if s.MemUsage < 0 {
		s.MemUsage = r.MemoryStats.Usage
	}
	if s.MemLimit > 0 {
		s.MemPercent = float64(s.MemUsage) / float64(s.MemLimit) * 100
	}
	cpuDelta := float64(r.CPUStats.CPUUsage.TotalUsage) - float64(r.PreCPUStats.CPUUsage.TotalUsage)
	sysDelta := float64(r.CPUStats.SystemCPUUsage) - float64(r.PreCPUStats.SystemCPUUsage)
	cpus := r.CPUStats.OnlineCPUs
	if cpus == 0 {
		cpus = len(r.CPUStats.CPUUsage.PercpuUsage)
	}
	if cpus == 0 {
		cpus = 1
	}
	if sysDelta > 0 && cpuDelta >= 0 {
		s.CPUPercent = cpuDelta / sysDelta * float64(cpus) * 100
	}
	for _, n := range r.Networks {
		s.NetRx += n.RxBytes
		s.NetTx += n.TxBytes
	}
	return s
}

// ---- API 方法 ----

func (c *Client) Version(ctx context.Context) (*Version, error) {
	var v Version
	err := c.JSON(ctx, "GET", "/version", nil, &v)
	return &v, err
}

func (c *Client) Info(ctx context.Context) (*Info, error) {
	var v Info
	err := c.JSON(ctx, "GET", "/info", nil, &v)
	return &v, err
}

// RegistryMirrors 读 daemon /info 的 RegistryConfig.Mirrors（镜像加速地址），归一化去重。
func (c *Client) RegistryMirrors(ctx context.Context) ([]string, error) {
	var v struct {
		RegistryConfig struct {
			Mirrors []string `json:"Mirrors"`
		} `json:"RegistryConfig"`
	}
	if err := c.JSON(ctx, "GET", "/info", nil, &v); err != nil {
		return nil, err
	}
	return ParseRegistryMirrors(v.RegistryConfig.Mirrors), nil
}

func (c *Client) DiskUsage(ctx context.Context) (json.RawMessage, error) {
	return c.RawJSON(ctx, "/system/df")
}

func (c *Client) Containers(ctx context.Context) ([]Container, error) {
	var out []Container
	err := c.JSON(ctx, "GET", "/containers/json?all=true", nil, &out)
	if out == nil {
		out = []Container{}
	}
	return out, err
}

func (c *Client) ContainerAction(ctx context.Context, id, action string) error {
	switch action {
	case "start", "stop", "restart", "pause", "unpause", "kill":
		return c.JSON(ctx, "POST", "/containers/"+url.PathEscape(id)+"/"+action, nil, nil)
	case "remove":
		return c.JSON(ctx, "DELETE", "/containers/"+url.PathEscape(id)+"?force=true&v=false", nil, nil)
	}
	return fmt.Errorf("未知操作 %s", action)
}

func (c *Client) InspectContainer(ctx context.Context, id string) (json.RawMessage, error) {
	return c.RawJSON(ctx, "/containers/"+url.PathEscape(id)+"/json")
}

func (c *Client) ContainerStats(ctx context.Context, id string) (*Stats, error) {
	var r rawStats
	if err := c.JSON(ctx, "GET", "/containers/"+url.PathEscape(id)+"/stats?stream=false", nil, &r); err != nil {
		return nil, err
	}
	s := computeStats(&r)
	return &s, nil
}

// Logs 返回日志流（已解复用）。follow=true 时持续输出直到 ctx 取消。
func (c *Client) Logs(ctx context.Context, id string, tail string, follow bool) (io.ReadCloser, error) {
	p := url.Values{"stdout": {"true"}, "stderr": {"true"}, "timestamps": {"true"}, "tail": {tail}}
	if follow {
		p.Set("follow", "true")
	}
	resp, err := c.Do(ctx, "GET", "/containers/"+url.PathEscape(id)+"/logs"+q(p), nil)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		data, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return nil, fmt.Errorf("Docker 返回 %s: %s", resp.Status, strings.TrimSpace(string(data)))
	}
	return &demuxReader{r: bufio.NewReader(resp.Body), closer: resp.Body}, nil
}

// demuxReader 解 Docker 多路复用日志帧（8 字节头）；纯文本流原样透传。
type demuxReader struct {
	r      *bufio.Reader
	closer io.Closer
	buf    []byte
}

func (d *demuxReader) Read(p []byte) (int, error) {
	for len(d.buf) == 0 {
		hdr := make([]byte, 8)
		if _, err := io.ReadFull(d.r, hdr); err != nil {
			return 0, err
		}
		// 帧头特征：stream 字节 0/1/2，后 3 字节为 0
		if hdr[0] > 2 || hdr[1] != 0 || hdr[2] != 0 || hdr[3] != 0 {
			// 不是帧流（tty 容器）：把已读字节放回缓冲后直读
			d.buf = append(d.buf, hdr...)
			rest := make([]byte, 4096)
			n, err := d.r.Read(rest)
			d.buf = append(d.buf, rest[:n]...)
			if len(d.buf) == 0 {
				return 0, err
			}
			break
		}
		size := binary.BigEndian.Uint32(hdr[4:8])
		if size > 16<<20 {
			return 0, fmt.Errorf("日志帧过大")
		}
		payload := make([]byte, size)
		if _, err := io.ReadFull(d.r, payload); err != nil {
			return 0, err
		}
		d.buf = payload
	}
	n := copy(p, d.buf)
	d.buf = d.buf[n:]
	return n, nil
}

func (d *demuxReader) Close() error { return d.closer.Close() }

func (c *Client) Images(ctx context.Context) ([]Image, error) {
	var out []Image
	err := c.JSON(ctx, "GET", "/images/json?all=false", nil, &out)
	if out == nil {
		out = []Image{}
	}
	return out, err
}

func (c *Client) InspectImage(ctx context.Context, id string) (json.RawMessage, error) {
	return c.RawJSON(ctx, "/images/"+url.PathEscape(id)+"/json")
}

func (c *Client) RemoveImage(ctx context.Context, id string) error {
	return c.JSON(ctx, "DELETE", "/images/"+url.PathEscape(id)+"?force=false&noprune=false", nil, nil)
}

func (c *Client) PruneImages(ctx context.Context) (json.RawMessage, error) {
	var raw json.RawMessage
	err := c.JSON(ctx, "POST", "/images/prune", nil, &raw)
	return raw, err
}

// Pull 拉取镜像，进度 JSON 行原样写入 w。
func (c *Client) Pull(ctx context.Context, ref string, w io.Writer) error {
	name, tag := ref, "latest"
	if i := strings.LastIndex(ref, ":"); i > strings.LastIndex(ref, "/") && i >= 0 {
		name, tag = ref[:i], ref[i+1:]
	}
	p := url.Values{"fromImage": {name}, "tag": {tag}}
	resp, err := c.Do(ctx, "POST", "/images/create"+q(p), nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		data, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("Docker 返回 %s: %s", resp.Status, strings.TrimSpace(string(data)))
	}
	_, err = io.Copy(w, resp.Body)
	return err
}

func (c *Client) Volumes(ctx context.Context) ([]Volume, error) {
	var out struct {
		Volumes []Volume `json:"Volumes"`
	}
	err := c.JSON(ctx, "GET", "/volumes", nil, &out)
	if out.Volumes == nil {
		out.Volumes = []Volume{}
	}
	return out.Volumes, err
}

func (c *Client) CreateVolume(ctx context.Context, name string) error {
	return c.JSON(ctx, "POST", "/volumes/create", map[string]any{"Name": name}, nil)
}

func (c *Client) RemoveVolume(ctx context.Context, name string) error {
	return c.JSON(ctx, "DELETE", "/volumes/"+url.PathEscape(name), nil, nil)
}

func (c *Client) Networks(ctx context.Context) ([]Network, error) {
	var out []Network
	err := c.JSON(ctx, "GET", "/networks", nil, &out)
	if out == nil {
		out = []Network{}
	}
	return out, err
}

func (c *Client) InspectNetwork(ctx context.Context, id string) (json.RawMessage, error) {
	return c.RawJSON(ctx, "/networks/"+url.PathEscape(id))
}

func (c *Client) CreateNetwork(ctx context.Context, name, driver string) error {
	if driver == "" {
		driver = "bridge"
	}
	return c.JSON(ctx, "POST", "/networks/create", map[string]any{"Name": name, "Driver": driver}, nil)
}

func (c *Client) RemoveNetwork(ctx context.Context, id string) error {
	return c.JSON(ctx, "DELETE", "/networks/"+url.PathEscape(id), nil, nil)
}

// Events 拉取最近事件（until=now 立即返回已有事件）。
func (c *Client) Events(ctx context.Context, since time.Time) ([]json.RawMessage, error) {
	p := url.Values{"since": {fmt.Sprint(since.Unix())}, "until": {fmt.Sprint(time.Now().Unix())}}
	resp, err := c.Do(ctx, "GET", "/events"+q(p), nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		data, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("Docker 返回 %s: %s", resp.Status, strings.TrimSpace(string(data)))
	}
	var out []json.RawMessage
	dec := json.NewDecoder(resp.Body)
	for {
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			break
		}
		out = append(out, raw)
	}
	if out == nil {
		out = []json.RawMessage{}
	}
	return out, nil
}

// ExecCreate 在容器内创建 exec 实例（tty）。
func (c *Client) ExecCreate(ctx context.Context, containerID string, cmd []string) (string, error) {
	var out struct {
		ID string `json:"Id"`
	}
	err := c.JSON(ctx, "POST", "/containers/"+url.PathEscape(containerID)+"/exec", map[string]any{
		"AttachStdin": true, "AttachStdout": true, "AttachStderr": true, "Tty": true, "Cmd": cmd,
	}, &out)
	return out.ID, err
}

// ExecStart 以 hijack 方式启动 exec，返回双向连接。
func (c *Client) ExecStart(execID string) (net.Conn, error) {
	var conn net.Conn
	var err error
	if c.TCPAddr != "" {
		conn, err = net.DialTimeout("tcp", c.TCPAddr, 5*time.Second)
	} else {
		conn, err = net.DialTimeout("unix", c.SocketPath, 5*time.Second)
	}
	if err != nil {
		return nil, fmt.Errorf("连接 Docker 失败：%w", err)
	}
	body := `{"Detach":false,"Tty":true}`
	host := "docker"
	if c.TCPAddr != "" {
		host = c.TCPAddr
	}
	fmt.Fprintf(conn, "POST /%s/exec/%s/start HTTP/1.1\r\nHost: %s\r\nContent-Type: application/json\r\nContent-Length: %d\r\nConnection: Upgrade\r\nUpgrade: tcp\r\n\r\n%s",
		apiVersion, url.PathEscape(execID), host, len(body), body)
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, nil)
	if err != nil {
		conn.Close()
		return nil, err
	}
	if resp.StatusCode != http.StatusSwitchingProtocols && resp.StatusCode != http.StatusOK {
		data, _ := io.ReadAll(resp.Body)
		conn.Close()
		return nil, fmt.Errorf("exec 启动失败 %s: %s", resp.Status, strings.TrimSpace(string(data)))
	}
	if br.Buffered() > 0 {
		return &bufferedConn{Conn: conn, r: br}, nil
	}
	return conn, nil
}

type bufferedConn struct {
	net.Conn
	r *bufio.Reader
}

func (b *bufferedConn) Read(p []byte) (int, error) { return b.r.Read(p) }

// CreateContainer 用给定配置创建容器（重建用）。
func (c *Client) CreateContainer(ctx context.Context, name string, cfg map[string]any) (string, error) {
	var out struct {
		ID string `json:"Id"`
	}
	path := "/containers/create"
	if name != "" {
		path += "?name=" + url.QueryEscape(name)
	}
	err := c.JSON(ctx, "POST", path, cfg, &out)
	return out.ID, err
}

func (c *Client) RenameContainer(ctx context.Context, id, name string) error {
	return c.JSON(ctx, "POST", "/containers/"+url.PathEscape(id)+"/rename?name="+url.QueryEscape(name), nil, nil)
}
