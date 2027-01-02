# Runner implementation plan

Temporary plan. Replace each item with links to the corresponding implementation, tests and operator documentation. Retire this file and its README link once those records cover the remaining decisions.

- [ ] **Isolated pool qualification.** After approval, verify allowed operations and denied access outside a disposable private pool. Check [guest readiness](architecture.md#guest-evidence-and-runner-readiness) before registering a worker. Keep all public CI on GitHub-hosted runners.
- [ ] **Linux pilot.** Import an approved runner image, verify private networking and run one real JIT job. Exercise cancellations, duplicate notifications, delayed startup, lost controller connectivity and cleanup. Require unique disks and no cross-job marker, live registration or unaccounted VM after cleanup.
- [ ] **Template and node recovery.** Test a failed canary, rollback, owner loss, controller restart, API timeout after successful clone and blocked cleanup with dependent clones. Confirm no duplicate jobs, no adoption of unrelated VMIDs and no promotion on unhealthy storage.
- [ ] **Windows adapter.** Prove unattended first boot, atomic handoff and recovery via native service. Test PowerShell script parsing and a mocked integration suite without directory credentials.
- [ ] **ARM64 feasibility.** Follow the [three-project review](https://github.com/rritterson-labs/osx-arm-proxmox-virtualization/blob/e168ed7e6354fee03626240e5fd506b0185aa2e8/docs/arm64-source-review.md) and [PiMox plan](https://github.com/rritterson-labs/osx-arm-proxmox-virtualization/blob/e168ed7e6354fee03626240e5fd506b0185aa2e8/docs/roadmap.md). Review the [hosted qualification results](https://github.com/rritterson-labs/osx-arm-proxmox-virtualization/pull/1). Require separate evidence for execution on hardware.
- [ ] **macOS feasibility.** Establish deployment eligibility first. Qualify the hardened builder, isolated enrollment, CLI tools, reboot, clone identities and replay protection. If unresolved, keep hosted checks and document the gap.
- [ ] **Rollout.** Compare results against hosted jobs for at least 20 lifecycle trials per platform including failure cases. Measure cold, warm and hot latency separately. Treat a 15-second hot-start target as a hypothesis. Switch required checks only after parity and a tested hosted fallback.
- [ ] **Upstream review.** Propose weekly change detection and separate review PRs for the autoscaler and the hardened macOS fork. Review original macOS upstream changes in the hardened fork first. Never auto-merge or auto-deploy. Re-run readiness, isolation, signature, cleanup and rollback tests. Remove local changes when upstream covers them.
- [ ] **[CI project closeout](https://github.com/rritterson-labs/proxmox-actions-runner/milestone/1).** At completion or early termination, retire temporary ARM research resources and decide the disposition of every Linux pilot asset in the [artifact register](artifacts.md). Close [issue #10](https://github.com/rritterson-labs/proxmox-actions-runner/issues/10) after verification and operator sign-off.

Prefer pinned upstream releases. If modifications require subtrees, keep one per project and record source SHA, tree digest, license and local diff. Verify the macOS installer against a separate checkout of its approved commit because its [installer](https://github.com/rritterson/osx-proxmox-next/blob/b5509bf9334fdc8ed3e3724932fd1477fd69dd24/install.sh) verifies Git HEAD and archives the tree. A parent repository commit does not identify the original release.

## Linux pilot baseline and timeout tuning

Use the agreed [controller pilot design](https://github.com/rritterson-labs/actions-runner-scaleset-proxmox/blob/a27d46535bc506103a5fa2b707f6e94a50b48e5d/docs/linux-readiness.md) with one persistent controller, one disposable linked clone on local thin storage, no standbys and no recycling. Use dedicated writable snippet storage. Verify the Proxmox authorization boundary independently of the VMID range before live assignments.

During inert qualification and the subsequent single-job pilot, record elapsed times and timeout failures for clone creation, startup through any reboot, readiness rechecks, registration, shutdown and confirmed deletion. Start with the controller's 90-second startup deadline and 30-second deadline per recheck. Record polling intervals separately.

Investigate each timeout before adjusting it. When healthy runs need more time, record the old and new values and the measurements behind the change. Repeat the affected normal and failure cases to verify that stalled workers still retire, credentials are never replayed and replacement waits for confirmed deletion.

## Qualification evidence

The [original qualification](../qualification/README.md) preserves upstream v0.1.5 and its blocking behaviors. The [fork at c457823](https://github.com/rritterson-labs/actions-runner-scaleset-proxmox/commit/c457823c0af6e3413a4aff2ed905e69d8c161033) passed [post-merge CI](https://github.com/rritterson-labs/actions-runner-scaleset-proxmox/actions/runs/51657349274) including ownership, stale completion and one-worker allocation through delayed deletion with spare RAM. Keep the original characterization tests separate.

Use the [Linux guest requirements and inert proof](linux-guest.md) for the dedicated image and controller integration. Live guest readiness and isolation remain unqualified.
