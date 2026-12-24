//go:build e2e

package e2e

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jeffresc/actions-runner-scaleset-proxmox/internal/testutil/fakegithub"
	"github.com/jeffresc/actions-runner-scaleset-proxmox/internal/testutil/fakeproxmox"
	"github.com/stretchr/testify/require"
)

const finalPath = "/opt/actions-runner/jitconfig.env"
const stagingPath = finalPath + ".tmp"

// Validate the synthetic fakegithub payload, not a real GitHub JIT schema.
func matchesMint(file, content, name string, id int) bool {
	encoded, ok := strings.CutPrefix(content, "JIT_CONFIG='")
	if !ok || file != stagingPath {
		return false
	}
	encoded, ok = strings.CutSuffix(encoded, "'\n")
	if !ok {
		return false
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	var token struct {
		ID   int    `json:"runner_id"`
		Name string `json:"runner_name"`
	}
	return err == nil && json.Unmarshal(raw, &token) == nil && token.ID == id && token.Name == name
}

func linkedRequest(full json.RawMessage) bool {
	// The pinned client can omit the false value.
	switch string(full) {
	case "", "0", "false":
		return true
	}
	return false
}

func TestCloneMode(t *testing.T) {
	require.True(t, linkedRequest(nil))
	require.True(t, linkedRequest(json.RawMessage("0")))
	require.False(t, linkedRequest(json.RawMessage("1")))
	require.False(t, linkedRequest(json.RawMessage("true")))
}

func TestMintBinding(t *testing.T) {
	content := "JIT_CONFIG='" + base64.StdEncoding.EncodeToString([]byte(`{"runner_id":42,"runner_name":"worker"}`)) + "'\n"
	require.True(t, matchesMint(stagingPath, content, "worker", 42))
	require.False(t, matchesMint(stagingPath, content, "worker", 43))
	require.False(t, matchesMint(stagingPath, content, "other", 42))
	require.False(t, matchesMint(finalPath, content, "worker", 42))
	require.False(t, matchesMint(stagingPath, "", "worker", 42))
}

// Read the synthetic request without changing the fake handler's input.
func deliveryBody(r *http.Request, target any) bool {
	raw, err := io.ReadAll(r.Body)
	r.Body.Close()
	r.Body = io.NopCloser(bytes.NewReader(raw))
	return err == nil && json.Unmarshal(raw, target) == nil
}

func TestLinuxQualification(t *testing.T) {
	for _, outcome := range []string{"completed", "canceled", "write_failure"} {
		t.Run(outcome, func(t *testing.T) { qualify(t, outcome) })
	}
}

func qualify(t *testing.T, outcome string) {
	const name = "qualification"
	gh := fakegithub.New(t, fakegithub.Options{ScaleSet: fakegithub.ScaleSetOptions{
		Name: name, Labels: []string{"self-hosted", "linux", "x64", "e2e"},
	}})
	pve := fakeproxmox.New(t, fakeproxmox.Options{})
	failure := outcome == "write_failure"

	// Keep only method and path. Never log the JIT body, headers or query.
	registered := map[int]bool{}
	var lock sync.Mutex
	var calls []string
	snapshot := func() []string {
		lock.Lock()
		defer lock.Unlock()
		return slices.Clone(calls)
	}
	original := pve.Config.Handler
	recorder := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/api2/json")
		lock.Lock()
		calls = append(calls, r.Method+" "+path)
		lock.Unlock()
		if strings.HasSuffix(path, "/clone") {
			var body struct{ Full json.RawMessage }
			if !deliveryBody(r, &body) || !linkedRequest(body.Full) {
				t.Error("expected linked clone request")
			}
		}
		if strings.HasSuffix(path, "/agent/file-write") {
			var body struct{ File, Content string }
			valid := false
			if deliveryBody(r, &body) {
				for _, vm := range pve.Snapshot() {
					if path != fmt.Sprintf("/nodes/pve1/qemu/%d/agent/file-write", vm.VMID) {
						continue
					}
					id, ok := gh.JITMintIDForRunner(vm.Name)
					if !ok || !matchesMint(body.File, body.Content, vm.Name, id) {
						break
					}
					valid = true
					// Minting alone does not populate the fake registration table.
					lock.Lock()
					if !registered[id] {
						registered[id] = true
						gh.SetRunner(fakegithub.Runner{ID: int64(id), Name: vm.Name, Status: "offline"})
						if failure && id == firstJITRunnerID {
							pve.InjectFault(fakeproxmox.Fault{Kind: fakeproxmox.FaultJITInjectFail, VMID: vm.VMID})
						}
					}
					lock.Unlock()
					break
				}
			}
			if !valid {
				t.Error("temporary write did not match the worker's JIT mint")
			}
		}
		if strings.HasSuffix(path, "/agent/exec") {
			var body struct{ Command []string }
			if !deliveryBody(r, &body) || !slices.Equal(body.Command, []string{"mv", stagingPath, finalPath}) {
				t.Error("unexpected guest command instead of atomic JIT rename")
			}
		}
		original.ServeHTTP(w, r)
	}))
	t.Cleanup(recorder.Close)
	pve.URL = recorder.URL

	gh.SetStatistics(fakegithub.Statistics{TotalAssignedJobs: 1})
	h := Start(t, Options{
		MaxConcurrentRunners: 1, ScaleSetName: name, FakeGitHub: gh, FakeProxmox: pve,
		FirewallEnabled: true,
		Profiles:        []ProfileSpec{{Name: "linux", CPUCores: 4, MemoryMB: 8192, HotSize: 0, WarmSize: 0, MaxConcurrentRunners: 1}},
	})
	wait := func(f func() bool, msg string) {
		t.Helper()
		require.Eventually(t, f, 45*time.Second, 100*time.Millisecond, msg)
	}
	// Hold one unit of demand until the job completes. A failed delivery
	// must consume a worker, then retry on a fresh VM with a fresh ID.
	expected := 1
	if failure {
		expected = 2
	}
	var previous int
	for attempt := 0; attempt < expected; attempt++ {
		var vmid int
		wait(func() bool {
			for _, call := range snapshot() {
				if !strings.HasSuffix(call, "/agent/file-write") {
					continue
				}
				var v int
				if _, err := fmt.Sscanf(call, "POST /nodes/pve1/qemu/%d/agent/file-write", &v); err == nil && v != previous {
					vmid = v
					return true
				}
			}
			return false
		}, "no write to a fresh worker")
		require.True(t, vmid >= 10000 && vmid < 11000)
		prefix := fmt.Sprintf("/nodes/pve1/qemu/%d", vmid)
		id := firstJITRunnerID + attempt
		failed := failure && attempt == 0
		if !failed {
			wait(func() bool { return slices.Contains(snapshot(), "GET "+prefix+"/agent/exec-status") }, "no rename acknowledgment poll")
			ordered := snapshot()
			write := slices.Index(ordered, "POST "+prefix+"/agent/file-write")
			rename := slices.Index(ordered, "POST "+prefix+"/agent/exec")
			poll := slices.Index(ordered, "GET "+prefix+"/agent/exec-status")
			require.True(t, write >= 0 && write < rename && rename < poll, "unexpected delivery sequence")
			got, runner := awaitAssignedVM(t, h, name)
			require.Equal(t, vmid, got)
			minted, ok := gh.JITMintIDForRunner(runner)
			require.True(t, ok)
			require.Equal(t, id, minted)
			gh.SetRunner(fakegithub.Runner{ID: int64(id), Name: runner, Status: "online", Busy: true})
			require.NoError(t, gh.PostJobStarted(runner, id))
			wait(func() bool { return h.MetricValue(t, "scaleset_pool_size", formatLabel("state", "running")) == 1 }, "worker never ran")
			gh.SetStatistics(fakegithub.Statistics{})
			if outcome == "canceled" {
				require.NoError(t, gh.PostCancellation(runner, id))
			} else {
				require.NoError(t, gh.PostJobCompleted(runner, id))
			}
		} else {
			wait(func() bool {
				return h.MetricValue(t, "scaleset_proxmox_api_errors_total", formatLabel("operation", "inject_jit"), formatLabel("node", "pve1")) >= 1
			}, "no delivery failure observed")
		}
		wait(func() bool {
			for _, vm := range pve.Snapshot() {
				if vm.VMID == vmid {
					return false
				}
			}
			return slices.Contains(gh.RunnerDeletions(), int64(id)) && !gh.HasRegistration(int64(id))
		}, "original VM or runner not cleaned up")

		trace := snapshot()
		start := slices.Index(trace, "POST "+prefix+"/status/start")
		for _, op := range []string{"POST " + prefix + "/firewall/rules", "PUT " + prefix + "/firewall/options"} {
			i := slices.Index(trace, op)
			require.True(t, i >= 0 && i < start, "missing firewall configuration before first start: %s", op)
		}
		require.Contains(t, trace, "DELETE "+prefix)
		require.Contains(t, trace, "POST "+prefix+"/status/start")
		require.Contains(t, trace, "GET "+prefix+"/agent/get-osinfo")
		require.Equal(t, !failed, slices.Contains(trace, "POST "+prefix+"/agent/exec"))

		t.Logf("VM %d removed, runner %d deletion observed", vmid, id)
		previous = vmid
	}
	require.Equal(t, expected, gh.JITMintCount())
	trace := snapshot()
	var clones int
	for _, call := range trace {
		if strings.HasSuffix(call, "/clone") {
			clones++
		}
		if strings.Contains(call, "/qemu/") {
			t.Log(call)
		}
	}
	require.Equal(t, expected, clones, "unexpected extra worker")
	require.Contains(t, trace, "POST /nodes/pve1/qemu/9000/clone")
	require.Len(t, pve.Snapshot(), 1, "only the base template should remain")
	require.Equal(t, 9000, pve.Snapshot()[0].VMID)
}
