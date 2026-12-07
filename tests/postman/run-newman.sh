#!/usr/bin/env bash
# Corre la colección Postman e2e con newman, tomando los secretos del .env (nunca se escriben en archivos).
#
# Uso (desde la raíz del repositorio, con el stack arriba y .env completo):
#   bash tests/postman/run-newman.sh              # colección completa
#   bash tests/postman/run-newman.sh --folder "1. Happy Path"   # cualquier opción extra va a newman
set -euo pipefail

[[ -f .env ]] || { echo "Falta .env: cópialo de .env.example y complétalo."; exit 2; }
set -a
. <(tr -d '\r' < .env)
set +a

for v in CHANNEL_API_KEY WEBHOOK_SECRET_CURRENT SEED_OPERATOR_USERNAME SEED_OPERATOR_PASSWORD; do
  [[ -n "${!v:-}" ]] || { echo "Falta $v en .env."; exit 2; }
done

exec npx --yes newman run tests/postman/e2e-collection.postman_collection.json \
  -e tests/postman/local.postman_environment.json \
  --env-var "api_key=$CHANNEL_API_KEY" \
  --env-var "webhook_secret=$WEBHOOK_SECRET_CURRENT" \
  --env-var "operator_username=$SEED_OPERATOR_USERNAME" \
  --env-var "operator_password=$SEED_OPERATOR_PASSWORD" \
  "$@"
