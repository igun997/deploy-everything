#!/usr/bin/env bash
# Regenerate the pinned Easypanel route surfaces in
# internal/easypanel/testdata/ from the official panel images.
#
# The panel ships a single bundled backend.js; this script extracts the oRPC
# router tree (router.procedure paths plus input field names) so the Go tests
# can assert the routes this project calls exist in every supported release.
#
# Usage: scripts/panel-surface.sh [version ...]
#        scripts/panel-surface.sh 2.32.2 2.33.0 2.33.1
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TESTDATA="$REPO_ROOT/internal/easypanel/testdata"
EXTRACT="$REPO_ROOT/scripts/extract-panel-surface.py"
IMAGE="${EASYPANEL_IMAGE:-easypanel/easypanel}"

# Default set must match MinSupportedVersion..MaxTestedVersion in version.go.
VERSIONS=("$@")
if [ ${#VERSIONS[@]} -eq 0 ]; then
  VERSIONS=(2.32.2 2.33.0 2.33.1)
fi

mkdir -p "$TESTDATA"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT

for version in "${VERSIONS[@]}"; do
  echo "==> $IMAGE:$version"
  docker pull "$IMAGE:$version" >/dev/null

  container="ep-surface-${version//./-}-$$"
  docker create --name "$container" "$IMAGE:$version" >/dev/null
  # Only app/backend.js is needed; the rest of the image is ~900MB.
  docker export "$container" | tar -x -C "$WORK" app/backend.js app/package.json
  docker rm "$container" >/dev/null

  reported="$(python3 -c "import json,sys;print(json.load(open(sys.argv[1]))['version'])" "$WORK/app/package.json")"
  if [ "$reported" != "$version" ]; then
    echo "    note: image tag $version reports package version $reported" >&2
  fi

  python3 "$EXTRACT" "$WORK/app/backend.js" "$WORK/full-$version.json"
  python3 - "$WORK/full-$version.json" "$TESTDATA/panel-surface-$version.json" "$version" <<'PY'
import json
import sys

full = json.load(open(sys.argv[1]))
procedures = {}
for path, meta in full["procedures"].items():
    fields = meta.get("fields") or {}
    procedures[path] = {
        "kind": meta.get("kind"),
        "operationId": meta.get("operationId"),
        "required": sorted(n for n, f in fields.items() if not f["optional"]),
        "optional": sorted(n for n, f in fields.items() if f["optional"]),
    }
with open(sys.argv[2], "w") as fh:
    json.dump({"panelVersion": sys.argv[3], "procedures": procedures}, fh,
              sort_keys=True, separators=(",", ":"))
    fh.write("\n")
print(f"    wrote {sys.argv[2]} ({len(procedures)} procedures)")
PY
  rm -f "$WORK/app/backend.js"
done

echo
echo "Now run: go test ./internal/easypanel/ -run TestRequiredRoutes -v"
