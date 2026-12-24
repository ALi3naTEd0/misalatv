#!/bin/sh
# The version of a build: a release's own (0.1.0-beta.3), or that plus the
# commits since for a build made here (0.1.0-beta.3-dev.114.gaaf5761). "dev"
# marks it as no release: it never updates itself, and the TV app it installs
# is the one of the release before the "-dev". The
# extension has its own tags (extension-v…), left out.
cd "$(dirname "$0")/.." || exit 1
v=$(git describe --tags --match 'v[0-9]*' 2>/dev/null) || v=
case "$v" in
  '') echo dev ;;
  *-*-g*) echo "${v#v}" | sed -E 's/-([0-9]+)-g([0-9a-f]+)$/-dev.\1.g\2/' ;;
  *) echo "${v#v}" ;;
esac
