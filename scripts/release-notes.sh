#!/bin/sh
# Prints the CHANGELOG.md section for a version, for the GitHub release notes.
# Fails if there is no such section, so a tag can't be released without one.
#
#   scripts/release-notes.sh v0.1.0 > notes.md
set -eu
awk -v v="${1#v}" '
  /^## / { if (found) exit; if ($2 == v) found = 1; next }
  found && NF { while (blank) { print ""; blank-- } print; started = 1; next }
  found && started { blank++ }
  END { if (!found) { print "CHANGELOG.md has no \"## " v "\" section" > "/dev/stderr"; exit 1 } }
' CHANGELOG.md
