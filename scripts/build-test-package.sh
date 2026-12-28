#!/bin/sh
#
# Build the .deb that .goreleaser.yml describes, around a program built already.
# bin/iperf3-linux-amd64 has to be there (scripts/build-iperf3.sh).
#   build-test-package.sh PROGRAM VERSION OUTPUT
set -eu

program=$(realpath -- "$1")
output=$(realpath -m -- "$3")
cd "$(dirname -- "$0")/.."
config=$(mktemp "${TMPDIR:-/tmp}/seed-nfpm.XXXXXX")
trap 'rm -f "$config"' EXIT

python3 - "$config" "$program" "$2" <<'PY'
import sys
import yaml

with open(".goreleaser.yml", encoding="utf-8") as f:
    package = yaml.safe_load(f)["nfpms"][0]
config = {k: package[k] for k in ("maintainer", "description", "section", "priority", "contents", "scripts", "deb")}
config |= {
    "name": "seed", "version": sys.argv[3], "arch": "amd64", "platform": "linux",
    "depends": package["overrides"]["deb"]["dependencies"],
}
for content in config["contents"]:
    if "src" in content:
        content["src"] = content["src"].replace("{{ .Arch }}", "amd64")
config["contents"].append({"src": sys.argv[2], "dst": "/usr/bin/seed", "file_info": {"mode": 0o755}})
with open(sys.argv[1], "w", encoding="utf-8") as f:
    yaml.safe_dump(config, f)
PY
go run github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.49.2 package -f "$config" -p deb -t "$output"
