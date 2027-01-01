package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/steven754/InkDock/internal/docker"
)

func TestRebuildKeepsActualVolumes(t *testing.T) {
	var insp map[string]any
	err := json.Unmarshal([]byte(`{
 "Id":"old","Name":"/db","State":{"Running":true},"Config":{"Volumes":{"/implicit":{}}},
 "HostConfig":{"Binds":["named:/named:ro","/short","/host:/config"],"Mounts":[{"Type":"volume","Target":"/long","VolumeOptions":{"NoCopy":true}}]},
 "Mounts":[
  {"Type":"volume","Name":"auto1","Destination":"/implicit","RW":false},
  {"Type":"volume","Name":"auto2","Destination":"/short","RW":true},
  {"Type":"volume","Name":"auto3","Destination":"/long","RW":true},
  {"Type":"volume","Name":"named","Destination":"/named","RW":false},
  {"Type":"bind","Source":"/host","Destination":"/config"}]}`), &insp)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := buildCreateCfg(insp, nil)
	if err != nil {
		t.Fatal(err)
	}
	stripImageDefaults(plan.config, map[string]any{"Volumes": map[string]any{"/implicit": map[string]any{}}})
	host := plan.config["HostConfig"].(map[string]any)
	mounts := host["Mounts"].([]any)
	binds := host["Binds"].([]any)
	if len(mounts) != 2 || len(binds) != 3 || binds[0] != "named:/named:ro" || binds[1] != "auto2:/short" || binds[2] != "/host:/config" {
		t.Fatalf("changed mounts: %v", host)
	}
	spec := mounts[0].(map[string]any)
	if spec["Source"] != "auto3" || spec["VolumeOptions"] == nil {
		t.Fatal(spec)
	}
	added := mounts[1].(map[string]any)
	if added["Source"] != "auto1" || added["Target"] != "/implicit" || added["ReadOnly"] != true || len(plan.volumes) != 4 {
		t.Fatal(added, plan.volumes)
	}
}

func TestEditPreservesImplicitButHonorsExplicitReplacement(t *testing.T) {
	host := map[string]any{"Binds": []any{"before:/a"}}
	insp := map[string]any{"Mounts": []any{map[string]any{"Type": "volume", "Name": "before", "Destination": "/a"}, map[string]any{"Type": "volume", "Name": "keep", "Destination": "/b"}}}
	want, err := preserveVolumes(insp, host, []string{"after:/a"})
	if err != nil || len(want) != 1 || want["/b"] != "keep" || host["Binds"].([]any)[0] != "after:/a" {
		t.Fatal(err, want, host)
	}
}

func TestRecreateRecovery(t *testing.T) {
	for _, tc := range []string{"success", "volume mismatch", "rename conflict", "create and restore fail", "request canceled", "new container exits", "backup cleanup failed"} {
		t.Run(tc, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var mu sync.Mutex
			oldName, backup := "db", ""
			oldRunning, newRunning := true, false
			var removed []string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				defer mu.Unlock()
				op := strings.TrimPrefix(r.URL.Path, "/v1.43/containers/")
				if r.Method == "DELETE" {
					removed = append(removed, op)
					if op == "old" && tc == "backup cleanup failed" {
						http.Error(w, "cleanup failed", 500)
						return
					}
					if op == "old" && r.URL.Query().Get("force") == "true" {
						t.Error("backup removed by force")
					}
					w.WriteHeader(204)
					return
				}
				switch op {
				case "old/json", "new/json":
					name, id, running, vol := oldName, "old", oldRunning, "kept"
					if op == "new/json" {
						name, id, running = "db", "new", newRunning
						if tc == "volume mismatch" {
							vol = "different"
						}
					}
					json.NewEncoder(w).Encode(map[string]any{"Id": id, "Name": "/" + name, "State": map[string]any{"Running": running}, "Mounts": []any{map[string]any{"Type": "volume", "Destination": "/data", "Name": vol}}})
					return
				case "old/stop":
					oldRunning = false
				case "old/rename":
					dest := r.URL.Query().Get("name")
					if dest != "db" {
						backup = dest
						if tc == "rename conflict" {
							http.Error(w, "occupied", 409)
							return
						}
					} else if tc == "create and restore fail" {
						http.Error(w, "rename failed", 500)
						return
					}
					oldName = dest
				case "create":
					if tc == "request canceled" {
						cancel()
						return
					}
					if tc == "create and restore fail" {
						http.Error(w, "create failed", 500)
						return
					}
					json.NewEncoder(w).Encode(map[string]string{"Id": "new"})
					return
				case "new/start":
					newRunning = tc != "new container exits"
				case "old/start":
					if tc == "create and restore fail" {
						http.Error(w, "start failed", 500)
						return
					}
					oldRunning = true
				default:
					t.Errorf("unexpected operation %s", op)
				}
				w.WriteHeader(204)
			}))
			defer server.Close()
			h := Handler{Docker: docker.New("", strings.TrimPrefix(server.URL, "http://"))}
			newID, err := h.recreateWithConfig(ctx, &rebuildPlan{id: "old", name: "db", running: true, config: map[string]any{}, volumes: map[string]string{"/data": "kept"}})
			mu.Lock()
			defer mu.Unlock()
			if !strings.HasPrefix(backup, "db-inkdock-backup-") || backup == "db-inkdock-backup-" {
				t.Fatalf("unsafe backup name: %s", backup)
			}
			switch tc {
			case "success", "backup cleanup failed":
				if newID != "new" || !newRunning || strings.Join(removed, ",") != "old" {
					t.Fatal(newID, err, removed)
				}
				if tc == "success" && err != nil {
					t.Fatal(err)
				}
				if tc == "backup cleanup failed" && (err == nil || !strings.Contains(err.Error(), backup)) {
					t.Fatal(err)
				}
			case "create and restore fail":
				if err == nil || len(removed) != 0 || strings.Contains(err.Error(), "已回滚") || !strings.Contains(err.Error(), backup) || !strings.Contains(err.Error(), "rename failed") || !strings.Contains(err.Error(), "start failed") {
					t.Fatal(err, removed)
				}
			default:
				if err == nil || !strings.Contains(err.Error(), "已回滚") || !oldRunning || oldName != "db" {
					t.Fatal(err, removed, oldName, oldRunning)
				}
				if tc == "volume mismatch" && newRunning {
					t.Fatal("started with wrong volume")
				}
				want := ""
				if tc == "volume mismatch" || tc == "new container exits" {
					want = "new"
				}
				if strings.Join(removed, ",") != want {
					t.Fatalf("unexpected delete: %v", removed)
				}
			}
		})
	}
}
