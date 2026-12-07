#!/usr/bin/env bash
set -euo pipefail

usage() {
	printf 'Uso: %s <sala> <usuario> <mensaje> [eventId]\n' "$0" >&2
}

if [[ $# -lt 3 || $# -gt 4 ]]; then
	usage
	exit 2
fi

for argument in "$@"; do
	if [[ "$argument" == *'"'* || "$argument" == *'\'* ]]; then
		printf 'Error: los argumentos no pueden contener comillas dobles ni barras invertidas.\n' >&2
		exit 2
	fi
	if printf '%s' "$argument" | LC_ALL=C grep -q '[[:cntrl:]]'; then
		printf 'Error: los argumentos no pueden contener caracteres de control o saltos de línea.\n' >&2
		exit 2
	fi
done

sala=$1
usuario=$2
mensaje=$3
event_id=${4:-$(cat /proc/sys/kernel/random/uuid)}
fecha=$(date -u +%Y-%m-%dT%H:%M:%SZ)
payload=$(printf '{"eventId":"%s","sala":"%s","usuario":"%s","mensaje":"%s","fecha":"%s","notificar":true}' \
	"$event_id" "$sala" "$usuario" "$mensaje" "$fecha")
payload_json=${payload//\"/\\\"}
request=$(printf '{"properties":{"delivery_mode":2,"content_type":"application/json"},"routing_key":"","payload":"%s","payload_encoding":"string"}' \
	"$payload_json")

curl --fail-with-body --silent --show-error \
	--user 'unichat:unichat' \
	--header 'Content-Type: application/json' \
	--data-binary "$request" \
	http://localhost:15672/api/exchanges/%2F/chat.events/publish
printf '\n'