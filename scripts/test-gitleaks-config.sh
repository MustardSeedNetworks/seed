#!/usr/bin/env bash
#
# The hardcoded-password rule lets the setup and sign-in test ids through and nothing else.
# The fixture is written at run time so the repository's own scan never sees it.
set -euo pipefail

repo_root=$(cd "$(dirname "$0")/.." && pwd)
gitleaks=${GITLEAKS:-gitleaks}
fixture=$(mktemp -d)
trap 'rm -rf "$fixture"' EXIT

scan() {
    "$gitleaks" dir "$fixture" --config "$repo_root/.gitleaks.toml" --no-banner --redact --exit-code 1 >/dev/null 2>&1
}

printf "const ids = {\n  readinessPassword: 'setup-readiness-password',\n  forgotPassword: 'forgot-password',\n};\n" > "$fixture/ids.ts"
if ! scan; then
    echo "gitleaks flagged a test id"
    exit 1
fi

# Random, so the script itself holds no password literal for the scan to find.
printf "const login = {\n  password: '%s',\n};\n" "$(openssl rand -hex 12)" > "$fixture/login.ts"
if scan; then
    echo "gitleaks let a hardcoded password through"
    exit 1
fi
echo "gitleaks config: test ids pass, a hardcoded password fails"
