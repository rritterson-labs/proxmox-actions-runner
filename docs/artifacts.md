# CI artifact register

Keep this running list current through [project closeout](https://github.com/rritterson-labs/proxmox-actions-runner/issues/10). Add a row when proposing a resource. Update it in the same change that introduces, replaces or retires it. Keep completed rows for audit. Split a row when individual items have different outcomes.

The CI operator owns open entries unless another owner accepts them. **Planned** means creation is unconfirmed. **Recorded** means prior project evidence exists and current state still needs checking. **Check** means inventory for possible leftovers. No row authorizes removal.

Use the ID below in the private inventory for each instance. Record its exact locator, owner, dependencies, last check in UTC, decision, evidence and next review date. Never publish infrastructure identifiers, keys, tokens, media or raw logs.

## ARM research

Remove temporary access when research ends, even if the wider rollout continues. Reconcile the remaining entries again at project closeout.

| ID | Artifact | Evidence | Required action |
|---|---|---|---|
| A1 | Dedicated API user and separated token, including local secret copies | Planned | Revoke the token, remove copies and retire the dedicated user after ACL cleanup. |
| A2 | VM and optional storage roles, user and token ACLs, grant record | Planned | Remove project bindings and roles before releasing the VM identifier. Verify unrelated grants are unchanged. |
| A3 | Host login, KVM membership, sudo rules, authorized key, private group, home and work directory | Planned | End sessions, preserve approved results, unmount work storage and remove the account and managed files. |
| A4 | SSH client key pair, copied installers and local setup records | Planned | Remove dedicated keys and staged copies after verification. Keep reviewed source where needed for audit. |
| A5 | VM reservation, experimental guests, EFI volumes, overlays and serial sockets | Planned | Verify generation and dependencies. Release an untouched reservation separately. Inspect any modified guest manually before retirement. |
| A6 | Build scratch, staged media, private images, traces and reports | Check | Remove temporary copies. Retain only permitted evidence under an agreed retention period. |
| A7 | Host maintenance state and temporary storage configuration | Planned | Have the infrastructure owner confirm the intended final state before returning capacity. |

## Linux pilot

Decide each item's future with its owner. Preserve resources needed by later stages until a replacement is accepted.

| ID | Artifact | Evidence | Decision needed |
|---|---|---|---|
| L1 | Controller VM, service, configuration, installation bundles and boot media | Recorded | Retire or transfer to a supported controller deployment. Review secrets separately. |
| L2 | Runner template, import image, build artifacts and dependent clones | Recorded | Keep a qualified rollback version or retire after checking clone dependencies. |
| L3 | Disposable workers, private volumes, registrations, pending tasks and per-instance seeds | Check | Reconcile each generation. Clear confirmed leftovers and never reuse retired seed data. |
| L4 | Deployment, audit and runtime identities, API grants, pools and custom roles | Recorded | Separate shared access from pilot grants. Revoke obsolete rights and confirm effective permissions. |
| L5 | Seed share, storage registrations, mounts, SMB accounts and ACLs | Recorded | Check other consumers and detach unused mounts before retiring dedicated identities or storage. |
| L6 | GitHub App, installation, keys, scale set and smoke workflow | Recorded | Drain dispatch and reconcile registrations. Review installation scope, key rotation and workflow retention. |
| L7 | Pilot network exceptions, address allocations and isolation controls | Recorded | Network owner verifies temporary exceptions are gone and documents any permanent controls. |
| L8 | Downloaded archives, staged snippets, helper copies, logs and test evidence | Recorded | Preserve sanitized acceptance records. Review backup retention and remove expired working copies. |

## Completion criteria

1. Drain work. Compare the register with fresh host, storage, identity, network and GitHub inventories. Resolve unknown ownership before deletion.
2. Record each outcome as removed, never created, retained or transferred. Require verification for the first two, an owner and review date for retained assets, and acceptance by the new owner for transfers.
3. Verify revoked access is denied, intended resources remain usable and no orphaned resources or unexplained tasks remain. Record discrepancies privately and keep the milestone open until resolved.
4. Publish a sanitized summary and operator sign-off in the tracking issue. Close the issue and milestone only after verification.
