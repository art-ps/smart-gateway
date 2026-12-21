#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
umask 077
dir=data/adguard/conf
target=$dir/AdGuardHome.yaml
mkdir -p "$dir"
if [[ -e "$target" || -L "$target" ]]; then
  echo "Refusing to replace $target" >&2
  exit 1
fi
docker compose build gateway
tmp=$(mktemp "$dir/.initial.XXXXXXXX")
trap 'rm -f "$tmp"' EXIT
if [[ -t 0 ]]; then
  read -rs -p 'AdGuard admin password (12–72 bytes): ' password
  echo
  read -rs -p 'Repeat password: ' confirm
  echo
  [[ "$password" == "$confirm" ]] || { echo 'Passwords differ' >&2; exit 1; }
  printf '%s\n' "$password" | docker compose run --rm --no-deps -T gateway --adguard-config > "$tmp"
  unset password confirm
else
  docker compose run --rm --no-deps -T gateway --adguard-config > "$tmp"
fi
test -s "$tmp"
ln "$tmp" "$target"
echo "Created $target for user admin"
