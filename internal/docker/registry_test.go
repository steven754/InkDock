package docker

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParseRegistryRef(t *testing.T) {
	cases := []struct{ ref, base, repo, tag string }{
		{"nginx", "https://registry-1.docker.io", "library/nginx", "latest"},
		{"nginx:1.27", "https://registry-1.docker.io", "library/nginx", "1.27"},
		{"guohuiyuan/go-music-dl:latest", "https://registry-1.docker.io", "guohuiyuan/go-music-dl", "latest"},
		{"docker.io/library/nginx:latest", "https://registry-1.docker.io", "library/nginx", "latest"},
		{"ghcr.io/fish2018/pansou-web:latest", "https://ghcr.io", "fish2018/pansou-web", "latest"},
		{"ccr.ccs.tencentyun.com/jianzhichu/dysync:latest", "https://ccr.ccs.tencentyun.com", "jianzhichu/dysync", "latest"},
		{"localhost:5000/app:v1", "http://localhost:5000", "app", "v1"},
	}
	for _, c := range cases {
		base, repo, tag := parseRegistryRef(c.ref)
		if base != c.base || repo != c.repo || tag != c.tag {
			t.Fatalf("%s -> (%s,%s,%s)，期望 (%s,%s,%s)", c.ref, base, repo, tag, c.base, c.repo, c.tag)
		}
	}
}

// 模拟 registry：无 token 时 401 + WWW-Authenticate，取匿名/凭据 token 后 HEAD 给索引 digest
func TestDirectDigestTokenFlow(t *testing.T) {
	var gotBasicUser, gotScope, gotAccept string
	var srv *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		gotScope = r.URL.Query().Get("scope")
		if u, _, ok := r.BasicAuth(); ok {
			gotBasicUser = u
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"token":"good-token"}`)
	})
	mux.HandleFunc("/v2/guohuiyuan/go-music-dl/manifests/latest", func(w http.ResponseWriter, r *http.Request) {
		gotAccept = r.Header.Get("Accept")
		if r.Header.Get("Authorization") != "Bearer good-token" {
			w.Header().Set("WWW-Authenticate",
				fmt.Sprintf(`Bearer realm="%s/token",service="registry.docker.io",scope="repository:guohuiyuan/go-music-dl:pull"`, srv.URL))
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Docker-Content-Digest", "sha256:ef66c6d06825e9f2cc73eb943e9a73510a56e1b59e03a073355fd049c0e203de")
		w.WriteHeader(http.StatusOK)
	})
	srv = httptest.NewServer(mux)
	defer srv.Close()

	// 匿名 token
	digest, err := directDigestAt(context.Background(), srv.URL, "guohuiyuan/go-music-dl", "latest", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(digest, "sha256:ef66c6d06825") {
		t.Fatalf("digest 异常: %s", digest)
	}
	if gotScope != "repository:guohuiyuan/go-music-dl:pull" {
		t.Fatalf("scope 异常: %s", gotScope)
	}
	if !strings.Contains(gotAccept, "application/vnd.oci.image.index.v1+json") ||
		!strings.Contains(gotAccept, "manifest.list") {
		t.Fatalf("Accept 应含索引类型: %s", gotAccept)
	}
	if gotBasicUser != "" {
		t.Fatalf("匿名不应带 basic auth，实际 %s", gotBasicUser)
	}

	// 有凭据时带 basic auth 取 token
	digest, err = directDigestAt(context.Background(), srv.URL, "guohuiyuan/go-music-dl", "latest", "alice", "secret")
	if err != nil {
		t.Fatal(err)
	}
	if gotBasicUser != "alice" {
		t.Fatalf("应带凭据取 token，实际 basic user=%s", gotBasicUser)
	}
}

func TestDirectDigestAccessTokenAnd404(t *testing.T) {
	var srv *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"access_token":"at-token"}`)
	})
	mux.HandleFunc("/v2/library/nginx/manifests/latest", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer at-token" {
			// 不带 scope，靠兜底拼 repository:<repo>:pull
			w.Header().Set("WWW-Authenticate", fmt.Sprintf(`Bearer realm="%s/token",service="registry.docker.io"`, srv.URL))
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Docker-Content-Digest", "sha256:abcabcabcabc")
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/v2/library/ghost/manifests/latest", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	srv = httptest.NewServer(mux)
	defer srv.Close()

	digest, err := directDigestAt(context.Background(), srv.URL, "library/nginx", "latest", "", "")
	if err != nil || digest != "sha256:abcabcabcabc" {
		t.Fatalf("access_token 流程异常: %s %v", digest, err)
	}
	if _, err := directDigestAt(context.Background(), srv.URL, "library/ghost", "latest", "", ""); err == nil ||
		!strings.Contains(err.Error(), "404") {
		t.Fatalf("404 应报错并带状态: %v", err)
	}
}

func TestNormalizeMirrorURL(t *testing.T) {
	cases := map[string]string{
		"https://docker.m.daocloud.io":  "https://docker.m.daocloud.io",
		"https://docker.m.daocloud.io/": "https://docker.m.daocloud.io",
		"docker.1ms.run":                "https://docker.1ms.run",
		"mirror.example.com:5000":       "https://mirror.example.com:5000",
		"http://192.168.1.10:5000/":     "http://192.168.1.10:5000",
		"localhost:5000":                "http://localhost:5000",
		"  https://a.example.com  ":     "https://a.example.com",
		"":                              "",
		"://bad":                        "",
	}
	for in, want := range cases {
		if got := NormalizeMirrorURL(in); got != want {
			t.Errorf("NormalizeMirrorURL(%q)=%q，期望 %q", in, got, want)
		}
	}
	got := ParseRegistryMirrors([]string{"docker.1ms.run", "https://docker.1ms.run/", "", "https://docker.m.daocloud.io"})
	if len(got) != 2 || got[0] != "https://docker.1ms.run" || got[1] != "https://docker.m.daocloud.io" {
		t.Fatalf("ParseRegistryMirrors 归一化去重异常: %v", got)
	}
	if !IsDockerHubRef("nginx:latest") || !IsDockerHubRef("docker.io/library/nginx") || IsDockerHubRef("ghcr.io/a/b") {
		t.Fatal("IsDockerHubRef 判定异常")
	}
}

// 加速站走 token+HEAD manifest，官方镜像补 library/ 前缀
func TestMirrorDigest(t *testing.T) {
	var srv *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"token":"m-token"}`)
	})
	mux.HandleFunc("/v2/library/nginx/manifests/latest", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer m-token" {
			w.Header().Set("WWW-Authenticate", fmt.Sprintf(`Bearer realm="%s/token",service="registry.docker.io",scope="repository:library/nginx:pull"`, srv.URL))
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Docker-Content-Digest", "sha256:ef66c6d06825")
		w.WriteHeader(http.StatusOK)
	})
	srv = httptest.NewServer(mux)
	defer srv.Close()

	digest, err := MirrorDigest(context.Background(), srv.URL, "nginx:latest", "", "")
	if err != nil || digest != "sha256:ef66c6d06825" {
		t.Fatalf("MirrorDigest 异常: %s %v", digest, err)
	}
	if _, err := MirrorDigest(context.Background(), "://bad", "nginx:latest", "", ""); err == nil {
		t.Fatal("无效加速地址应报错")
	}
}
