#!/usr/bin/env bash
# Pull upstream OpenBar into this fork and rebuild.
#
#   .tools/sync-upstream.sh            # fetch + list seams + rebase + build
#   .tools/sync-upstream.sh --rebase   # only rebase, no build
#   .tools/sync-upstream.sh --check    # fetch and list the seams, change nothing
#   .tools/sync-upstream.sh --squash   # ours as one commit on a new branch off
#                                       # upstream, main untouched
#
# The sandbox strips user env vars, which breaks the Windows credential
# helper, so they are re-exported here. Proxy is required: github.com is not
# reachable directly from this machine.
set -euo pipefail

cd "$(dirname "$0")/.."

export https_proxy="${OPENBAR_PROXY:-http://127.0.0.1:7897}"
export http_proxy="$https_proxy"
export GIT_TERMINAL_PROMPT=0
export USERPROFILE='C:\Users\tdgol'
export HOME='C:\Users\tdgol'
export APPDATA='C:\Users\tdgol\AppData\Roaming'
export LOCALAPPDATA='C:\Users\tdgol\AppData\Local'

echo "== upstream fetch"
if [ "$(git rev-parse --is-shallow-repository)" = true ]; then
  # A shallow clone has no common ancestor with upstream, so rebasing onto it
  # replays every commit of this fork onto an unrelated root — or fails
  # outright. The history has to be completed first, once.
  echo "   shallow: completing the history (a rebase needs the common ancestor)"
  git fetch --unshallow upstream
else
  git fetch upstream main
fi

# Upstream truth, not the local remote-tracking ref.
echo "== upstream tip: $(git ls-remote upstream main | cut -f1 | cut -c1-7)"

base=$(git merge-base upstream/main HEAD)
echo "== base: $(git log --oneline -1 "$base")"
echo "== ours: $(git rev-list --count "$base"..HEAD) commits, upstream ahead by $(git rev-list --count "$base"..upstream/main)"

# The seams are the upstream files this fork edits: the only places a rebase
# can conflict. Everything else we added is a file of our own, which upstream
# does not have and so cannot collide with. Keep this list short — a seam is
# a line or a call, never a block: what belongs in a block goes in a file of
# our own, beside the upstream one.
echo "== seams (upstream files we edit, and how much)"
seams=$(git diff --name-status "$base" HEAD | awk '$1=="M"{print $2}')
if [ -z "$seams" ]; then
  echo "   none: nothing of upstream's is edited"
else
  # shellcheck disable=SC2086
  git diff --numstat "$base" HEAD -- $seams | sort -k1,1nr | awk '{printf "   +%-4s -%-4s %s\n", $1, $2, $3}'
fi
echo "   ($(git diff --name-status "$base" HEAD | awk '$1=="A"' | wc -l) files are ours alone, and cannot conflict)"

if [ "${1:-}" = "--check" ]; then
  exit 0
fi

# Replaying our commits one by one conflicts in the ones that put a block of
# ours inside an upstream file, however small the seam is today: the rebase
# applies each commit as it was written, not as it ended up. Ours as one
# commit on top of upstream merges by the final tree instead, which is what
# the seams above describe. It is made on a branch of its own, and main is
# left as it is until the branch has been built and run.
if [ "${1:-}" = "--squash" ]; then
  ours=$(git rev-parse HEAD)
  branch="sync-$(git log -1 --format=%cd --date=format:%m%d upstream/main)"
  echo "== $branch: ours as one commit on upstream"
  git checkout -q -b "$branch" upstream/main
  if ! git merge --squash "$ours"; then
    echo "== conflicts to resolve by hand:"
    git diff --name-only --diff-filter=U | sed 's/^/   /'
    echo "   resolve them, then: git add -A && git commit && (cd work && go test ./...)"
    exit 1
  fi
  git commit -q -m "fork: OpenBar with MetaTrader 5, on upstream $(git rev-parse --short upstream/main)"
  echo "== $branch is ready; main is untouched. Build it, run it, then move main onto it."
  exit 0
fi

before=$(git log --oneline -1)
echo "== head before: $before"

git rebase upstream/main
echo "== head after:  $(git log --oneline -1)"

if [ "${1:-}" = "--rebase" ]; then
  exit 0
fi

echo "== build"
cd work
go build -trimpath -o ../outputs/OpenBar.exe .
echo "== built: ../outputs/OpenBar.exe"
ls -lh ../outputs/OpenBar.exe
