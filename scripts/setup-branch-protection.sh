#!/usr/bin/env bash
#
# Applies repository merge settings and the "protect-main" ruleset on GitHub:
# no direct pushes to main (bypass list is empty), pull requests only,
# squash merge only, linear history, required check "ci-ok", no force-push,
# no branch deletion.
#
# Usage: scripts/setup-branch-protection.sh [owner/repo]

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
RULESET_FILE="$SCRIPT_DIR/ruleset-main.json"
RULESET_NAME="protect-main"

if [[ $# -ge 1 ]]; then
    REPO="$1"
else
    REPO="$(gh repo view --json nameWithOwner -q .nameWithOwner)"
fi

echo "Repository: $REPO"

# Merge settings: squash only, auto-merge enabled, head branches deleted after merge.
gh api --method PATCH "repos/$REPO" \
    -F allow_squash_merge=true \
    -F allow_merge_commit=false \
    -F allow_rebase_merge=false \
    -F allow_auto_merge=true \
    -F delete_branch_on_merge=true >/dev/null
echo "Merge settings updated: squash only, auto-merge on, delete branch on merge."

existing_id="$(
    gh api --paginate "repos/$REPO/rulesets" \
        --jq ".[] | select(.name == \"$RULESET_NAME\") | .id" || true
)"

if [[ -n "$existing_id" ]]; then
    gh api --method PUT "repos/$REPO/rulesets/$existing_id" --input "$RULESET_FILE" >/dev/null
    echo "Updated ruleset '$RULESET_NAME' (#$existing_id)."
else
    gh api --method POST "repos/$REPO/rulesets" --input "$RULESET_FILE" >/dev/null
    echo "Created ruleset '$RULESET_NAME'."
fi

echo "Active rulesets:"
gh api --paginate "repos/$REPO/rulesets" \
    --jq '.[] | select(.target == "branch") | "  \(.name): \(.enforcement) (id \(.id))"'
