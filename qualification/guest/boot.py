"""Runs inside the isolated two-boot test overlay only."""
from pathlib import Path
from subprocess import run
import time

from gate import FIXTURE, INBOX, READY, STATE, eligible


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


def marker(stage):
    Path("/dev/ttyS0").write_text(f"PROBE-{stage}\n")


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
READY.write_bytes(Path("/proc/sys/kernel/random/boot_id").read_bytes())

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
check("systemctl", "stop", "probe.path")
require(not eligible(INBOX, STATE, clock=True, **options))
# Force a replay even though this guest cannot become ready again.
tmp.write_bytes(FIXTURE)
tmp.chmod(0o600)
tmp.rename(final)
require(run(["systemctl", "start", "probe.service"], timeout=30).returncode != 0)
require(events.read_text() == "consumed\n")
marker("PASSED")
