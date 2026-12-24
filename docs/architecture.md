# Disposable runner architecture

Status — proposal based on source review. Validate all platform assumptions with disposable guests before deployment.

## Guest evidence and runner readiness

The [image factory](https://github.com/rritterson-labs/proxmox-image-factory) demonstrated NoCloud provisioning on two linked Ubuntu Codex clones. Both rebooted automatically and had distinct machine IDs and Ed25519 SSH host fingerprints. This establishes a reference for guest initialization only. Keep interactive developer images out of the runner pool.

For the first dedicated Linux guest, verify that cloud-init and any required reboot have finished, the watcher can accept a single configuration and no prior registration exists. Confirm clock synchronization before issuing short-lived credentials. If a private time policy applies, verify its time zone and selected source from inside the guest. Keep site values outside public images. Test isolation and cleanup independently before admitting work.

## Control and ownership

Adopt [actions-runner-scaleset-proxmox at 986c0de](https://github.com/JeffResc/actions-runner-scaleset-proxmox/tree/986c0deb9a412f7856656a0756461dcd8cff939f) for the first Linux pilot. Its demand listener, pools, JIT registration and reconciliation already cover the common lifecycle. Keep the upstream Linux path unchanged as a regression baseline.

| Component | Owns | Boundary |
| --- | --- | --- |
| [Image factory](https://github.com/rritterson-labs/proxmox-image-factory) | Versioned guest images, manifests and provenance | No cluster access. Use a dedicated runner profile without developer sessions or keys. |
| Private deployment workflow | Verify approved releases, import to shared VM storage, test clones and promote a generation | Dedicated private management runner. Keep this independent so a broken worker fleet cannot block recovery. |
| Controller | Long-poll GitHub, maintain capacity, deliver one registration per guest, reconcile and destroy owned guests | Start with one service instance per OS. Isolate state, VMID ranges, scale set names, credentials, metrics and limits. |
| Guest bootstrap | Report readiness, consume a single JIT configuration and start a restricted worker | No GitHub App key, infrastructure token, directory membership or reusable credential. |

Use a GitHub App limited to approved repositories and the management permissions required by the selected scale set mode. Restrict access on GitHub and in the controller. Labels route jobs and cannot authorize them. Keep public and untrusted fork jobs on GitHub-hosted infrastructure. Never execute untrusted checkout code in privileged deployment workflows. Use read-only job tokens and disable persisted checkout credentials. [GitHub secure-use guidance](https://docs.github.com/en/actions/reference/security/secure-use).

Run the controller outside hypervisors and job networks. Use TLS-verified Proxmox endpoints and a privilege-separated service token. Allow clone access on approved templates and lifecycle rights only on managed workers. Verify QGA, storage and network rights separately. No hypervisor SSH or host-installed worker service. Review the upstream token scope before admitting production workloads.

## From demand to destruction

1. Resolve an approved image digest to a tested template and eligible owner node. Check quorum, storage health, capacity and generation compatibility before cloning. Reserve room for failures and cap total workers across pools.
2. Keep a bounded number of stopped clones (warm) and booted, unregistered guests (hot). Begin with one hot Linux guest. Prefer linked clones after storage tests. Disable snapshot recycling initially.
3. Apply isolation before first network access. Deny management, storage, peer and unrelated internal traffic in IPv4 and IPv6. Permit required GitHub, dependency, DNS and time services. Verify same-bridge isolation. Proxmox does not copy every firewall rule when cloning. Inspect [NIC and firewall handling](https://github.com/JeffResc/actions-runner-scaleset-proxmox/blob/986c0deb9a412f7856656a0756461dcd8cff939f/internal/provisioner/provisioner.go#L585-L602) and test the effective policy.
4. Mark ready only after bootstrap and first-boot initialization finish. Record the lease, mint the JIT configuration on demand and deliver it once. Keep secrets out of logs and VM metadata. Replenish standby capacity in the background.
5. On completion, cancellation, timeout or failed injection, remove stale registrations and destroy the VM and owned temporary disks. Persist VMID, node, generation, registration ID, task ID and expiry. If delivery is uncertain, quarantine and destroy the guest after reconciliation. Never assign it a second job.

## Platform-specific work

**Linux.** Start with QEMU guest agent (QGA) and the upstream systemd watcher. [Injection and recovery](https://github.com/JeffResc/actions-runner-scaleset-proxmox/blob/986c0deb9a412f7856656a0756461dcd8cff939f/internal/provisioner/agent.go#L142-L251) use a temporary file, guest-side mv and a fixed /opt/actions-runner/jitconfig.env path. The [pool](https://github.com/JeffResc/actions-runner-scaleset-proxmox/blob/986c0deb9a412f7856656a0756461dcd8cff939f/internal/pool/manager.go#L2497-L2516) marks a VM hot after WaitReady. Measure whether the bootstrap service is ready when QGA responds.

**Windows.** Maintain a licensed, pre-generalization master with VirtIO, QGA, PowerShell and the runner. Patch the master and generalize a separate candidate. Wait for specialization and service readiness without interactive login. Try the QGA file and execution calls first. Provide a native service, ACL-restricted staging directory and atomic rename. Use the same location for recovery and injection. Test paths, quoting, interrupted writes, restarts and pending reboots.

**macOS.** Use the [hardened headless Tahoe profile](https://github.com/rritterson/osx-proxmox-next/blob/b5509bf9334fdc8ed3e3724932fd1477fd69dd24/security/INSTALL.md) only after hardware and license eligibility are established under the [applicable terms](https://www.apple.com/legal/sla/docs/macOSTahoe.pdf). Standard terms require an eligible Apple-branded host already running macOS for the virtualization grant. Keep hosted checks available until authorized deployment is possible. Keep installers and derived Apple images private.

The [planner](https://github.com/rritterson/osx-proxmox-next/blob/b5509bf9334fdc8ed3e3724932fd1477fd69dd24/src/osx_proxmox_next/planner.py#L150-L179) disables QGA and starts disconnected with filtering enabled. Preserve those choices. Verify filtering before enabling connectivity. Prototype a launchd bootstrap using a one-time per-VM credential and an authenticated, isolated broker with short expiry, replay rejection and revocation. No shared token in the template. Block rollout until authenticated enrollment, recovery and cleanup work without QGA. Retain virtio0 and omit the upstream scsi0 resize override. The [clone helper](https://github.com/rritterson/osx-proxmox-next/blob/b5509bf9334fdc8ed3e3724932fd1477fd69dd24/src/osx_proxmox_next/planner.py#L675-L750) requests a full clone. Test independent EFI state, disk ownership and machine identities before allowing concurrent clones.

Keep changes behind a small guest interface for readiness, atomic delivery and recovery inspection. Add post-clone preparation only where needed. Never replace the scheduler just to accommodate a different guest service.

## Availability and updates

Shared RBD does not make a template owner interchangeable. The [audited provisioner](https://github.com/JeffResc/actions-runner-scaleset-proxmox/blob/986c0deb9a412f7856656a0756461dcd8cff939f/internal/provisioner/provisioner.go#L554-L571) assigns linked clones to the template node. A different API endpoint alone cannot fix owner loss. Qualify independent templates on two nodes per generation. Start with controlled failover to the second template after fencing the old writer and reconciling registrations, outstanding tasks and owned VMs. Test template selection and restart before claiming automatic failover. Never run two unsynchronized controllers for the same scale set.

Refresh images away from the job queue. Track OS advisories, runner versions and bootstrap compatibility separately. For an approved digest, test one canary per platform with real jobs before promoting. Drain old standbys, finish running jobs and retain previous templates while dependencies exist. Roll back by selecting the previous safe digest. Quarantine revoked generations even if that reduces capacity. Report queue-to-start latency, boot failures, standby counts, image age and orphaned VM age.
