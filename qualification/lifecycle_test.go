//go:build e2e

package e2e

import (
	"fmt"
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
	var firstWrite sync.Once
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
		if strings.HasSuffix(path, "/agent/file-write") {
			firstWrite.Do(func() {
				// A mint alone does not populate the upstream fake's registration table.
				// Model an offline runner even when the guest never gets its config.
				for _, vm := range pve.Snapshot() {
					if path != fmt.Sprintf("/nodes/pve1/qemu/%d/agent/file-write", vm.VMID) {
						continue
					}
					id, ok := gh.JITMintIDForRunner(vm.Name)
					if ok && id == firstJITRunnerID {
						gh.SetRunner(fakegithub.Runner{ID: int64(id), Name: vm.Name, Status: "offline"})
						if failure {
							pve.InjectFault(fakeproxmox.Fault{Kind: fakeproxmox.FaultJITInjectFail, VMID: vm.VMID})
						}
						return
					}
				}
				t.Error("write did not match the single minted registration")
			})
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
