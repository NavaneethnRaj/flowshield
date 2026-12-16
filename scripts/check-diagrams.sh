#!/usr/bin/env bash
# Renders every Mermaid diagram in the repository's Markdown files with the
# pinned Mermaid CLI image. A syntax error in any diagram fails the check.
# Requires Docker. Output is discarded (rendered into a temporary directory).
set -euo pipefail

cd "$(dirname "$0")/.."
IMAGE="${MERMAID_CLI_IMAGE:-minlag/mermaid-cli:11.4.2}"
out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT
chmod 777 "$out"

mapfile -t files < <(grep -rl --include='*.md' '^```mermaid' . | grep -v '^./.git/' | sort)
if (( ${#files[@]} == 0 )); then echo "no mermaid diagrams found"; exit 0; fi

fail=0
for f in "${files[@]}"; do
  rel="${f#./}"
  name=$(echo "$rel" | tr '/' '_')
  if docker run --rm -u "$(id -u):$(id -g)" \
       -v "$PWD:/repo:ro" -v "$out:/out" "$IMAGE" \
       -q -i "/repo/$rel" -o "/out/$name" >"$out/$name.log" 2>&1; then
    n=$(grep -c '^```mermaid' "$f")
    echo "OK   $rel ($n diagrams)"
  else
    echo "FAIL $rel" >&2
    sed 's/^/     /' "$out/$name.log" >&2
    fail=1
  fi
done
if (( fail )); then echo "diagrams-check: FAILED" >&2; exit 1; fi
echo "diagrams-check: OK"
