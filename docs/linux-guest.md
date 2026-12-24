# Linux worker image and bootstrap contract

The first target is a disposable Ubuntu Server 26.04 amd64 guest for one job. This is the interface between the image factory and the controller. The included probe cannot register a runner. Keep real assignments disabled until the acceptance checks below pass.

## Source review

Compared [upstream 767f608](https://github.com/JeffResc/actions-runner-scaleset-proxmox/tree/767f608bb2e08e1ed11ffd0a562f78175bb343ec/packer) with [the reviewed fork c457823](https://github.com/rritterson-labs/actions-runner-scaleset-proxmox/tree/c457823c0af6e3413a4aff2ed905e69d8c161033). Their Packer guest files are identical.

| Implementation | Consequence for this image |
| --- | --- |
| [Provisioning](https://github.com/JeffResc/actions-runner-scaleset-proxmox/blob/767f608/packer/scripts/provision.sh) upgrades at build, downloads the runner tarball without a digest check, executes its dependency installer, gives the runner passwordless sudo and ownership of the installation tree, then defers SSH masking to first boot. | Pin and verify the archive before extraction. Install reviewed dependencies at build. Separate the root-owned delivery directory from the working tree. Disable interactive access before networking. |
| [Path unit](https://github.com/JeffResc/actions-runner-scaleset-proxmox/blob/767f608/packer/files/gh-runner.path) watches for the final file. [Service](https://github.com/JeffResc/actions-runner-scaleset-proxmox/blob/767f608/packer/files/gh-runner.service) reads an environment file, launches run.sh as runner and requests poweroff on exit. | Keep the atomic handoff. A file can survive reboot and a path trigger can recur. Neither Restart=no nor poweroff proves single use. |
| [WaitReady](https://github.com/rritterson-labs/actions-runner-scaleset-proxmox/blob/c457823/internal/provisioner/provisioner.go#L1082) waits for QEMU guest agent (QGA). [The pool](https://github.com/rritterson-labs/actions-runner-scaleset-proxmox/blob/c457823/internal/pool/manager.go#L2536) uses that result for boot readiness. | QGA can answer during initialization. Require a second check before admission and again before issuing credentials, including restart and adoption paths. |
| [Delivery](https://github.com/rritterson-labs/actions-runner-scaleset-proxmox/blob/c457823/internal/provisioner/agent.go#L115) checks ownership, writes a temporary file through QGA and waits for guest mv. ReadJITConfig exists but has no production caller in this revision. | Rename completion proves delivery only. A lost response, interrupted write or missing file after consumption cannot authorize reuse. |

### Controller integration blockers

- [Adoption](https://github.com/rritterson-labs/actions-runner-scaleset-proxmox/blob/c457823/internal/pool/manager.go#L1334) can mark a running guest hot when no registration is found. Require fresh lease evidence before recovery. With no reliable assignment history, retire a positively owned idle guest and reconcile any active job before cleanup.
- [The scaler](https://github.com/rritterson-labs/actions-runner-scaleset-proxmox/blob/c457823/internal/scaler/scaler.go#L646) can repeat injection after a transient acknowledgment error. The [HTTP transport](https://github.com/rritterson-labs/actions-runner-scaleset-proxmox/blob/c457823/internal/provisioner/provisioner.go#L361) can also retry requests. Prevent replay of mutating requests at both layers. Test a successful rename followed by a lost reply. Require exactly one write and one rename, no second mint, registration cleanup and guest retirement.
- [Command polling](https://github.com/rritterson-labs/actions-runner-scaleset-proxmox/blob/c457823/internal/provisioner/agent.go#L200) defaults an absent exit code to zero. Require a positive PID and an explicit normal exit with code zero. Exercise missing status, signal termination and timeout as ambiguous outcomes.

## Build requirements

- Build a separate signed-input profile using q35, OVMF with a fresh variable disk, VirtIO SCSI, an expandable 32 GiB disk, NoCloud and QGA. Keep the base powered off and test disposable overlays. Record input digest, profile revision, kernel, runner version, archive SHA-256 and output digest. Check runner dependencies and version offline. Refresh the generation through reviewed rebuilds.
- Install the runner separately from the inbox. Use a locked, unprivileged account without sudo, privileged groups, container socket access or SSH keys. Give it only the writable home, state and work paths it needs. Keep bootstrap code, units and their parent directories root-owned. Disable SSH service and socket in the image. Apply no default build password or developer profile.
- Seal with empty machine identity, cleaned cloud-init state, fresh host identity on clone and no prior registration, staging files, claim, workspaces, caches, logs or secrets. Never inject application keys, infrastructure tokens or reusable credentials. Use private network and time settings only through approved deployment inputs.

## From boot to disposal

1. Start with one scale set, one homogeneous profile, one active controller, concurrency and allocation limits of one, zero standbys and recycling disabled. Apply pool, disk and network restrictions before connecting the NIC. Plan for a compromised guest.
2. Allow QGA to respond early for diagnostics. Keep the guest unassignable until the expected NoCloud instance reports clean completion, final network and DNS checks pass, the clock is synchronized, and all required reboots have completed. Record a pending reboot across boots and require a changed kernel boot ID before clearing it. A missing volatile reboot flag alone proves nothing. Bound the entire wait, including reboots, by the configured startup deadline.
3. Start the watcher with a clean inbox. Require a healthy watcher, working runner binary, expected image generation and absence of registration, claim, stale work and pending input. Expose a root-owned, nonsecret status through a fixed QGA command. Return the protocol version, instance ID, boot ID, generation and state. Recompute volatile checks on each request. Compare with the expected lease and current boot before minting. Missing, stale, malformed, mismatched or timed-out reports fail closed. A guest report cannot attest to isolation.
4. Reserve the assignment externally before delivery. Use a root-only 0700 inbox at `/opt/actions-runner`. Write one ASCII line `JIT_CONFIG='<base64>'` followed by LF to `jitconfig.env.tmp`, then rename to `jitconfig.env` within that directory. Verify the real QGA creation mode and enforce 0600 before publication. The current fork requests mv without chmod. This compatibility check is outstanding. Reject links, unexpected owners, extra lines, empty or invalid JSON objects and envelopes over 60 KiB. Never source shell input or log payloads.
5. Before starting work, revoke readiness and durably claim the guest once. Bind the claim to the boot and assignment. Delete staged credentials after reading. Pass the payload to one restricted runner process without shell evaluation or reusable environment files. Check process, diagnostic and journal exposure during qualification. Preserve spent state across service restarts and reboots. After any ambiguous delivery, loss of controller state or unexpected reboot, retire the guest. Never infer freshness from an empty inbox.
6. On exit, failure, timeout or cancellation, stop the watcher, request shutdown and reconcile the registration externally. Confirm deletion of owned disks and VM before releasing the allocation. Keep conflicting ownership quarantined for operator review. Guest shutdown cannot substitute for external cleanup.

## Proposed readiness interface v1

Use QGA guest-exec with the fixed argument vector `["/usr/local/libexec/runner-ready", "--json"]`. The image owns this executable. It accepts no guest paths or payloads. A successful probe must return a single complete UTF-8 JSON object on stdout, at most 4 KiB. Reject duplicate keys, extra output, truncation and unknown versions. No free-form diagnostic text in status.

```json
{"version":1,"state":"ready","instance_id":"iid-example","boot_id":"06c57cfb-38fc-4500-a180-d15853bfc3b8","generation":"ubuntu-amd64-example"}
```

Bind the expected NoCloud instance ID to each new VM before power-on. The generation is a build identifier mapped to a promoted digest outside the image. Bind the kernel boot UUID on the first successful ready check. Recheck under the same allocation before mint and handoff. Only `ready` authorizes admission. Poll `starting` within the original deadline. Treat `spent` or `failed` as terminal. Treat identity changes after readiness as a lost lease. Keep the protocol separate from the inert fixture, which makes no QGA calls.

## Reproduce the inert proof

Run `python3 -B -m unittest discover -s qualification/guest -v` at the repository root. The [hosted workflow](../.github/workflows/linux-guest.yml) also uses the [pinned factory](https://github.com/rritterson-labs/proxmox-image-factory/tree/45a545149c7426d096f0104bfa0e1fdb568bb865) in a disposable checkout. It extends the network fixture before its second success marker and boots a signed Ubuntu input through a QEMU overlay with restricted networking. No artifact is published.

The [probe](../qualification/guest/boot.py) runs after the fixture's synthetic upgrade and real reboot. It checks cloud-init and the NoCloud instance ID, models a lease recheck using the current boot ID and a fixture generation, starts the path watcher, simulates both clock states, holds an incomplete write, then atomically delivers a fixed test object. A restricted account must record exactly one invocation. Forced replay must fail. The [model](../qualification/guest/gate.py) deliberately rejects all other payloads. Its claim tests local exclusion only. The probe uses local file operations and a stub worker.

## Remaining acceptance evidence

- **Image and controller integration** — build the dedicated profile with a verified runner, implement the live readiness query and claim persistence, and exercise time loss, stale registration, early QGA, pending reboot and restart during handoff. Verify no registration is minted while blocked. Repeat after controller recovery.
- **Approved isolated pool** — record generation and distinct clone and boot identities, network policy and negative ACL tests. Verify actual clock source and synchronization. Exercise temporary write, permissions, atomic rename and lost acknowledgment through Proxmox QGA using inert data. Require one consumption, no replay, and zero residual workers or disks. Collect redacted evidence only.
- **Separately approved pilot** — issue one genuine just-in-time (JIT) configuration, verify a single job, then test failure and cancellation. Confirm registration removal and no carryover on a fresh clone. Keep public checks hosted.
