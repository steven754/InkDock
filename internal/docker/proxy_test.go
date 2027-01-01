package docker

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"
)

func TestNormalizeAndMaskProxy(t *testing.T) {
	if got, err := NormalizeProxyURL("192.168.1.10:7891"); err != nil || got != "http://192.168.1.10:7891" {
		t.Fatalf("裸地址应补 http: %s %v", got, err)
	}
	if _, err := NormalizeProxyURL("ftp://127.0.0.1:21"); err == nil {
		t.Fatal("ftp 代理应拒绝")
	}
	if _, err := NormalizeProxyURL("http://"); err == nil {
		t.Fatal("无主机应拒绝")
	}
	if got := MaskProxyURL("socks5://user:secret@127.0.0.1:7891"); strings.Contains(got, "secret") || !strings.Contains(got, "****") {
		t.Fatalf("密码应打码: %s", got)
	}
}

// HTTP 代理真实转发：请求经代理服务器到达目标
func TestProxyHTTPClientViaHTTPProxy(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "via-target")
	}))
	defer target.Close()
	var sawProxy bool
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawProxy = true
		resp, err := http.Get(r.URL.String())
		if err != nil {
			http.Error(w, err.Error(), 502)
			return
		}
		defer resp.Body.Close()
		_, _ = io.Copy(w, resp.Body)
	}))
	defer proxySrv.Close()
	client, err := ProxyHTTPClient(proxySrv.URL)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Get(target.URL)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !sawProxy || string(body) != "via-target" {
		t.Fatalf("应经代理转发: saw=%v body=%s", sawProxy, body)
	}
}

// SOCKS5 代理真实转发：最小 socks5 服务器
func TestProxyHTTPClientViaSOCKS5(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "via-socks")
	}))
	defer target.Close()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go serveSocks5(conn)
		}
	}()
	client, err := ProxyHTTPClient("socks5://" + ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Get(target.URL)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "via-socks" {
		t.Fatalf("SOCKS5 转发异常: %s", body)
	}
}

func serveSocks5(conn net.Conn) {
	defer conn.Close()
	buf := make([]byte, 512)
	n, err := conn.Read(buf) // greeting
	if err != nil || n < 2 {
		return
	}
	conn.Write([]byte{0x05, 0x00})
	n, err = conn.Read(buf) // request
	if err != nil || n < 10 {
		return
	}
	// 只处理 IPv4
	ip := net.IP(buf[4:8]).String()
	port := int(buf[8])<<8 | int(buf[9])
	up, err := net.Dial("tcp", net.JoinHostPort(ip, fmt.Sprint(port)))
	if err != nil {
		conn.Write([]byte{0x05, 0x05, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		return
	}
	defer up.Close()
	conn.Write([]byte{0x05, 0x00, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
	go io.Copy(up, conn)
	io.Copy(conn, up)
}

// 经代理拉取：模拟 registry（索引+子manifest+config+层）与 Docker load
func TestPullViaRegistry(t *testing.T) {
	config := []byte(`{"architecture":"` + runtime.GOARCH + `","os":"linux","rootfs":{"type":"layers","diff_ids":[]}}`)
	configDigest := "sha256:" + shaHex(config)
	var layerBuf bytes.Buffer
	gz := gzip.NewWriter(&layerBuf)
	_, _ = gz.Write([]byte("fake-layer-tar-content"))
	_ = gz.Close()
	layerDigest := "sha256:" + shaHex(layerBuf.Bytes())
	child := fmt.Sprintf(`{"mediaType":"application/vnd.oci.image.manifest.v1+json","config":{"digest":%q,"mediaType":"application/vnd.oci.image.config.v1+json"},"layers":[{"digest":%q,"mediaType":"application/vnd.oci.image.layer.v1.tar+gzip","size":%d}]}`,
		configDigest, layerDigest, layerBuf.Len())
	childDigest := "sha256:" + shaHex([]byte(child))
	index := fmt.Sprintf(`{"mediaType":"application/vnd.oci.image.index.v1+json","manifests":[{"digest":%q,"mediaType":"application/vnd.oci.image.manifest.v1+json","platform":{"os":"linux","architecture":%q}}]}`,
		childDigest, runtime.GOARCH)
	indexDigest := "sha256:" + shaHex([]byte(index))

	reg := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/manifests/latest"):
			w.Header().Set("Docker-Content-Digest", indexDigest)
			fmt.Fprint(w, index)
		case strings.HasSuffix(r.URL.Path, "/manifests/"+childDigest):
			w.Header().Set("Docker-Content-Digest", childDigest)
			fmt.Fprint(w, child)
		case strings.HasSuffix(r.URL.Path, "/blobs/"+configDigest):
			_, _ = w.Write(config)
		case strings.HasSuffix(r.URL.Path, "/blobs/"+layerDigest):
			_, _ = w.Write(layerBuf.Bytes())
		default:
			http.NotFound(w, r)
		}
	}))
	defer reg.Close()

	var loadedTar []byte
	dockerSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/images/load") {
			loadedTar, _ = io.ReadAll(r.Body)
			fmt.Fprint(w, `{"stream":"Loaded image: test/app:latest\n"}`)
			return
		}
		http.NotFound(w, r)
	}))
	defer dockerSrv.Close()

	c := New("/nonexistent.sock", strings.TrimPrefix(dockerSrv.URL, "http://"))
	// ref 用 localhost registry 指向模拟站：parseRegistryRef 对 localhost 用 http
	host := strings.TrimPrefix(reg.URL, "http://")
	var progress bytes.Buffer
	digest, err := c.PullViaRegistry(context.Background(), host+"/test/app:latest", "", "", "", t.TempDir(), &progress)
	if err != nil {
		t.Fatal(err)
	}
	if digest != indexDigest {
		t.Fatalf("应返回索引 digest: %s", digest)
	}
	// 校验导入 tar 含 manifest.json/config/解压后的 layer.tar
	names := map[string]string{}
	tr := tar.NewReader(bytes.NewReader(loadedTar))
	for {
		hdr, err := tr.Next()
		if err != nil {
			break
		}
		data, _ := io.ReadAll(tr)
		names[hdr.Name] = string(data)
	}
	if !strings.Contains(names["manifest.json"], "test/app:latest") && !strings.Contains(names["manifest.json"], "/test/app:latest") {
		t.Fatalf("manifest.json 应含 RepoTags: %v", names)
	}
	foundLayer := false
	for name, data := range names {
		if strings.HasSuffix(name, "layer.tar") && data == "fake-layer-tar-content" {
			foundLayer = true
		}
	}
	if !foundLayer {
		t.Fatalf("层应解压后导入: %v", names)
	}
}

func shaHex(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
