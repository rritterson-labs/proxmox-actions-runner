# Linux controller qualification

**Live pilot blocked.** The [recovery tests](#ownership-recovery-and-capacity-results) reproduced unintended VM deletion on ownership collisions and delayed job completion. A successful test command confirms the recorded behavior.

Run this check on Linux with Git, Python 3, tar, sha256sum, Go 1.26.8 and loopback sockets. Start from this repository's root. Use a disposable environment without deployment credentials. The download step needs network access.

```sh
upstream=$(mktemp -d)
git clone --no-checkout https://github.com/JeffResc/actions-runner-scaleset-proxmox.git "$upstream"
git -C "$upstream" checkout --detach 7ee9a8716b327da05cb8bcc629a4eea034391078
(cd "$upstream" && GOWORK=off GOTOOLCHAIN=local go mod download)
python3 qualification/run.py "$upstream"
```

[run.py](run.py) exports the pinned Git object into a temporary directory, ignores working-tree edits, verifies the module cache and builds the controller before adding tests. It disables module downloads, uses a temporary home and passes a small environment allowlist to Go. This is not network isolation. The upstream test harness supplies fake credentials and loopback endpoints. Use a trusted checkout and cache. The source checkout and module cache remain after the run.

The first pass runs four upstream scenarios against the original source. They cover standalone job completion, state transitions, firewall setup and persistent delivery failure. The second pass adds [our scenarios](lifecycle_test.go) and a [fake GitHub helper](fakegithub/events.go) to the temporary test tree. Two negative-control tests also check rejection of full-clone flags and stale or malformed synthetic JIT payloads. Both lifecycle passes invoke the production application in process. No controller package is patched. No VM boots or real job executes.

## Review baseline

Use [v0.1.5 at 7ee9a87](https://github.com/JeffResc/actions-runner-scaleset-proxmox/tree/7ee9a8716b327da05cb8bcc629a4eea034391078) as a reproducible test baseline. Keep tests here and consume the upstream release directly. Consider a maintained patch only if a required behavior cannot be achieved with configuration or a guest change.

The [original architecture review](../docs/architecture.md) examined a later snapshot, 986c0de. [Changes since that review](https://github.com/JeffResc/actions-runner-scaleset-proxmox/compare/986c0de...767f608) up to 767f608 affect go.mod and go.sum only. The ownership classification and completion handler at 767f608 still match v0.1.5 by source inspection. Only the release was executed. Both later snapshots include [profile label validation](https://github.com/JeffResc/actions-runner-scaleset-proxmox/commit/1baf0c77957850d6e350a7eb128e0f14c469f7b8) absent from v0.1.5. Use one homogeneous profile per scale set. Recheck releases and dependencies before a live pilot.

| Component | Reviewed version | License file |
| --- | --- | --- |
| Controller | v0.1.5 | [GPL v3](https://github.com/JeffResc/actions-runner-scaleset-proxmox/blob/7ee9a8716b327da05cb8bcc629a4eea034391078/LICENSE) |
| GitHub scale set client | v0.4.0 | [MIT](https://github.com/actions/scaleset/blob/v0.4.0/LICENSE) |
| Proxmox client | v0.8.1 | [Apache 2.0](https://github.com/luthermonson/go-proxmox/blob/v0.8.1/LICENSE) |
| GitHub App authentication | v2.19.0 | [Apache 2.0](https://github.com/bradleyfalzon/ghinstallation/blob/v2.19.0/LICENSE) |

This covers the controller and selected integration dependencies. Review the full dependency and guest inventory before redistribution.

## Ownership, recovery and capacity results

[Eight additional cases](recovery_test.go) use the pinned application and unrestricted in-memory services. A pass means that the observed behavior matched the recorded result. Two cases deliberately reproduce unsafe outcomes and print BLOCKED. Treat a change in either outcome as a reason to review the new behavior before updating the assertions.

### Ownership collisions block deployment

With zero standby workers, the controller discovered stopped guests on startup and reclaimed the ones it considered surplus. The matching tag pair consists of the static marker and the owner tag for this scale set.

| Simulated guest | Observed result |
| --- | --- |
| Foreign name and foreign tags inside the range | Preserved |
| Matching name prefix outside the range, no tags | Preserved |
| Owner tag alone outside the range, no marker | Preserved |
| Matching name prefix inside the range, no tags | Deleted |
| Matching name prefix inside the range, another scale set's tags | Deleted |
| Matching tag pair outside the range, unrelated name | Deleted |
| Matching name, range and tag pair | Deleted as expected |

The fake allowed deletion. Real ACL decisions remain untested. Before a live pilot, require independent resource boundaries and deny mutations when ownership signals conflict. Test that protected VMs survive even when visible to discovery. Keep ambiguous resources for operator reconciliation.

### Recovery and delayed messages

- **Restart succeeded.** The controller adopted a busy VM and registration, stopped cleanly and started again against the same services. It returned to Running without minting another JIT configuration, then cleaned up on completion. This does not cover abrupt process death or storage loss.
- **Stale completion blocks deployment.** Starting from the state after name and VMID reuse, the fake sent a completion for registration 701 while registration 702 was busy under the same name. The controller deleted the current VM and deregistered 702. The test seeds the reused identity directly. It does not wait out a cooldown or establish the frequency of delayed GitHub events. Require completion to match the current assignment before teardown, including after restart. A cooldown alone cannot verify identity.
- **Denied deletion recovered.** The primary runner deletion returned HTTP 403. The independent REST orphan sweep removed the registration after the fixture's grace interval. Recovery depends on list and delete rights through that separate path.
- **Lost acknowledgment converged.** The fake applied the deletion, returned HTTP 502 and answered subsequent attempts with 404. The VM and registration were gone even though the controller could log a cleanup error. No second effective deletion was needed.

### A job limit does not cap allocated VMs

All three cases use one 8 GiB worker profile, one concurrent job, zero standbys and a second job waiting as the first finishes. The fake holds the first VM's DELETE while the test observes either a replacement or a capacity deferral. It then releases the deletion and requires the next job to complete on another VM with both registrations removed.

| Simulated node | Memory admission | Worker VMs during delayed deletion |
| --- | --- | ---: |
| 12 GiB | Off | 2 |
| 12 GiB | On, 4 GiB reserved | 1 |
| 20 GiB | On, 4 GiB reserved | 2 |

The counts include a stopped VM awaiting deletion. They measure inventory, not simultaneous running jobs or actual disk use. The one-slot case recorded a capacity deferral and no clone request until the old VM disappeared. Spare memory permits overlap. For a hard one-VM ceiling, count provisioning and deleting workers against the same allocation budget until deletion is confirmed. Verify the bound independently of memory availability before a pilot.

## Live pilot gates

- **Guest readiness.** [WaitReady](https://github.com/JeffResc/actions-runner-scaleset-proxmox/blob/7ee9a8716b327da05cb8bcc629a4eea034391078/internal/provisioner/provisioner.go#L1077-L1090) waits for QGA. The pool then marks the VM hot. Prove on a dedicated guest that the service can safely consume a configuration after initialization and any required reboot. The [delivery code](https://github.com/JeffResc/actions-runner-scaleset-proxmox/blob/7ee9a8716b327da05cb8bcc629a4eea034391078/internal/provisioner/agent.go#L145-L170) writes a temporary file and requests an atomic rename to /opt/actions-runner/jitconfig.env. The fake acknowledges those calls without writing files.
- **Privileges.** The [upstream guest recipe](https://github.com/JeffResc/actions-runner-scaleset-proxmox/blob/7ee9a8716b327da05cb8bcc629a4eea034391078/packer/scripts/provision.sh#L81-L83) grants passwordless sudo. Use a dedicated runner profile. Assume guest compromise and verify containment outside the guest. The simulated firewall checks establish request ordering only.
- **Ownership.** [Startup discovery](https://github.com/JeffResc/actions-runner-scaleset-proxmox/blob/7ee9a8716b327da05cb8bcc629a4eea034391078/internal/provisioner/provisioner.go#L1141-L1154) recognizes a marker and owner tag together or a matching name prefix and VMID range. Reserve the namespace and enforce pool-scoped rights. Require negative tests for foreign resources before enabling cleanup.
- **Late events.** [Job completion](https://github.com/JeffResc/actions-runner-scaleset-proxmox/blob/7ee9a8716b327da05cb8bcc629a4eea034391078/internal/scaler/scaler.go#L345-L359) resolves a VMID from a runner name. Re-run the stale completion case against any proposed fix and verify that the current assignment survives. The fake uses a ten-minute reuse cooldown.

## Simulation record

On Linux amd64 with Go 1.26.8, repeated builds from the pinned source produced SHA-256 `37ee23256da769e0cb67899ce05e6a4aa9736024d9371fa873f1a5a1e1840726`. This is a local build fingerprint, not an upstream attestation.

The listener sees one assigned job. The controller requests a linked clone, updates its configuration, adds the security group and enables the firewall before first start. It probes the guest agent, requests one just-in-time (JIT) configuration and tries to write it. Successful delivery proceeds through guest exec and status polling. The fake then models registration and job start. Cleanup requests shutdown and VM deletion and removes the registration.

| Scenario | Required evidence |
| --- | --- |
| Completion | One worker enters Running. Completion removes that exact VM and registration. |
| Cancellation | A terminal canceled result after start produces the same cleanup. This does not exercise cancellation before assignment. |
| Failed delivery | The first worker rejects file writes and never reaches guest exec. While demand remains, a new worker and JIT ID serve the retry. Both VMIDs and registrations disappear. |

The recorder checks the clone mode, destination path and synthetic runner ID and name on each write. It validates the rename arguments and checks write, rename and status polling order before simulating online registration. The fake stores an offline registration on each worker’s first write attempt so a failed delivery leaves a record that the controller must remove. The first VM is checked by ID even if replacement overlaps cleanup. Each test starts with a new fake and checks that only the base template remains. A simulated guest cannot establish real JIT consumption, disk cleanup or the absence of data across jobs.

A separate run with one hot standby and a concurrency limit of one requested another clone before the first VM was deleted. The repeatable scenarios use zero hot and warm standbys and one profile. In the failed-write run with zero standbys, the replacement clone request landed between shutdown and deletion of VM 10000. VM 10001 started after the deletion request. Measure peak allocations and enforce a separate resource bound before a limited pilot. A change to the fake server's statistics alone does not update the listener until a message carries the new values.

On 2026-12-24 all four selected upstream scenarios and all three local scenarios passed. The failed-write scenario retired VM 10000 and registration 100001, then completed on VM 10001 with registration 100002. These identifiers belong to the test fixtures. The failure scenario deliberately produces a delivery error in the log.


For additional coverage, these 11 upstream tests also passed on the pinned checkout. They exercise firewall denial, readiness failures, registration cleanup, orphan detection and out-of-order or duplicate messages. Run from a clean pinned checkout with the module cache populated and no live credentials.

```sh
GOPROXY=off GOWORK=off GOTOOLCHAIN=local go test -mod=readonly -count=1 -v \
  -run 'Test(Destroy_OnRunnerOrphaned|Destroy_ProvFailure|Clone_FirewallFailure|Start_FirewallFailure|WaitReady_|ListOwnedVMs_StillWarns|HandleDesiredRunnerCount_PartialProvisionFailure|HandleJobCompleted_DuplicateDelivery|HandleJobCompleted_BeforeJobStarted)' \
  ./internal/pool ./internal/provisioner ./internal/scaler
```

## CodeQL coverage

GitHub default setup scans Python and Actions. The [Go check](../.github/workflows/codeql-go.yml)
uses a GitHub-hosted runner to compile the tagged test binary without running it.
It shares the upstream revision and file mapping with `run.py`. When adding Go
overlays, include them in `OVERLAY` so the check also verifies their contents
in the CodeQL source archive.

The check fails on findings anywhere in the analyzed build, including upstream code.
Download the `codeql-go` SARIF artifact from the Actions run within 14 days.
Map paths under `controller/` back to local files using `OVERLAY`.
[GitHub blocks separate CodeQL uploads while default setup is enabled](https://docs.github.com/en/code-security/reference/code-scanning/sarif-files/troubleshoot-sarif-uploads/default-setup-enabled),
so Go results appear in this check and artifact only.
