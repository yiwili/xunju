#!/bin/sh
set -eu
umask 077
root=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd -P)
export XDG_DATA_HOME="${XDG_DATA_HOME:-$HOME/.local/share}"
data="$XDG_DATA_HOME/xunju"
cd "$root"
if [ ! -x "$root/xunju" ]; then
  printf '%s\n' '请解压 Linux 发行包或先在项目根目录构建程序。' >&2
  exit 1
fi
exec "$root/xunju" --data-dir "$data" "$@"
