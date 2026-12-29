# ARM64 development plan for a PiMox execution target

**First deliverable:** a GitHub-hosted ARM64 firmware and device qualification job that can distinguish a working emulated guest from an incompatible machine **without Apple software**. Use its results to decide which virtual platform to develop. The [initial source review](arm64-source-review.md) explains the choice of three upstream references.

## Target and non-goals

The desired end state is one disposable, headless ARM64 build worker per job, managed as a VM. Separate three claims when reporting progress.

| Claim | Evidence required |
|---|---|
| A Linux guest can prepare an image file | Reproducible, verified file with known inputs and explicit target type |
| A PiMox host can execute the required VM | Measured guest CPU, firmware, disk and network behavior with the actual hypervisor configuration |
| The guest can run a CI job safely | Eligible OS, independent identity and readiness, bounded enrollment, reproducible toolchain test and complete cleanup |

The first claim does not imply either of the others. A Raspberry Pi booting directly from media would displace its hypervisor. Exclude native host reboots, BMC access and raw device writes. Keep the current Linux rollout and hosted fallback. No cluster access or new service is needed for the first PRs.

## ARM-0 — Freeze inputs and the test contract

**Proposed patch in this repository:** add a qualification/arm64 directory with a revision lock, fixture manifest, schema, result parser and unit tests. Start with generated fixtures and independent code. Keep third-party imports separate and review the applicable license before incorporating any source. Use hosted jobs with read-only permissions, no stored checkout credentials and no deployment access.

Record the upstream commits, compiler, firmware and QEMU versions, machine type and version, accelerator requested and observed, CPU model, vCPU count, memory, firmware mode, GIC version, block and network transports, and test-input digests. Distinguish emulation, native virtualization and an unobserved accelerator. QEMU's [virt board](https://www.qemu.org/docs/master/system/arm/virt.html) is a virtual platform with version-dependent choices.

Adopt the portable Ubuntu build report conventions for profile, run, stage, timing, failure category and checksums. Add a per-boot challenge, reset sequence and explicit evidence source. Limit serial capture and treat it as untrusted data. Emit allowlisted structured fields only. Keep private inventory and raw traces outside public artifacts.

**Pass** when fixture tests reject a stale boot, missing or contradictory events, truncated data, unknown schema, duplicate completion, mismatched image, success followed by panic and zero executed tests. A timeout or a killed process must close the attempt as failed. Test a hung process and bounded cancellation. No hardware inference yet.

## ARM-1 — Build the smallest testable machine

**Proposed patch in this repository:** a freestanding ARM64 inventory payload plus a Python QEMU supervisor. Build a new read-only EFI application that can only report platform facts. Start with a single vCPU, private firmware variables, read-only fixture media, serial output, a private monitor socket and no network. Use a versioned QEMU virt machine under TCG on GitHub-hosted Linux. Pin the toolchain and firmware sources and verify their digests.

1. Read CurrentEL safely before level-specific operations. Report the architected timer frequency, CPU feature capabilities including 16 KiB translation granules, memory descriptors, available ACPI or device tree, interrupt controller and serial device. Treat missing data as unknown. Derive addresses from validated firmware data. Do not transplant physical board addresses.
2. Create matched fixtures varying one capability at a time. Compare EL1 and EL2 exposure, GICv2 and GICv3 and one versus four vCPUs where supported. Use the Pectin CPU tests and Malum interrupt tests as references for bounded serial assertions. Make unsupported combinations explicit in the report.
3. For each loader path requiring EL2, add a separate synthetic, media-free round trip from EL2 to EL1 and back to EL2 through an expected exception. Verify response, resumed execution and timeout handling. Record unsupported if EL2 is absent and fail if the transition hangs or the return state is wrong. A firmware register reading or ordinary Linux boot cannot establish this capability.
4. Add a second payload or tiny Linux guest to test interrupts, timer progression, secondary CPU startup, shutdown and reboot. The host supervisor must observe a guest-initiated reset and a second challenge response. Never treat a prompt, a screenshot or EFI success alone as a completed boot.

**Pass** when the hosted baseline repeats three cold starts and one reboot with distinct boot evidence, a missing feature produces an attributable incompatibility, and a deliberately stalled fixture is reaped with no residual emulator. The result qualifies only the hosted emulator. The real target must be measured later.

## ARM-2 — Develop the virtual disk and machine description together

**Proposed patches in the image factory and qualification suite:** add a typed target description and file-only artifact writer. Reuse reporting infrastructure independently of the Ubuntu amd64 profile. The first inputs are synthetic GPT partitions and a tiny open-source ARM guest. No dependency on a working macOS builder.

