#!/usr/bin/env bash
# Levanta policy-sale con un comando: ./start.sh
#
# La primera vez crea .env con secretos aleatorios generados en esta máquina (.env no se sube al
# repositorio) y luego construye y levanta todo con `docker compose up --build`. Si .env ya existe
# no lo toca. Cualquier argumento se pasa a `docker compose up` (por ejemplo `./start.sh -d`).
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")"

fail() {
  echo "Error: $*" >&2
  exit 1
}

command -v docker >/dev/null 2>&1 || fail "Docker no está instalado (https://docs.docker.com/get-docker/)."
docker compose version >/dev/null 2>&1 || fail "Falta Docker Compose v2 (el comando 'docker compose')."
docker info >/dev/null 2>&1 || fail "Docker no está corriendo. Inícialo y vuelve a ejecutar ./start.sh."

# random BYTES [hex]: texto aleatorio; en base64 por defecto, en hexadecimal si se pide.
random() {
  if command -v openssl >/dev/null 2>&1; then
    if [ "${2:-}" = hex ]; then openssl rand -hex "$1"; else openssl rand -base64 "$1" | tr -d '\n'; fi
  elif [ "${2:-}" = hex ]; then
    head -c "$1" /dev/urandom | od -An -tx1 | tr -d ' \n'
  else
    head -c "$1" /dev/urandom | base64 | tr -d '\n'
  fi
}

# set_var NOMBRE VALOR: llena la línea vacía "NOMBRE=" de .env. Los valores generados solo llevan
# letras, números, '+', '/' y '=', así que no chocan con el separador de sed.
set_var() {
  sed -i.bak "s|^$1=\$|$1=$2|" .env && rm -f .env.bak
}

# value NOMBRE: el valor de NOMBRE en .env (el último, como lo lee compose).
value() {
  { grep -E "^$1=" .env || true; } | tail -n 1 | cut -d= -f2- | tr -d '\r'
}

generated=0
if [ ! -f .env ]; then
  tr -d '\r' <.env.example >.env
  set_var POSTGRES_PASSWORD "$(random 16 hex)"
  set_var WEBHOOK_SECRET_CURRENT "$(random 32)"
  set_var FIELD_ENCRYPTION_KEY "$(random 32)"
  set_var SEARCH_HASH_KEY "$(random 32)"
  set_var CHANNEL_API_KEY "$(random 24)"
  set_var ISSUING_API_KEY "$(random 24)"
  set_var CONSOLE_SESSION_SECRET "$(random 32)"
  set_var SEED_OPERATOR_USERNAME operador
  set_var SEED_OPERATOR_PASSWORD "$(random 12 hex)"
  generated=1
  echo "Se creó .env con secretos aleatorios de esta máquina (no se sube al repositorio)."
fi

# Un .env creado antes de que existiera ISSUING_API_KEY no la trae: se agrega con un valor aleatorio.
if [ -f .env ] && ! grep -q '^ISSUING_API_KEY=' .env; then
  printf '\nISSUING_API_KEY=%s\n' "$(random 24)" >> .env
  echo "Se agregó ISSUING_API_KEY a .env (clave del orquestador hacia el servicio de emisión)."
fi

missing=""
for key in POSTGRES_PASSWORD WEBHOOK_SECRET_CURRENT FIELD_ENCRYPTION_KEY SEARCH_HASH_KEY \
  CHANNEL_API_KEY ISSUING_API_KEY CONSOLE_SESSION_SECRET SEED_OPERATOR_USERNAME SEED_OPERATOR_PASSWORD; do
  [ -n "$(value "$key")" ] || missing="$missing $key"
done
[ -z "$missing" ] || fail "faltan valores en .env:$missing. Complétalos, o borra .env para que se genere de nuevo."

echo
echo "  Consola de operaciones   http://localhost:3000"
echo "  API del orquestador      http://localhost:8080"
echo "  Panel de caos            http://localhost:8081/chaos (solo desde esta máquina)"
if [ "$generated" = 1 ]; then
  echo "  Operador de la consola   usuario: $(value SEED_OPERATOR_USERNAME)   contraseña: $(value SEED_OPERATOR_PASSWORD)"
else
  echo "  Operador de la consola   usuario: $(value SEED_OPERATOR_USERNAME)   (la contraseña está en .env)"
fi
echo
echo "Construyendo y levantando (la primera vez tarda unos minutos). Para apagar: docker compose down"
echo

exec docker compose up --build "$@"
