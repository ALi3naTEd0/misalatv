#!/bin/sh
# In Actions, after a release: CHANGELOG.md on main says the new version.
# Usage: changelog-push.sh release|extension <version>, in a checkout of main.
# Nothing to change, nothing committed. (A commit made with the workflow's own
# token starts no other workflow.)
set -e
cd "$(dirname "$0")/.."
git config user.name 'github-actions[bot]'
git config user.email '41898282+github-actions[bot]@users.noreply.github.com'
for try in 1 2 3; do
  git fetch -q origin main
  git checkout -q -B main FETCH_HEAD
  packaging/changelog.py "$1" "$2"
  if git diff --quiet -- CHANGELOG.md; then echo "CHANGELOG.md already says $2"; exit 0; fi
  git commit -qm "Changelog: $1 $2" -- CHANGELOG.md
  if git push -q origin main; then exit 0; fi
  echo "main moved meanwhile ($try)"
done
exit 1
