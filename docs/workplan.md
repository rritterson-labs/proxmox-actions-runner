# Runner implementation plan

Temporary plan. Replace each item with links to the corresponding implementation, tests and operator documentation. Retire this file and its README link once those records cover the remaining decisions.

- [ ] **Qualify upstream.** Record the [reviewed revisions](architecture.md) and licenses. Run the unmodified Linux controller against simulated APIs without live credentials. Record the requested operations for one job from demand through readiness, single-use registration and cleanup. Repeat with cancellation and failed delivery. Verify that neither path reuses a worker or leaks a registration.
- [ ] **Isolated pool qualification.** After approval, verify allowed operations and denied access outside a disposable private pool. Check [guest readiness](architecture.md#guest-evidence-and-runner-readiness) before registering a worker. Keep all public CI on GitHub-hosted runners.
- [ ] **Linux pilot.** Import an approved runner image, verify private networking and run one real JIT job. Exercise cancellations, duplicate notifications, delayed startup, lost controller connectivity and cleanup. Require unique disks and no cross-job marker, live registration or unaccounted VM after cleanup.
- [ ] **Template and node recovery.** Test a failed canary, rollback, owner loss, controller restart, API timeout after successful clone and blocked cleanup with dependent clones. Confirm no duplicate jobs, no adoption of unrelated VMIDs and no promotion on unhealthy storage.
- [ ] **Windows adapter.** Prove unattended first boot, atomic handoff and recovery via native service. Test PowerShell script parsing and a mocked integration suite without directory credentials.
- [ ] **macOS feasibility.** Establish deployment eligibility first. Qualify the hardened builder, isolated enrollment, CLI tools, reboot, clone identities and replay protection. If unresolved, keep hosted checks and document the gap.
- [ ] **Rollout.** Compare results against hosted jobs for at least 20 lifecycle trials per platform including failure cases. Measure cold, warm and hot latency separately. Treat a 15-second hot-start target as a hypothesis. Switch required checks only after parity and a tested hosted fallback.
- [ ] **Upstream review.** Propose weekly change detection and separate review PRs for the autoscaler and the hardened macOS fork. Review original macOS upstream changes in the hardened fork first. Never auto-merge or auto-deploy. Re-run readiness, isolation, signature, cleanup and rollback tests. Remove local changes when upstream covers them.

Prefer pinned upstream releases. If modifications require subtrees, keep one per project and record source SHA, tree digest, license and local diff. Verify the macOS installer against a separate checkout of its approved commit because its [installer](https://github.com/rritterson/osx-proxmox-next/blob/b5509bf9334fdc8ed3e3724932fd1477fd69dd24/install.sh) verifies Git HEAD and archives the tree. A parent repository commit does not identify the original release.

## Qualification evidence

The [Linux controller review and repeatable simulation](../qualification/README.md) cover the pinned release. The [ownership and recovery results](../qualification/README.md#ownership-recovery-and-capacity-results) block live deployment. Before the isolated pool trial, verify that conflicting ownership and stale completion cannot retire another worker. Prove the allocation ceiling while a deletion is pending even on a node with spare memory. Live guest readiness and ACL enforcement still need separate checks.
