#!/usr/bin/env python3
"""Qualify the pinned Linux controller with temporary, loopback-only fakes."""
from pathlib import Path
import os
import shutil
import subprocess
import sys
import tempfile

REVISION = "7ee9a8716b327da05cb8bcc629a4eea034391078"
HERE = Path(__file__).resolve().parent
STOCK = ("StandaloneJobLifecycle|JITInjectPersistentFailureDestroysVM|"
         "FirewallAppliedToEveryClone|SingleVMStateTransitionSequence")


OVERLAY = {
    "fakegithub/events.go": "internal/testutil/fakegithub/qualification.go",
    "lifecycle_test.go": "test/e2e/qualification_test.go",
    "recovery_test.go": "test/e2e/recovery_test.go",
}


def install_tests(src):
    for source, target in OVERLAY.items():
        shutil.copyfile(HERE / source, src / target)


def main():
    if len(sys.argv) != 2:
        sys.exit("Usage: python3 qualification/run.py PATH_TO_UPSTREAM_CHECKOUT")
    repo = Path(sys.argv[1]).resolve()
    with tempfile.TemporaryDirectory(prefix="linux-qualification-") as temp:
        root = Path(temp)
        src = root / "src"
        src.mkdir()
        archive = root / "source.tar"
        subprocess.run(["git", "--no-replace-objects", "-C", repo, "archive",
                        "--output", archive, REVISION], check=True)
        subprocess.run(["tar", "-xf", archive, "-C", src], check=True)
        env = {"PATH": os.environ["PATH"], "HOME": temp, "GOTOOLCHAIN": "local",
               "GOPROXY": "off", "GOENV": "off", "GOWORK": "off"}
        for key in ("GOCACHE", "GOMODCACHE", "GOMAXPROCS"):
            if key in os.environ:
                env[key] = os.environ[key]
            elif key != "GOMAXPROCS":
                env[key] = subprocess.check_output(["go", "env", key], text=True).strip()

        def go(*args):
            subprocess.run(["go", *args], cwd=src, env=env, check=True)

        print("Upstream", REVISION, flush=True)
        go("version")
        go("mod", "verify")
        go("build", "-mod=readonly", "-trimpath", "-buildvcs=false",
           "-o", root / "controller", "./cmd/scaleset")
        subprocess.run(["sha256sum", "controller"], cwd=root, check=True)
        tests = ["test", "-mod=readonly", "-count=1", "-tags=e2e", "-timeout=5m"]
        go(*tests, "-run", f"^TestE2E_({STOCK})$", "./test/e2e")
        install_tests(src)
        go(*tests, "-run", "^Test(LinuxQualification|Qualification.*|MintBinding|CloneMode)$",
           "-v", "./test/e2e")
        print("Simulation complete. Live pilot BLOCKED on v0.1.5: ownership collisions "
              "and stale completion reproduced. See qualification/README.md.")


if __name__ == "__main__":
    main()
