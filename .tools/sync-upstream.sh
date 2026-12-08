#!/usr/bin/env bash
# Pull upstream OpenBar into this fork and rebuild.
#
#   .tools/sync-upstream.sh            # fetch + rebase + build
#   .tools/sync-upstream.sh --rebase   # only rebase, no build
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
git fetch upstream main

before=$(git log --oneline -1)
echo "== head before: $before"

git rebase upstream/main
echo "== head after:  $(git log --oneline -1)"

# Upstream truth, not the local remote-tracking ref.
echo "== upstream tip: $(git ls-remote upstream main | cut -f1 | cut -c1-7)"

if [ "${1:-}" = "--rebase" ]; then
  exit 0
fi

echo "== build"
cd work
go build -trimpath -o ../outputs/OpenBar.exe .
echo "== built: ../outputs/OpenBar.exe"
ls -lh ../outputs/OpenBar.exe
