"""Write incremental download indexes for published release archives."""
import hashlib
import json
from pathlib import Path
import sys

for archive in Path(sys.argv[1]).iterdir():
    if not archive.name.endswith((".zip", ".tar.gz")):
        continue
    with archive.open("rb") as source:
        hashes = [hashlib.sha256(block).hexdigest()
                  for block in iter(lambda: source.read(1 << 20), b"")]
    archive.with_name(archive.name + ".blocks.json").write_text(json.dumps(hashes))
