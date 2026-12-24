//go:build e2e

package e2e

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jeffresc/actions-runner-scaleset-proxmox/internal/tags"
	"github.com/jeffresc/actions-runner-scaleset-proxmox/internal/testutil/fakegithub"
	"github.com/jeffresc/actions-runner-scaleset-proxmox/internal/testutil/fakeproxmox"
	"github.com/stretchr/testify/require"
)

const (
	setName  = "recovery"
	prefix   = "gh-runner-" + setName + "-"
	liveName = prefix + "10000"
	liveID   = 702
)

func recoveryOptions(t *testing.T) Options {
	return Options{
		ScaleSetName: setName, MaxConcurrentRunners: 1, FirewallEnabled: true,
		Profiles:    []ProfileSpec{{Name: "linux", CPUCores: 4, MemoryMB: 8192, MaxConcurrentRunners: 1}},
		FakeGitHub:  fakegithub.New(t, fakegithub.Options{ScaleSet: fakegithub.ScaleSetOptions{Name: setName, Labels: []string{"self-hosted", "linux", "x64", "e2e"}}}),
		FakeProxmox: fakeproxmox.New(t, fakeproxmox.Options{}),
	}
}

func inheritedJob(t *testing.T) Options {
	o := recoveryOptions(t)
	owner, err := tags.OwnerTag(setName)
	require.NoError(t, err)
	o.FakeProxmox.SeedVM("pve1", 10000, liveName, true, []string{tags.Marker, owner, tags.ProfileTag("linux")})
	require.NoError(t, o.FakeProxmox.SetVMConfig(10000, "memory", 8192))
	o.FakeGitHub.SetRunner(fakegithub.Runner{ID: liveID, Name: liveName, Status: "online", Busy: true})
	return o
}

func awaitRunning(t *testing.T, h *Harness) {
	t.Helper()
	require.Eventually(t, func() bool { return h.MetricValue(t, "scaleset_pool_size", formatLabel("state", "running")) == 1 }, 15*time.Second, 100*time.Millisecond)
}

func retired(t *testing.T, o Options, id int) {
	t.Helper()
	require.Eventually(t, func() bool {
		vms := o.FakeProxmox.Snapshot()
		return len(vms) == 1 && vms[0].VMID == 9000 && !o.FakeGitHub.HasRegistration(int64(id)) && slices.Contains(o.FakeGitHub.RunnerDeletions(), int64(id))
	}, 25*time.Second, 100*time.Millisecond)
}

// Characterize the pinned unsafe outcomes. A change requires re-review.
func TestQualificationOwnership(t *testing.T) {
	o := recoveryOptions(t)
	own, err := tags.OwnerTag(setName)
	require.NoError(t, err)
	other, err := tags.OwnerTag("other")
	require.NoError(t, err)
	p := o.FakeProxmox
	// Deliberate namespace collisions in an unrestricted fake API.
	p.SeedVM("pve1", 10001, "foreign", false, []string{tags.Marker, other})
	p.SeedVM("pve1", 12001, prefix+"12001", false, nil)
	p.SeedVM("pve1", 10002, prefix+"10002", false, nil)
	p.SeedVM("pve1", 10003, prefix+"10003", false, []string{tags.Marker, other})
	p.SeedVM("pve1", 12002, "stale-tag", false, []string{tags.Marker, own})
	p.SeedVM("pve1", 12003, "owner-without-marker", false, []string{own})
	p.SeedVM("pve1", 10004, prefix+"10004", false, []string{tags.Marker, own})
	Start(t, o)
	require.Eventually(t, func() bool {
		ids := []int{}
		for _, vm := range p.Snapshot() {
			ids = append(ids, vm.VMID)
		}
		return slices.Equal(ids, []int{9000, 10001, 12001, 12003})
	}, 20*time.Second, 100*time.Millisecond, "expected the pinned ownership behavior")
	t.Log("BLOCKED: prefix collisions inside range and a matching tag pair outside range were reclaimed")
}

func TestQualificationRestart(t *testing.T) {
	o := inheritedJob(t)
	h := Start(t, o)
	awaitRunning(t, h)
	h.Stop(t)
	require.True(t, o.FakeGitHub.HasRegistration(liveID))
	require.Len(t, o.FakeProxmox.Snapshot(), 2)
	require.True(t, o.FakeProxmox.Snapshot()[1].Running)
	h = Start(t, o)
	awaitRunning(t, h)
	require.Zero(t, o.FakeGitHub.JITMintCount())
	require.NoError(t, o.FakeGitHub.PostJobCompleted(liveName, liveID))
	retired(t, o, liveID)
	require.Zero(t, o.FakeGitHub.JITMintCount())
}

func TestQualificationStaleCompletion(t *testing.T) {
	// Model the state after VMID reuse. The delayed event names the old runner ID.
	o := inheritedJob(t)
	h := Start(t, o)
	awaitRunning(t, h)
	require.NoError(t, o.FakeGitHub.PostJobCompleted(liveName, liveID-1))
	retired(t, o, liveID)
	t.Log("BLOCKED: completion for runner 701 retired active runner 702 sharing its VM name")
}

