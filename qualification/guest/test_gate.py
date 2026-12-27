import base64
import json
import tempfile
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
import unittest

import gate


class Gate(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        root = Path(tmp.name)
        self.inbox = root / "inbox"
        self.inbox.mkdir()
        self.ready = root / "ready"
        self.ready.write_bytes(b"boot")
        self.state = root / "state"
        self.state.mkdir()
        self.path = self.inbox / "jitconfig.env"
        self.options = dict(clock=True, cloud=True, network=True, watcher=True, reboot=False)

    def consume(self):
        return gate.consume(self.inbox, self.state, self.ready, b"boot")

    def deliver(self, data=gate.FIXTURE):
        self.path.write_bytes(data)
        self.path.chmod(0o600)

    def test_conditions(self):
        self.assertTrue(gate.eligible(self.inbox, self.state, **self.options))
        for key, value in self.options.items():
            opts = self.options | {key: not value}
            self.assertFalse(gate.eligible(self.inbox, self.state, **opts), key)
        for name in ("jitconfig.env.tmp", "jitconfig.env", ".runner", ".credentials"):
            path = self.inbox / name
            path.touch()
            self.assertFalse(gate.eligible(self.inbox, self.state, **self.options), name)
            path.unlink()

    def test_wire_format(self):
        self.assertTrue(gate.valid(gate.FIXTURE))
        for bad in (b"", gate.FIXTURE[:-1], gate.FIXTURE * 2, b"JIT_CONFIG='e30='\n",
                    b"JIT_CONFIG='bnVsbA=='\n", b"JIT_CONFIG='W10='\n",
                    b"JIT_CONFIG='$(id)'\n", b"x" * (gate.LIMIT + 1)):
            self.assertFalse(gate.valid(bad))

    def test_json_and_size(self):
        def envelope(value):
            return b"JIT_CONFIG='" + base64.b64encode(b'{"a":' + value + b'}') + b"'\n"

        for value in (b"NaN", b"Infinity", b"-Infinity"):
            self.assertFalse(gate.valid(envelope(value)))
        self.assertTrue(gate.valid(envelope(b'"' + b"x" * 45000 + b'"')))
        self.assertFalse(gate.valid(envelope(b'"' + b"x" * 47000 + b'"')))

    def test_failure_spends_claim(self):
        self.deliver(b"bad")
        self.assertFalse(self.consume())
        self.deliver()
        self.ready.write_bytes(b"boot")
        self.assertFalse(self.consume())

    def test_non_fixture(self):
        self.deliver(b"JIT_CONFIG='eyJhIjoxfQ=='\n")
        self.assertFalse(self.consume())

    def test_stale_boot(self):
        self.deliver()
        self.ready.write_bytes(b"other")
        self.assertFalse(self.consume())

    def check_link(self, link):
        target = self.state / "target"
        target.write_bytes(gate.FIXTURE)
        target.chmod(0o600)
        link(target)
        self.assertFalse(self.consume())
        self.assertEqual(target.read_bytes(), gate.FIXTURE)

    def test_symlink(self):
        self.check_link(self.path.symlink_to)

    def test_hardlink(self):
        self.check_link(self.path.hardlink_to)

    def test_permissions(self):
        self.deliver()
        self.path.chmod(0o644)
        self.assertFalse(self.consume())

    def test_executable(self):
        self.deliver()
        self.path.chmod(0o700)
        self.assertFalse(self.consume())

    def test_concurrent_delivery(self):
        self.deliver()
        with ThreadPoolExecutor(8) as pool:
            self.assertEqual(sum(pool.map(lambda _: self.consume(), range(32))), 1)
        self.assertFalse(self.path.exists())
        self.assertFalse(gate.eligible(self.inbox, self.state, **self.options))


class ReadinessReport(unittest.TestCase):
    def setUp(self):
        self.expected = dict(instance_id="iid-probe", generation="test",
                             boot_id="06c57cfb-38fc-4500-a180-d15853bfc3b8")
        self.ready = dict(self.expected, version=1, state="ready")

    def test_recheck(self):
        self.assertTrue(gate.matches_lease(json.dumps(self.ready).encode(), self.expected))
        for key, value in (("version", True), ("version", 2), ("generation", "old"),
                           ("instance_id", "other"), ("boot_id", "new"),
                           ("state", "spent"), ("state", "failed"), ("state", "starting")):
            data = json.dumps(self.ready | {key: value}).encode()
            self.assertFalse(gate.matches_lease(data, self.expected), key)

    def test_incomplete_or_ambiguous(self):
        good = json.dumps(self.ready).encode()
        for data in (b"", b"null", good[:-1], good + good, b" " * 4096 + good,
                     b'{"state":"spent",' + good[1:], b"\xff", b"{}"):
            self.assertFalse(gate.matches_lease(data, self.expected))
