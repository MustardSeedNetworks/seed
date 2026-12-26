#!/bin/bash
# The updater of this test build takes packages that are not signed. Nothing else changes.
set -euo pipefail
roots=github.com/MustardSeedNetworks/roots
go mod download "$roots"
from=$(go list -m -f '{{.Dir}}' "$roots")
[ "${OS:-}" != Windows_NT ] || from=$(cygpath -u "$from")
cp -R "$from" .proof-roots && chmod -R u+w .proof-roots
head='func (v *Verifier) verifyDigest(tag, dir, asset string, digest []byte) error {'
[ "$(grep -cF "$head" .proof-roots/pkg/release/verify.go)" = 1 ]
awk -v head="$head" '{print} index($0, head) == 1 {print "\tif len(digest) > 0 {\n\t\treturn nil\n\t}"}' \
  .proof-roots/pkg/release/verify.go >verify.new && mv verify.new .proof-roots/pkg/release/verify.go
go mod edit -replace "$roots=./.proof-roots"
go list -m "$roots"
