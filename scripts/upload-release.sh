#!/bin/sh

#
#       ███╗   ██╗██╗██╗  ██╗ █████╗ ██████╗ ███████╗
#       ████╗  ██║██║██║  ██║██╔══██╗██╔══██╗██╔════╝
#       ██╔██╗ ██║██║███████║███████║██████╔╝███████╗
#       ██║╚██╗██║██║██╔══██║██╔══██║██╔══██╗╚════██║
#       ██║ ╚████║██║██║  ██║██║  ██║██║  ██║███████║
#       ╚═╝  ╚═══╝╚═╝╚═╝  ╚═╝╚═╝  ╚═╝╚═╝  ╚═╝╚══════╝
#       DRAFTED BY [https://nih.ar] ON 24-12-2026
#       SOURCE [upload-release.sh] LAST MODIFIED ON 29-12-2026
#

# upload-release.sh — CI only: dist/release/* → package registry, writes release-notes.md and release.env
set -eu
: "${CI_JOB_TOKEN:?only in GitLab CI}"
APP=bezel
VERSION=$(tr -d ' \n\r' < VERSION)
[ "v$VERSION" = "$CI_COMMIT_TAG" ] || { echo "tag $CI_COMMIT_TAG does not match VERSION $VERSION" >&2; exit 1; }
BASE=$CI_API_V4_URL/projects/$CI_PROJECT_ID/packages/generic/$APP/$VERSION
for f in dist/release/*; do
  echo "▸ upload $(basename "$f")"
  curl --fail -sS -H "JOB-TOKEN: $CI_JOB_TOKEN" --upload-file "$f" "$BASE/$(basename "$f")" >/dev/null
done
# the "## [X.Y.Z] — date" (or "## X.Y.Z") section of CHANGELOG.md
awk -v v="$VERSION" '
  /^## / { p = (index($0, "## [" v "]") == 1 || index($0, "## " v) == 1); next }
  p' CHANGELOG.md > release-notes.md
[ -s release-notes.md ] || echo "Bezel $VERSION" > release-notes.md
echo "VERSION=$VERSION" > release.env
