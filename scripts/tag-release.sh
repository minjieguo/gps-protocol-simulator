#!/bin/sh
set -eu
cd "$(dirname "$0")/.."

if [ "$#" -ne 1 ] || ! printf '%s\n' "$1" | grep -Eq '^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$'; then
  printf '%s\n' "用法：$0 v0.1.0" >&2
  exit 1
fi
if [ -n "$(git status --porcelain)" ]; then
  printf '%s\n' '工作区有未提交的内容，请先提交。' >&2
  exit 1
fi

tag=$1
git fetch origin main
if ! git merge-base --is-ancestor HEAD origin/main; then
  printf '%s\n' '当前提交尚未推送到 origin/main，请先合入主分支。' >&2
  exit 1
fi
git tag -a "$tag" -m "Release $tag"
printf '已创建本地标签 %s。执行 git push origin %s 触发发布。\n' "$tag" "$tag"
