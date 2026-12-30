"""Check the downloaded Microsoft schema, architecture and ZIP digest for every manifest."""
from hashlib import sha256
import json
from pathlib import Path
import sys

import jsonschema
import yaml

schema = json.loads(Path(sys.argv[1]).read_text())
validate = jsonschema.validators.validator_for(schema)(schema).validate
dist = Path("dist")
for target, arch in (("amd64", "x64"), ("arm64", "arm64"), ("386", "x86")):
    manifest = yaml.safe_load((dist / f"ysync-winget-{arch}.yaml").read_text())
    validate(manifest)
    installer, = manifest["Installers"]
    binary = dist / f"ysync-windows-{target}.zip"
    if (installer["Architecture"] != arch
            or not installer["InstallerUrl"].endswith("/" + binary.name)
            or installer["InstallerSha256"] != sha256(binary.read_bytes()).hexdigest().upper()):
        raise SystemExit(f"Invalid installer for {arch}")
    print(f"Validated {arch}")
