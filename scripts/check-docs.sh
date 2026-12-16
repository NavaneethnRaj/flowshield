#!/usr/bin/env bash
# Validates the documentation foundation:
#   1. required project-context files exist
#   2. every relative Markdown link points to an existing file or directory
#   3. every ```mermaid fence is closed
# POSIX tools only (bash, grep, sed, find) so it runs on the host or in the
# pinned bash container used by `make docs-check`.
set -euo pipefail

cd "$(dirname "$0")/.."
fail=0
err() { echo "ERROR: $*" >&2; fail=1; }

required=(
  AGENTS.md README.md PROJECT_STATUS.md DEVELOPMENT.md CHANGELOG.md Makefile
  .gitignore
  docs/architecture/README.md
  docs/architecture/01-requirements.md
  docs/architecture/02-system-overview.md
  docs/architecture/03-data-plane.md
  docs/architecture/04-control-plane.md
  docs/architecture/05-telemetry.md
  docs/architecture/06-failure-scenarios.md
  docs/architecture/07-core-interfaces.md
  docs/architecture/08-performance-objectives.md
  docs/security/threat-model.md
  docs/adr/README.md
  docs/phases/roadmap.md
)
for f in "${required[@]}"; do
  [[ -f "$f" ]] || err "missing required file: $f"
done

# Every ADR listed in the ADR index must exist and vice versa.
for adr in docs/adr/[0-9][0-9][0-9][0-9]-*.md; do
  base=$(basename "$adr")
  [[ "$base" == 0000-template.md ]] && continue
  grep -q "($base)" docs/adr/README.md || err "ADR not listed in docs/adr/README.md: $base"
done

mapfile -t mdfiles < <(find . -name '*.md' -not -path './.git/*' -not -path '*/node_modules/*' | sort)

links=0
for md in "${mdfiles[@]}"; do
  dir=$(dirname "$md")

  # Mermaid fences must be closed: count fence lines; must be even.
  fences=$(grep -cE '^```' "$md" || true)
  (( fences % 2 == 0 )) || err "$md: unbalanced code fences ($fences)"

  # Relative links: ](target) or ](target#anchor), skipping URLs and pure anchors.
  while IFS= read -r target; do
    [[ -z "$target" ]] && continue
    case "$target" in
      http://*|https://*|mailto:*|\#*) continue ;;
    esac
    path="${target%%#*}"
    links=$((links + 1))
    [[ -e "$dir/$path" ]] || err "$md: broken link -> $target"
  done < <(grep -oE '\]\([^)[:space:]]+\)' "$md" | sed -E 's/^\]\((.*)\)$/\1/' || true)
done

mermaid_blocks=$(cat "${mdfiles[@]}" | grep -c '^```mermaid' || true)
echo "checked ${#mdfiles[@]} markdown files, $links relative links, $mermaid_blocks mermaid blocks"
if (( fail )); then echo "docs-check: FAILED" >&2; exit 1; fi
echo "docs-check: OK"
