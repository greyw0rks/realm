#!/usr/bin/env bash
set -euo pipefail

gno_root=$1
gnodev=$2
rpc_port=$3
web_port=$4
export GNOROOT="$gno_root"

fixtures=$(REALM_EMIT_SMOKE_ACCOUNTS=1 go test -count=1 -v ./internal/server -run '^TestLocalWalletAddresses$')
mapfile -t wallets < <(printf '%s\n' "$fixtures" | awk '/FIXTURE g1/ {print $NF}')
if [[ `${#wallets[@]}` != 3 ]]; then
  printf '%s\n' "$fixtures" >&2
  exit 1
fi

options=()
for wallet in "${wallets[@]}"; do
  options+=(-add-account "$wallet=500000000ugnot")
done

exec "$gnodev" local -root "$gno_root" -home "$PWD/.realm/smoke-keys" -empty-blocks -no-watch -no-examples \
  -node-rpc-listener "127.0.0.1:$rpc_port" -web-listener "127.0.0.1:$web_port" \
  "${options[@]}"