- Introduce explicit output types for board media, virtual disk and firmware payload. Validate architecture, boot interface, required exception level, interrupt controller, timer assumptions, device transport and firmware requirements before selecting an artifact. Refuse mismatches with a field-by-field explanation.
- Implement a normalizer for Malum-style final events and a separate adapter for Pectin-style extent plans using synthetic inputs. The public test harness must not invoke physical installers. Enforce fresh regular files under private scratch, bounded aligned extents, unique output paths and verified read-back. No privileged writes. Record logical and allocated bytes, SHA-256, target type and source commit.
- Create read-only base media and disposable overlays. Start with VirtIO block PCI, matching the Malum PCIe experiment. Test a known sector pattern, write to scratch, reboot, check persistence and discard the overlay. Independently verify the base digest. Test a wrong bus, missing disk, overlapping extents and abrupt interruption. Compare emulated NVMe only if a measured guest compatibility gap warrants it.
- For EFI, prove independent persistent variables per VM. For a direct-load experiment, describe the separate input set explicitly. Reject any profile depending on launch options the target cannot expose. Converting raw bytes to QCOW2 does not add a firmware boot path.

**Pass** when two isolated instances created sequentially from the same fixture retain their own state across reboot, share no writable state and leave the original image unchanged. Record image preparation and boot as independent results.

## ARM-3 — Compare PiMox with the hosted baseline

**Private step, deferred until the operator authorizes host testing.** Review actual board model, RAM and recovery margin, host kernel, KVM support, PVE/QEMU build, available virtual machine types, firmware, storage and console transport. Use only an approved disposable VM. Do not change a host kernel or replace its hypervisor for this discovery.

Run the same ARM-1 inventory and ARM-2 disk proof inside a top-level PiMox-managed VM. Capture the effective runtime configuration and acceleration from the host independently of guest claims. A QEMU process inside a Linux VM tests a different topology. Compare results field by field.

| Observation | Next development decision |
|---|---|
| KVM passes the required privilege round trip, devices and guest reboot tests | Freeze a versioned PiMox machine profile. Repeat the open guest tests on that profile |
| Guest only sees EL1 | Mark current EL2-dependent loaders incompatible. Keep the ordinary Linux builder path. Benchmark a separately labeled TCG experiment if supported. Scope an EL1-compatible payload only if it can function without privileged traps. Otherwise move execution to an eligible compatible host |
| Firmware describes different devices | Extend the inventory parser and target validator, then implement a separate virtual-board backend for the observed interface. Test a minimal device at a time |
| Storage works but guest network support is unknown | Develop a VirtIO network test against an isolated fixture endpoint before selecting a guest driver. Do not enable production networking or rely on passthrough |
| Software emulation works but is too slow | Keep it for regression tests. Compare cold boot, rebuild time, peak memory and a fixed compile workload with the hosted baseline before proposing it for CI |
| Host resources or authorization are insufficient | Keep testing in hosted CI. Record the missing capability and leave the host unchanged |

**Pass** requires a documented supported configuration, repeated boots, measured execution mode, reliable disposal and a workload budget agreed before performance tests. Review any change to guest privilege exposure separately. Require the same network isolation evidence as other untrusted workers before enabling external connectivity.

## ARM-4 — Select an eligible OS path and prove a headless workload

Check the exact [Apple software agreement](https://www.apple.com/legal/sla/) and deployment eligibility before acquiring or using Apple inputs. The existing Tahoe reference does not establish permission for another release or Pi hardware. If eligibility is unresolved, stop Apple-specific execution and retain hosted macOS jobs. Keep open fixtures useful regardless of that decision.

For an eligible target, start with a pinned, reviewed file producer. Prefer Malum for a Linux preparation experiment. Consider a Pectin Mac-side producer only if its verified runtime or extent layout solves a measured problem. Use the Ampere design for board inventory comparison. Require a separate compatibility result for each OS build. Do not mix board-specific binaries between projects.

1. Prove a serial-observable boot, independent root volume, reboot, working storage, isolated networking and time. Defer GPU, desktop, audio, Wi-Fi and performance tuning unless required by a measured workload.
2. Add a launchd readiness reporter and an external observer. Bind identity to the allocation, image generation and fresh boot. Do not assume QGA. First deliver only an inert payload. Demonstrate expired, duplicate and stale messages fail closed after restart. Keep any real broker or service credentials out of the image.
3. Begin with independent full clones and separate EFI state. Verify toolchain versions, run a small Swift build and tests, reboot and check reproducibility. Reject cross-clone markers, retained credentials and leftover disks. Confirm an actual job can be cleaned up on success, timeout and controller loss before considering a live pilot.

When macOS image iteration begins, first prove the separate autonomous repair loop on a disposable Ubuntu fixture. Preserve independent acceptance tests and bounded retries. This plan does not enable autonomous actions. A live registration, runner rollout or release still needs its own approval and the [existing rollout trials](workplan.md).

## Recommended first pull request after this review

Implement ARM-0 and the single-vCPU ARM-1 baseline only. Deliver a fixture parser, inventory-only payload, hosted no-network boot job, timeout and stale-result tests, and a downloadable sanitized machine report. Report which virtual hardware the payload actually observed. Trigger a firmware restart through the QEMU Machine Protocol (QMP) and require a fresh challenge response. Reserve guest-initiated reboot and exception-level transition tests for the next ARM-1 patch. Defer a fork, an installer port and any live deployment until those measurements justify them.
