# Proxmox Actions Runner

Proposed architecture for single-job GitHub Actions runners on Proxmox VE. Start with Linux, then qualify Windows and eligible macOS hosts independently. A ready VM should accept a job without installing its OS or applying package updates.

**Status** — design review. No controller, runner or deployment workflow is installed by this repository.

- [Linux guest contract](docs/linux-guest.md) defines the image requirements and a credential-free bootstrap test.
- [Runner architecture](docs/architecture.md) covers scheduling, guest integration, trust boundaries and failure handling.
- [Implementation plan](docs/workplan.md) tracks the first upstream pilot and the acceptance criteria for each platform.
- [CI artifact register](docs/artifacts.md) tracks temporary access, infrastructure and closeout decisions.
- [Proxmox Image Factory](https://github.com/rritterson-labs/proxmox-image-factory) defines the complementary image and release contract.

Use GitHub-hosted runners for public contributions. Keep site-specific configuration and deployment credentials in the operator's private environment.
