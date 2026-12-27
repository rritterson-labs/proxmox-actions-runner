"""Executable acceptance model. This entry point accepts only an inert fixture."""
import base64
import binascii
import json
import os
from pathlib import Path
import re
import stat
import sys

INBOX = Path("/opt/actions-runner")
STATE = Path("/var/lib/runner-probe")
READY = Path("/run/runner-probe-ready")
FIXTURE = b'JIT_CONFIG=\'' + base64.b64encode(b'{"probe":true}') + b"'\n"
LIMIT = 60 * 1024


def present(path):
    return os.path.lexists(path)


def eligible(inbox, state, *, cloud, clock, network, watcher, reboot):
    if not (cloud and clock and network and watcher) or reboot:
        return False
    return not present(state / "claimed") and not any(inbox.iterdir())


def invalid_constant(_):
    raise ValueError("non-JSON number")


def unique_keys(pairs):
    obj = dict(pairs)
    if len(obj) != len(pairs):
        raise ValueError("duplicate key")
    return obj


def matches_lease(data, expected):
    """Model a pre-mint recheck against an already bound allocation."""
    if len(data) > 4096 or set(expected) != {"instance_id", "generation", "boot_id"}:
        return False
    if not all(isinstance(v, str) and v for v in expected.values()):
        return False
    try:
        report = json.loads(data.decode("utf-8"), object_pairs_hook=unique_keys,
                            parse_constant=invalid_constant)
    except (ValueError, RecursionError):
        return False
    return (isinstance(report, dict) and type(report.get("version")) is int and
            report == dict(expected, version=1, state="ready"))


def valid(data):
    if len(data) > LIMIT:
        return False
    field = re.fullmatch(rb"JIT_CONFIG='([a-zA-Z0-9_+/-]+={0,2})'\n", data)
    if not field:
        return False
    encoded = field[1]
    if (b"+" in encoded or b"/" in encoded) and (b"-" in encoded or b"_" in encoded):
        return False
    if b"=" in encoded and len(encoded) % 4:
        return False
    try:
        raw = base64.b64decode(encoded + b"=" * (-len(encoded) % 4),
                               altchars=b"-_", validate=True)
        obj = json.loads(raw.decode("utf-8"), parse_constant=invalid_constant)
        return isinstance(obj, dict) and bool(obj)
    except (ValueError, binascii.Error, RecursionError):
        return False


def consume(inbox, state, ready, boot):
    # Claim before parsing. Even a crash or a malformed delivery burns this VM.
    try:
        (state / "claimed").mkdir(mode=0o700)
    except FileExistsError:
        return False
    if not ready.is_file() or ready.read_bytes() != boot:
        return False
    ready.unlink()
    if present(inbox / "jitconfig.env.tmp"):
        return False
    path = inbox / "jitconfig.env"
    info = path.lstat()
    if (not stat.S_ISREG(info.st_mode) or info.st_nlink != 1 or
            info.st_uid != os.geteuid() or stat.S_IMODE(info.st_mode) != 0o600):
        return False
    with path.open("rb") as stream:
        data = stream.read(LIMIT + 1)
    path.unlink()
    return valid(data) and data == FIXTURE


if __name__ == "__main__":
    if present(STATE / "claimed"):
        sys.exit(73)  # distinct replay rejection for the systemd probe
    try:
        ok = consume(INBOX, STATE, READY, Path("/proc/sys/kernel/random/boot_id").read_bytes())
    except OSError:
        ok = False
    sys.exit(0 if ok else 1)
