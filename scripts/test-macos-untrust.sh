#!/bin/bash
# The command the macOS uninstall script prints for certificates it could not
# remove, pasted into bash and zsh. It runs against stand-ins for security and
# sudo, so this Mac's keychain is neither read nor changed.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
script="$root/deploy/launchd/uninstall.sh"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
export WORK="$work" PATH="$work/bin:$PATH"
mkdir "$work/bin"

fail() {
    echo "FAIL: $1" >&2
    [[ ! -f "$work/said" ]] || cat "$work/said" >&2
    exit 1
}

cat >"$work/bin/sudo" <<'STUB'
#!/bin/sh
exec "$@"
STUB
# keychain holds a hash per line. A certificate listed in untrusted has lost its
# trust already; one listed in stuck cannot be changed.
cat >"$work/bin/security" <<'STUB'
#!/bin/sh
verb=$1
for last; do :; done
case $verb in
find-certificate) sed 's/^/SHA-256 hash: /' "$WORK/keychain" ;;
remove-trusted-cert)
    hash=$(openssl x509 -in "$last" -noout -fingerprint -sha256 | sed 's/.*=//; s/://g')
    echo "remove $hash" >>"$WORK/calls"
    if grep -q "$hash" "$WORK/stuck"; then
        echo "The authorization was denied." >&2
        exit 1
    elif grep -q "$hash" "$WORK/untrusted"; then
        echo "The specified item could not be found in the keychain." >&2
        exit 1
    fi
    ;;
delete-certificate)
    grep -q "$3" "$WORK/keychain" || exit 1
    grep -v "$3" "$WORK/keychain" >"$WORK/keychain.new"
    mv "$WORK/keychain.new" "$WORK/keychain"
    ;;
*) exit 2 ;;
esac
STUB
chmod +x "$work/bin/sudo" "$work/bin/security"

sed -n '/^still_trusted() {$/,/^}$/p' "$script" >"$work/function.sh"
# shellcheck source=/dev/null
. "$work/function.sh"

# Every product's real path has a space in it.
record="$work/Application Support/trusted-root.crt"
mkdir "$work/Application Support"
for n in 1 2 3; do
    openssl req -x509 -newkey rsa:2048 -nodes -keyout /dev/null -out "$work/$n.pem" -days 1 -subj "/CN=stand-in" 2>/dev/null
done
hash_of() { openssl x509 -in "$work/$1.pem" -noout -fingerprint -sha256 | sed 's/.*=//; s/://g'; }
one=$(hash_of 1) two=$(hash_of 2) three=$(hash_of 3)

# Certificates one and two are on the record and in the keychain; three is another's.
reset() {
    cat "$work/1.pem" "$work/2.pem" >"$record"
    printf '%s\n' "$one" "$two" "$three" >"$work/keychain"
    : >"$work/untrusted"
    : >"$work/stuck"
    : >"$work/calls"
}

advise() {
    still_trusted Product "Product Self-Signed" "$record" false >"$work/advice" || fail "nothing is reported as left"
}

# paste SHELL types the printed command at that shell's prompt.
paste() {
    local flags=(--norc --noprofile -i)
    [[ "$1" != */zsh ]] || flags=(-f -i)
    {
        sed -n '/^  sudo sh/,$p' "$work/advice"
        echo 'exit $?'
    } | "$1" "${flags[@]}" >"$work/said" 2>&1
}

for shell in /bin/bash /bin/zsh; do
    reset
    advise
    grep -q "SHA-256 $one" "$work/advice" || fail "the first certificate is not named"
    grep -q "SHA-256 $two" "$work/advice" || fail "the second certificate is not named"
    if grep -q "$three" "$work/advice"; then fail "a certificate that is not on the record is named"; fi
    paste "$shell" || fail "$shell: the command failed"
    [[ "$(cat "$work/keychain")" == "$three" ]] || fail "$shell: the wrong certificates are left"
    [[ ! -e "$record" ]] || fail "$shell: the record is left"

    # The first has lost its trust already, and the second cannot be removed.
    reset
    echo "$one" >"$work/untrusted"
    echo "$two" >"$work/stuck"
    advise
    if paste "$shell"; then fail "$shell: a failure is not reported"; fi
    grep -q "authorization was denied" "$work/said" || fail "$shell: the reason is hidden"
    [[ "$(cat "$work/keychain")" == "$two"$'\n'"$three" ]] || fail "$shell: the first was not removed, or the second was"
    [[ -s "$record" ]] || fail "$shell: the record is gone after a failure"

    # Again, once it can be: the first is no longer in the keychain at all.
    : >"$work/stuck"
    advise
    if grep -q "$one" "$work/advice"; then fail "a certificate that is gone is named"; fi
    paste "$shell" || fail "$shell: running it again failed"
    [[ "$(cat "$work/keychain")" == "$three" && ! -e "$record" ]] || fail "$shell: running it again left something"

    # It stops at the first failure.
    reset
    echo "$one" >"$work/stuck"
    advise
    if paste "$shell"; then fail "$shell: a failure is not reported"; fi
    [[ "$(cat "$work/calls")" == "remove $one" && -s "$record" ]] || fail "$shell: it went on after a failure"
done

reset
echo "$three" >"$work/keychain"
if still_trusted Product "Product Self-Signed" "$record" true >/dev/null; then fail "a certificate is reported, and none is left"; fi
echo "not a certificate" >"$record"
still_trusted Product "Product Self-Signed" "$record" true >"$work/advice" || fail "a record that cannot be read is not reported"
grep -q "may still trust" "$work/advice" || fail "a record that cannot be read is not explained"
echo "the uninstall script's command removes every certificate that is left"
