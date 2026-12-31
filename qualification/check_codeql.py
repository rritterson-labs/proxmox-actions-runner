"""Check that CodeQL captured the actual overlays and gate on Go findings."""
import json
from pathlib import Path
import sys
from zipfile import ZipFile

from run import HERE, OVERLAY


def check(archive, sarif):
    with ZipFile(archive) as sources:
        for source, target in OVERLAY.items():
            matches = [n for n in sources.namelist() if n.endswith("/controller/" + target)]
            if len(matches) != 1 or sources.read(matches[0]) != (HERE / source).read_bytes():
                sys.exit(f"Missing or mismatched CodeQL source: {source}")
            print(f"Verified qualification/{source} as controller/{target}")

    runs = json.loads(Path(sarif).read_text())["runs"]
    if not runs:
        sys.exit("Missing CodeQL run")
    findings = [result for run in runs for result in run["results"]]
    for result in findings:
        print(result["ruleId"], result["message"]["text"])
    if findings:
        sys.exit(f"{len(findings)} CodeQL findings. Inspect the codeql-go artifact.")


if __name__ == "__main__":
    check(*sys.argv[1:])
