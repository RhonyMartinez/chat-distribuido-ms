#!/usr/bin/env bash
# Ejecuta un escenario de prueba: prepara la topología, corre k6 (en Docker,
# dentro de la red sd-red) y, en los escenarios 07 y 08, provoca las caídas.
#
# Uso:   ./scripts/prueba.sh <01..08|todos>
# Ej.:   ./scripts/prueba.sh 05
#        TASA=30 ./scripts/prueba.sh 06
#
# En Windows: ejecutar desde WSL o Git Bash.
set -euo pipefail
cd "$(dirname "$0")/.."

K6_IMAGE="${K6_IMAGE:-grafana/k6:latest}"
CAIDA_EN="${CAIDA_EN:-30}"
RECUPERA_EN="${RECUPERA_EN:-70}"
TASA="${TASA:-20}"

mkdir -p resultados
chmod 777 resultados 2>/dev/null || true # el contenedor de k6 no corre como root

titulo() { printf '\n\033[1;36m━━ %s ━━\033[0m\n' "$*"; }

correr_k6() {
  local script="$1"; shift
  # Git Bash (Windows) reescribe rutas como /k6 a C:/Program Files/Git/k6:
  # MSYS_NO_PATHCONV lo evita y "pwd -W" da la ruta en formato C:/... para Docker.
  local raiz
  raiz="$(pwd -W 2>/dev/null || pwd)"
  MSYS_NO_PATHCONV=1 docker run --rm --network sd-red \
    -v "$raiz/k6:/k6:ro" -v "$raiz/resultados:/resultados" \
    -e BASE_URL=http://haproxy:8080 -e RESULTADOS_DIR=/resultados \
    "$@" "$K6_IMAGE" run "/k6/$script"
}

# Espera a que Consul vea N instancias sanas de un servicio.
esperar_sanas() {
  local servicio="$1" esperadas="$2" n=0
  for _ in $(seq 1 30); do
    n=$(curl -s "http://localhost:8500/v1/health/service/$servicio?passing=true" | grep -oE "\"Service\": ?\"$servicio\"" | wc -l | tr -d ' ')
    [ "$n" -eq "$esperadas" ] && { echo "  $servicio: $n instancias sanas"; return 0; }
    sleep 1
  done
  echo "  ⚠ $servicio: se esperaban $esperadas instancias sanas y hay $n" >&2
}

topologia_completa() {
  titulo "Topología completa (2 gateways, 2 ms-cursos, 2 ms-matriculas)"
  docker compose up -d --wait
  docker compose stop cursos-3 >/dev/null 2>&1 || true
  esperar_sanas ms-cursos 2
  esperar_sanas ms-matriculas 2
  esperar_sanas api-gateway 2
  sleep 4 # HAProxy: 2 health checks de 2 s
}

topologia_minima() {
  titulo "Topología mínima (1 gateway, 1 ms-cursos, 1 ms-matriculas)"
  docker compose up -d --wait
  docker compose stop cursos-2 cursos-3 matriculas-2 gateway-2 >/dev/null 2>&1 || true
  esperar_sanas ms-cursos 1
  esperar_sanas ms-matriculas 1
  esperar_sanas api-gateway 1
  sleep 4
}

instancias_cursos() {
  local n="$1"
  titulo "ms-cursos con $n instancia(s)"
  case "$n" in
    1) docker compose stop cursos-2 cursos-3 >/dev/null 2>&1 || true ;;
    2) docker compose up -d --wait cursos-1 cursos-2
       docker compose stop cursos-3 >/dev/null 2>&1 || true ;;
    3) docker compose --profile escalado up -d --wait cursos-1 cursos-2 cursos-3 ;;
  esac
  esperar_sanas ms-cursos "$n"
}

# Corre k6 en segundo plano y mata/reinicia un contenedor a mitad de la prueba.
con_caida() {
  local script="$1" victima="$2"
  correr_k6 "$script" -e CAIDA_EN="$CAIDA_EN" -e RECUPERA_EN="$RECUPERA_EN" &
  local pid=$!
  sleep "$CAIDA_EN"
  titulo "t=${CAIDA_EN}s · docker kill $victima"
  docker kill "$victima" >/dev/null
  sleep $((RECUPERA_EN - CAIDA_EN))
  titulo "t=${RECUPERA_EN}s · docker start $victima"
  docker start "$victima" >/dev/null
  wait "$pid" || true
}

escenario() {
  case "$1" in
    01) topologia_minima;   titulo "01 · Línea base";    correr_k6 01-linea-base.js ;;
    02) topologia_completa; titulo "02 · Carga normal";  correr_k6 02-carga-normal.js ;;
    03) topologia_completa; titulo "03 · Estrés";        correr_k6 03-estres.js ;;
    04) topologia_completa; titulo "04 · Pico";          correr_k6 04-pico.js ;;
    05) topologia_completa; titulo "05 · Distribución";  correr_k6 05-distribucion.js ;;
    06) topologia_completa
        for n in 1 2 3; do
          instancias_cursos "$n"
          titulo "06 · Escalado con $n instancia(s) · $TASA peticiones/s"
          correr_k6 06-escalado.js -e INSTANCIAS="$n" -e TASA="$TASA" || true
        done
        docker compose stop cursos-3 >/dev/null 2>&1 || true ;;
    07) topologia_completa; titulo "07 · Caída de cursos-1"; con_caida 07-caida-instancia.js cursos-1 ;;
    08) topologia_completa; titulo "08 · Caída de gateway-1"; con_caida 08-caida-gateway.js gateway-1 ;;
    *)  echo "Escenario desconocido: $1" >&2; exit 1 ;;
  esac
}

if [ $# -ne 1 ]; then
  echo "Uso: $0 <01|02|03|04|05|06|07|08|todos>"
  exit 1
fi

docker pull -q "$K6_IMAGE" >/dev/null

if [ "$1" = "todos" ]; then
  for e in 01 02 03 04 05 06 07 08; do escenario "$e" || true; done
else
  escenario "$1"
fi

titulo "Resultados JSON en ./resultados"