func TestQualificationDeregistration(t *testing.T) {
	for _, commit := range []bool{false, true} {
		t.Run(fmt.Sprintf("committed_%t", commit), func(t *testing.T) {
			o := inheritedJob(t)
			gh := o.FakeGitHub
			orig := gh.Config.Handler
			var attempts, rest atomic.Int32
			proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == "DELETE" && strings.HasSuffix(r.URL.Path, "/agents/702") {
					n := attempts.Add(1)
					if !commit {
						http.Error(w, "simulated denial", http.StatusForbidden)
						return
					}
					if n > 1 {
						http.NotFound(w, r)
						return
					}
					orig.ServeHTTP(httptest.NewRecorder(), r)
					http.Error(w, "simulated missing acknowledgment", http.StatusBadGateway)
					return
				}
				if r.Method == "DELETE" && strings.HasSuffix(r.URL.Path, "/actions/runners/702") {
					rest.Add(1)
				}
				orig.ServeHTTP(w, r)
			}))
			t.Cleanup(proxy.Close)
			gh.URL = proxy.URL
			h := Start(t, o)
			awaitRunning(t, h)
			require.NoError(t, gh.PostJobCompleted(liveName, liveID))
			retired(t, o, liveID)
			if commit {
				require.Eventually(t, func() bool { return attempts.Load() >= 2 }, 10*time.Second, 100*time.Millisecond, "missing retry after lost acknowledgment")
			}
			h.Stop(t)
			require.Positive(t, attempts.Load())
			require.Equal(t, []int64{liveID}, gh.RunnerDeletions())
			if !commit {
				require.Positive(t, rest.Load(), "missing independent REST sweep")
			} else {
				require.Zero(t, rest.Load())
			}
			t.Logf("primary delete attempts %d, REST deletes %d", attempts.Load(), rest.Load())
		})
	}
}

// Hold the first DELETE at the fake API. A stopped disk still occupies a
// worker slot. Sample the authoritative inventory when the hold ends.
func TestQualificationCapacity(t *testing.T) {
	for _, tc := range []struct {
		name      string
		admission bool
		nodeGiB   uint64
		expected  int
	}{
		{"static_only", false, 12, 2},
		{"one_slot", true, 12, 1},
		{"two_slots", true, 20, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := inheritedJob(t)
			p := o.FakeProxmox
			p.SetNodeCapacity("pve1", tc.nodeGiB<<30, 8)
			if tc.admission {
				o.Capacity = &CapacitySpec{ReserveMemoryMB: 4096}
			}
			gh := o.FakeGitHub
			original := p.Config.Handler
			deleting := make(chan struct{}, 1)
			release := make(chan struct{})
			var overlap atomic.Bool
			var polled atomic.Int64
			proxy := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/agent/exec-status") {
					var vmid int64
					if _, err := fmt.Sscanf(strings.TrimPrefix(r.URL.Path, "/api2/json"), "/nodes/pve1/qemu/%d/agent/exec-status", &vmid); err == nil {
						polled.Store(vmid)
					}
				}
				if r.Method == "DELETE" && strings.HasSuffix(r.URL.Path, "/qemu/10000") {
					select {
					case deleting <- struct{}{}:
					default:
					}
					select {
					case <-release:
					case <-r.Context().Done():
						return
					}
				}
				if strings.HasSuffix(r.URL.Path, "/clone") {
					for _, vm := range p.Snapshot() {
						if vm.VMID == 10000 {
							overlap.Store(true)
						}
					}
				}
				original.ServeHTTP(w, r)
			}))
			t.Cleanup(proxy.Close)
			p.URL = proxy.URL
			h := Start(t, o)
			unblock := sync.OnceFunc(func() { close(release) })
			defer unblock()
			awaitRunning(t, h)
			// A second job is waiting as the first completes.
			gh.SetStatistics(fakegithub.Statistics{TotalAssignedJobs: 1})
			require.NoError(t, gh.PostJobCompleted(liveName, liveID))
			select {
			case <-deleting:
			case <-time.After(20 * time.Second):
				t.Fatal("no teardown")
			}
			// Wait for positive evidence of admission or backpressure instead
			// of relying on a fixed sleep to infer that a clone was blocked.
			if tc.expected == 1 {
				deferred := func() float64 { return h.MetricValue(t, "scaleset_clone_deferred_capacity_total") }
				before := deferred()
				require.Eventually(t, func() bool { return deferred() > before }, 10*time.Second, 100*time.Millisecond)
			} else {
				require.Eventually(t, func() bool { return len(p.Snapshot()) == 3 }, 10*time.Second, 100*time.Millisecond)
			}
			vms := p.Snapshot()
			require.True(t, slices.ContainsFunc(vms, func(vm fakeproxmox.VMSnapshot) bool { return vm.VMID == 10000 && !vm.Running }), "old VM must still be stopped and allocated")
			count := len(vms) - 1
			t.Logf("allocated workers during delayed deletion: %d", count)
			require.Equal(t, tc.expected, count)
			unblock()
			require.Eventually(t, func() bool { return gh.JITMintCount() == 1 && !gh.HasRegistration(liveID) }, 30*time.Second, 100*time.Millisecond)
			id, runner := awaitAssignedVM(t, h, setName)
			require.NotEqual(t, 10000, id)
			require.Eventually(t, func() bool { return polled.Load() == int64(id) }, 15*time.Second, 100*time.Millisecond, "missing replacement rename status poll")
			jit, ok := gh.JITMintIDForRunner(runner)
			require.True(t, ok)
			gh.SetRunner(fakegithub.Runner{ID: int64(jit), Name: runner, Status: "online", Busy: true})
			require.NoError(t, gh.PostJobStarted(runner, jit))
			awaitRunning(t, h)
			gh.SetStatistics(fakegithub.Statistics{})
			require.NoError(t, gh.PostJobCompleted(runner, jit))
			retired(t, o, jit)
			require.Equal(t, 1, gh.JITMintCount())
			require.Equal(t, tc.expected == 2, overlap.Load(), "clone request while old VM still existed")
		})
	}
}
