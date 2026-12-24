"""Runs inside the isolated two-boot test overlay only."""
import json
from pathlib import Path
from subprocess import check_output, run
import sys
import time

from gate import FIXTURE, INBOX, READY, STATE, eligible, matches_lease


def check(*args):
    run(args, check=True, timeout=30)


def require(condition):
    if not condition:
        raise RuntimeError("guest acceptance failed")


def wait_for(predicate):
    deadline = time.monotonic() + 30
    while not predicate():
        require(time.monotonic() < deadline)
        time.sleep(0.25)


def property_of(unit, key):
    return check_output(["systemctl", "show", unit, "-p", key, "--value"],
                        text=True, timeout=10).strip()


def marker(stage):
    Path("/dev/ttyS0").write_text(f"PROBE-{stage}\n")


if sys.argv[1:] == ["pending"]:
    # Factory runcmd sets this marker before the first boot can complete.
    require(Path("/run/reboot-required").exists())
    require(not READY.exists() and not (STATE / "claimed").exists())
    require(not eligible(INBOX, STATE, cloud=True, clock=True, network=True,
                         watcher=True, reboot=True))
    marker("BLOCKED")
    sys.exit(0)

check("cloud-init", "status")
check("systemctl", "daemon-reload")
check("useradd", "--system", "--user-group", "--shell", "/usr/sbin/nologin", "runner")
check("install", "-d", "-m", "0700", str(INBOX), str(STATE))
check("install", "-d", "-o", "runner", "-m", "0700", "/var/lib/probe-results")
check("systemctl", "start", "probe.path")
check("systemctl", "is-active", "--quiet", "probe.path")
marker("WATCHING")

# The factory network check has just verified DHCP and routing. Restricted
# SLIRP has no NTP upstream. Exercise both time states as explicit inputs.
options = dict(cloud=True, network=True, watcher=True, reboot=False)
require(not Path("/run/reboot-required").exists())
require(not eligible(INBOX, STATE, clock=False, **options))
require(eligible(INBOX, STATE, clock=True, **options))
boot = Path("/proc/sys/kernel/random/boot_id").read_bytes()
expected = dict(instance_id="iid-network-test", boot_id=boot.decode().strip(), generation="test")
instance = check_output(["cloud-init", "query", "instance_id"], text=True, timeout=15).strip()
report = dict(expected, instance_id=instance, version=1, state="ready")
require(matches_lease(json.dumps(report).encode(), expected))
READY.write_bytes(boot)

events = Path("/var/lib/probe-results/events")
tmp = INBOX / "jitconfig.env.tmp"
final = INBOX / "jitconfig.env"
with tmp.open("xb") as f:
    tmp.chmod(0o600)
    f.write(FIXTURE[:8])
    f.flush()
    time.sleep(1)
    require(not events.exists() and not (STATE / "claimed").exists())
    f.write(FIXTURE[8:])
marker("STAGED")
tmp.rename(final)
wait_for(lambda: events.exists() and events.stat().st_size)
require(not READY.exists() and not final.exists())
require((STATE / "claimed").is_dir())
wait_for(lambda: property_of("probe-worker.service", "ActiveState") == "inactive")
require(property_of("probe-worker.service", "Result") == "success")
require(property_of("probe.path", "ActiveState") == "inactive")
require(not eligible(INBOX, STATE, clock=True, **options))
# Simulate an accidental restart of the watcher after consumption.
check("systemctl", "start", "probe.path")
check("systemctl", "is-active", "--quiet", "probe.path")
tmp.write_bytes(FIXTURE)
tmp.chmod(0o600)
tmp.rename(final)
wait_for(lambda: property_of("probe.service", "ActiveState") == "failed")
require(property_of("probe.service", "ExecMainStatus") == "73")
require(property_of("probe.path", "ActiveState") == "inactive")
require(property_of("probe-worker.service", "ActiveState") == "inactive")
require(events.read_text() == "consumed\n")
marker("PASSED")
