#!/bin/sh
#
# Every browser test runs in exactly one shard. ui/e2e/even-shards.ts splits the
# suite, so a mistake there, or a Playwright that ignores it, would leave tests
# out without a failure.
set -eu

cd "$(dirname -- "$0")/../ui"
shards=4
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# The tests of the browser projects. The setup project runs in every shard.
list() {
  E2E_BASE_URL=https://127.0.0.1:1 node --disable-warning=DEP0205 \
    ./node_modules/playwright/cli.js test --list --reporter=./e2e/even-shards.ts,list "$@" >"$work/out"
  grep -E '^ *\[(chromium|webkit)\] ' "$work/out"
}

list | sort >"$work/whole"
for shard in $(seq "$shards"); do
  list "--shard=$shard/$shards" >"$work/shard-$shard"
done
cat "$work"/shard-* | sort >"$work/split"
if ! diff "$work/whole" "$work/split"; then
  echo 'The shards (>) do not add up to the whole suite (<).' >&2
  exit 1
fi
wc -l "$work"/shard-* | awk '{ print $1, $2 == "total" ? "tests in all" : "tests in shard " NR }'
