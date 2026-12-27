#!/bin/sh
#
# Stop, with the reason, on a computer that keeps an installed Seed's files.
#
# Where /etc/seed/seed.json exists, or for root, Seed reads and writes its license
# in /etc/seed whatever HOME says. A test that starts a trial there would change
# the license of the installed Seed. The folder alone is enough to stop: an
# ordinary account may not be able to see what is in it.
set -eu

installed=/etc/seed
if [ -e "$installed" ] || [ -L "$installed" ]; then
  printf '%s\n' \
    "This test would use the license of the Seed installed on this computer: $installed exists." \
    "Nothing was started. Let CI run it with your pull request, or run it in a container without Seed." >&2
  exit 3
fi
