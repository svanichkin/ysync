"""Print the changelog entry for a Git tag, without other versions or link definitions."""
from pathlib import Path
import re
import sys

tag = sys.argv[1]
if not re.fullmatch(r"v\d+\.\d+\.\d+", tag):
    raise SystemExit(f"Expected a version tag, got {tag!r}")
lines = Path("CHANGELOG.md").read_text(encoding="utf-8").splitlines()
heading = re.compile(r"## \[" + re.escape(tag[1:]) + r"\] - \d{4}-\d{2}-\d{2}")
starts = [i for i, line in enumerate(lines) if heading.fullmatch(line)]
if len(starts) != 1:
    raise SystemExit(f"Expected exactly one CHANGELOG.md section for {tag}")
notes = []
for line in lines[starts[0] + 1:]:
    if line.startswith("## ") or re.match(r"^\[[^]]+\]: ", line):
        break
    notes.append(line)
body = "\n".join(notes).strip()
if not body:
    raise SystemExit(f"Empty CHANGELOG.md section for {tag}")
print(body)
