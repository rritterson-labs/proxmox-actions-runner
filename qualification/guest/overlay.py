"""Extend the pinned factory's disposable network probe in a scratch checkout."""
import base64
from pathlib import Path
import sys

source = Path(__file__).resolve().parent
fixture = Path(sys.argv[1]) / "tests/network-boot.yaml"
text = fixture.read_text()
anchor = "            echo NETWORK-SECOND-OK"
if text.count(anchor) != 1:
    raise SystemExit("Unexpected factory fixture")
text = text.replace(anchor, "            python3 -B /usr/local/lib/runner-probe/boot.py\n" + anchor)
first = "    echo NETWORK-FIRST-OK"
if text.count(first) != 1:
    raise SystemExit("Unexpected first boot fixture")
text = text.replace(first, "    python3 -B /usr/local/lib/runner-probe/boot.py pending\n" + first)
text += "write_files:\n"
for name in ("gate.py", "boot.py", "probe.path", "probe.service", "probe-worker.service"):
    folder = "/usr/local/lib/runner-probe" if name.endswith(".py") else "/etc/systemd/system"
    data = base64.b64encode((source / name).read_bytes()).decode()
    text += f"  - path: {folder}/{name}\n    encoding: b64\n    content: {data}\n"
fixture.write_text(text)
