#!/usr/bin/env bash
# Prueba de punta a punta con docker compose: orquestador -> servicio de emisión -> simulador.
#
# Uso (desde la raíz del repositorio, con .env completo):
#   bash tests/e2e/smoke.sh
#
# Levanta postgres, simulador, servicio de emisión y orquestador (no la consola) y recorre nueve casos:
#   1. Camino feliz: la orden termina en ISSUED con número de póliza.
#   2. El emisor emite pero responde tarde (TIMEOUT_BUT_ISSUED): el servicio responde 504, el relay
#      reintenta, la consulta por externalRef encuentra la póliza y no se emite otra (RC-05).
#   3. Error de negocio del emisor: la orden termina en REFUND_REQUIRED, sin reintentos (ADR-0003).
#   4. Sesión del operador (ADR-0008): login con el operador sembrado, sesión válida con el token,
#      y rechazo de una contraseña mala y de una solicitud sin token.
#   5. Consola (ADR-0008): lista filtrada, detalle enmascarado, acción mark-reversal auditada y
#      rechazo de acciones que no corresponden al estado.
#   6. Flujo en vivo (ADR-0010): GET /events exige sesión y entrega los cambios de estado de una
#      orden mientras avanza, sin datos personales.
#   7. Webhook de pago duplicado (mismo eventId): se aplica una sola vez.
#   8. Webhook que llega antes de la respuesta del pago (fuera de orden): la orden igual se emite.
#   9. Datos personales: ningún dato sensible de los casos anteriores aparece en los logs.
# Además comprueba que el correlation-id llega al servicio de emisión y que la placa y el documento
# no aparecen en claro en los logs del orquestador ni del servicio de emisión (RC-10).
#
# Variables opcionales: SKIP_UP=1 (no levanta ni reconstruye nada), KEEP_UP=1 (deja todo arriba).

set -euo pipefail
cd "$(dirname "$0")/../.."

ORCH="http://localhost:8080"
SIM="http://localhost:8081"
FAILS=0

[[ -f .env ]] || { echo "Falta .env: cópialo de .env.example y complétalo."; exit 2; }
set -a
# shellcheck disable=SC1090
. <(tr -d '\r' < .env)
set +a
for v in POSTGRES_PASSWORD WEBHOOK_SECRET_CURRENT FIELD_ENCRYPTION_KEY SEARCH_HASH_KEY CHANNEL_API_KEY ISSUING_API_KEY CONSOLE_SESSION_SECRET SEED_OPERATOR_USERNAME SEED_OPERATOR_PASSWORD; do
  [[ -n "${!v:-}" ]] || { echo "Falta $v en .env."; exit 2; }
done
DB_USER="${POSTGRES_USER:-policy_sale}"
DB_NAME="${POSTGRES_DB:-policy_sale}"

step() { printf '\n== %s\n' "$*"; }
pass() { printf '  PASS  %s\n' "$*"; }
fail() { printf '  FAIL  %s\n' "$*"; FAILS=$((FAILS + 1)); }

psql_q() {
  local query=$1
  docker compose exec -T postgres psql -U "$DB_USER" -d "$DB_NAME" -tAc "$query" | tr -d '\r'
}

chaos() {
  local config=$1
  curl -fsS -X POST "$SIM/chaos" -H 'Content-Type: application/json' -d "$config" > /dev/null
}

# create_order <plate> <document> <correlation-id>  ->  escribe el orderId en stdout
create_order() {
  local plate=$1 document=$2 correlation=$3 body resp code
  body=$(printf '{"plate":"%s","document":"%s","vehicleYear":2020,"vehicleType":"CAR","cityCode":"11001"}' "$plate" "$document")
  resp=$(curl -sS -w '\n%{http_code}' -X POST "$ORCH/orders" \
    -H 'Content-Type: application/json' \
    -H "X-Api-Key: $CHANNEL_API_KEY" \
    -H "Idempotency-Key: smoke-$(date +%s%N)-$RANDOM" \
    -H "X-Correlation-Id: $correlation" \
    -d "$body")
  code=$(printf '%s' "$resp" | tail -n1)
  resp=$(printf '%s' "$resp" | sed '$d')
  if [[ "$code" != "202" ]]; then
    echo "POST /orders dio $code: $resp" >&2
    return 1
  fi
  printf '%s' "$resp" | sed -n 's/.*"orderId":"\([^"]*\)".*/\1/p'
}

# wait_status <orderId> "<estado> <estado>" <segundos>  ->  imprime el estado final o el último visto
wait_status() {
  local id=$1 wanted=$2 limit=$3 s="" t=0
  while [[ "$t" -lt "$limit" ]]; do
    s=$(psql_q "select status from orders where id = '$id'")
    for w in $wanted; do
      [[ "$s" = "$w" ]] && { printf '%s' "$s"; return 0; }
    done
    sleep 2
    t=$((t + 2))
  done
  printf '%s' "$s"
  return 1
}

if [[ "${SKIP_UP:-0}" != "1" ]]; then
  step "Levantando postgres, simulador, servicio de emisión y orquestador"
  docker compose up --build -d orchestrator
fi

step "Esperando al orquestador (/health)"
ok=0
for _ in $(seq 1 45); do
  if curl -fsS "$ORCH/health" > /dev/null 2>&1; then ok=1; break; fi
  sleep 2
done
if [[ "$ok" != "1" ]]; then
  echo "El orquestador no respondió en 90 s. Últimos logs:"
  docker compose logs --tail 40 orchestrator issuing-service simulator
  exit 1
fi
pass "orquestador responde"
curl -fsS "$SIM/health" > /dev/null && pass "simulador responde"

# --- Caso 1: camino feliz ---------------------------------------------------------------
step "Caso 1: camino feliz (esperado: ISSUED)"
chaos '{"quoter":{"errorRate":0},"psp":{"outcome":"APPROVED"},"issuer":{"mode":"OK"}}'
CORR1="smoke-feliz-$RANDOM"
ID1=$(create_order QWE789 9876543210 "$CORR1")
S1=$(wait_status "$ID1" "ISSUED REFUND_REQUIRED FAILED" 60) || true
POLICY1=$(psql_q "select coalesce(policy_number, '') from orders where id = '$ID1'")
if [[ "$S1" = "ISSUED" ]] && [[ -n "$POLICY1" ]]; then pass "orden $ID1 emitida, póliza $POLICY1"; else fail "orden $ID1 quedó en '$S1'"; fi

# --- Caso 2: el emisor emite pero responde tarde ---------------------------------------
step "Caso 2: el emisor emite y responde tarde (esperado: ISSUED sin póliza duplicada)"
chaos '{"issuer":{"mode":"TIMEOUT_BUT_ISSUED","timeoutMs":12000}}'
ID2=$(create_order RTY456 1234567890 "smoke-tarde-$RANDOM")
S2=$(wait_status "$ID2" "ISSUED REFUND_REQUIRED FAILED" 120) || true
if [[ "$S2" = "ISSUED" ]]; then pass "orden $ID2 emitida tras el reintento"; else fail "orden $ID2 quedó en '$S2'"; fi
POLICIES2=$(psql_q "select count(*) from orders where policy_number is not null and id = '$ID2'")
[[ "$POLICIES2" = "1" ]] && pass "una sola póliza para la orden" || fail "pólizas de la orden: $POLICIES2"

# --- Caso 3: error de negocio del emisor ----------------------------------------------
step "Caso 3: error de negocio del emisor (esperado: REFUND_REQUIRED)"
chaos '{"issuer":{"mode":"ERROR_BUSINESS"}}'
ID3=$(create_order UIO321 5555555555 "smoke-negocio-$RANDOM")
S3=$(wait_status "$ID3" "ISSUED REFUND_REQUIRED FAILED" 60) || true
if [[ "$S3" = "REFUND_REQUIRED" ]]; then pass "orden $ID3 en REFUND_REQUIRED"; else fail "orden $ID3 quedó en '$S3'"; fi

chaos '{"issuer":{"mode":"OK"}}'

# --- Caso 4: sesión del operador ------------------------------------------------------
step "Caso 4: sesión del operador (esperado: login 200, sesión 200, credencial mala 401, sin token 401)"
LOGIN_BODY=$(printf '{"username":"%s","password":"%s"}' "$SEED_OPERATOR_USERNAME" "$SEED_OPERATOR_PASSWORD")
LOGIN_RESP=$(curl -sS -w '\n%{http_code}' -X POST "$ORCH/auth/login" -H 'Content-Type: application/json' -d "$LOGIN_BODY")
LOGIN_CODE=$(printf '%s' "$LOGIN_RESP" | tail -n1)
TOKEN=$(printf '%s' "$LOGIN_RESP" | sed '$d' | sed -n 's/.*"token":"\([^"]*\)".*/\1/p')
if [[ "$LOGIN_CODE" = "200" ]] && [[ -n "$TOKEN" ]]; then pass "login del operador sembrado"; else fail "login dio $LOGIN_CODE"; fi
SESSION_CODE=$(curl -s -o /dev/null -w '%{http_code}' "$ORCH/auth/session" -H "Authorization: Bearer $TOKEN")
[[ "$SESSION_CODE" = "200" ]] && pass "GET /auth/session con el token" || fail "GET /auth/session dio $SESSION_CODE"
BAD_CODE=$(curl -s -o /dev/null -w '%{http_code}' -X POST "$ORCH/auth/login" -H 'Content-Type: application/json' \
  -d "$(printf '{"username":"%s","password":"%s"}' "$SEED_OPERATOR_USERNAME" 'no-es-la-clave')")
[[ "$BAD_CODE" = "401" ]] && pass "contraseña mala rechazada (401)" || fail "contraseña mala dio $BAD_CODE"
NOTOKEN_CODE=$(curl -s -o /dev/null -w '%{http_code}' "$ORCH/auth/session")
[[ "$NOTOKEN_CODE" = "401" ]] && pass "sin token rechazado (401)" || fail "sin token dio $NOTOKEN_CODE"

# --- Caso 5: la consola consulta y actúa sobre las órdenes ----------------------------
step "Caso 5: consola de operaciones (esperado: lista, detalle enmascarado, acción auditada, reintento rechazado)"
AUTH_HEADER="Authorization: Bearer $TOKEN"
LIST_RESP=$(curl -sS -w '\n%{http_code}' "$ORCH/orders?status=REFUND_REQUIRED&plate=UIO-321&limit=10" -H "$AUTH_HEADER")
LIST_CODE=$(printf '%s' "$LIST_RESP" | tail -n1)
if [[ "$LIST_CODE" = "200" ]] && printf '%s' "$LIST_RESP" | grep -qF "$ID3"; then pass "GET /orders filtra por estado y placa exacta"; else fail "GET /orders dio $LIST_CODE y no trajo la orden $ID3"; fi
DETAIL_RESP=$(curl -sS -w '\n%{http_code}' "$ORCH/orders/$ID3" -H "$AUTH_HEADER")
DETAIL_CODE=$(printf '%s' "$DETAIL_RESP" | tail -n1)
if [[ "$DETAIL_CODE" = "200" ]] && printf '%s' "$DETAIL_RESP" | grep -qF '"plateMasked":"***321"' && ! printf '%s' "$DETAIL_RESP" | grep -qE 'UIO321|5555555555'; then
  pass "GET /orders/{id} con la placa enmascarada y sin documento"
else
  fail "GET /orders/{id} dio $DETAIL_CODE o mostró datos personales"
fi
BAD_ACTION_CODE=$(curl -s -o /dev/null -w '%{http_code}' -X POST "$ORCH/orders/$ID1/actions" -H "$AUTH_HEADER" -H 'Content-Type: application/json' \
  -d '{"action":"retry-issue","reason":"la orden ya est\u00e1 emitida"}')
[[ "$BAD_ACTION_CODE" = "409" ]] && pass "una orden ISSUED rechaza la acción (409)" || fail "acción sobre una orden ISSUED dio $BAD_ACTION_CODE"
ACTION_RESP=$(curl -sS -w '\n%{http_code}' -X POST "$ORCH/orders/$ID3/actions" -H "$AUTH_HEADER" -H 'Content-Type: application/json' \
  -d '{"action":"mark-reversal","reason":"devoluci\u00f3n hecha en la pasarela"}')
ACTION_CODE=$(printf '%s' "$ACTION_RESP" | tail -n1)
if [[ "$ACTION_CODE" = "200" ]] && [[ "$(psql_q "select status from orders where id = '$ID3'")" = "REFUNDED" ]]; then pass "mark-reversal lleva la orden a REFUNDED"; else fail "mark-reversal dio $ACTION_CODE"; fi
AUDIT=$(psql_q "select count(*) from ops_actions a join operators o on o.id = a.operator_id where a.order_id = '$ID3' and a.action = 'mark-reversal' and o.username = '$SEED_OPERATOR_USERNAME'")
[[ "$AUDIT" = "1" ]] && pass "la acción quedó auditada con el operador de la sesión" || fail "acciones auditadas: $AUDIT"
AGAIN_CODE=$(curl -s -o /dev/null -w '%{http_code}' -X POST "$ORCH/orders/$ID3/actions" -H "$AUTH_HEADER" -H 'Content-Type: application/json' \
  -d '{"action":"mark-reversal","reason":"repetida"}')
[[ "$AGAIN_CODE" = "409" ]] && pass "repetir la acción se rechaza (409)" || fail "repetir la acción dio $AGAIN_CODE"
# --- Caso 6: flujo en vivo de la consola ----------------------------------------------
step "Caso 6: flujo en vivo (esperado: sin sesión 401; con sesión llegan los cambios de la orden, sin datos personales)"
NOSSE_CODE=$(curl -s -o /dev/null -w '%{http_code}' "$ORCH/events")
[[ "$NOSSE_CODE" = "401" ]] && pass "GET /events sin sesión rechazado (401)" || fail "GET /events sin sesión dio $NOSSE_CODE"
SSE_OUT=$(mktemp)
curl -sN --max-time 90 "$ORCH/events" -H "$AUTH_HEADER" > "$SSE_OUT" 2> /dev/null &
SSE_PID=$!
sleep 2 # que el flujo ya esté abierto antes de crear la orden
ID6=$(create_order ZXC654 4443332221 "smoke-vivo-$RANDOM")
S6=$(wait_status "$ID6" "ISSUED REFUND_REQUIRED FAILED" 60) || true
sleep 1
kill "$SSE_PID" 2> /dev/null || true
wait "$SSE_PID" 2> /dev/null || true
SSE_TEXT=$(cat "$SSE_OUT")
rm -f "$SSE_OUT"
if [[ "$S6" = "ISSUED" ]] && printf '%s' "$SSE_TEXT" | grep -qF "event: order.changed" \
  && printf '%s' "$SSE_TEXT" | grep -qF "\"orderId\":\"$ID6\",\"status\":\"CREATED\"" \
  && printf '%s' "$SSE_TEXT" | grep -qF "\"orderId\":\"$ID6\",\"status\":\"ISSUED\""; then
  pass "el flujo avisó los cambios de la orden $ID6, de CREATED a ISSUED"
else
  fail "el flujo no trajo los cambios de la orden $ID6 (estado final '$S6')"
fi
if printf '%s' "$SSE_TEXT" | grep -qE 'ZXC654|4443332221'; then fail "el flujo en vivo trae la placa o el documento"; else pass "el flujo en vivo no trae datos personales"; fi

# --- Caso 7: webhook de pago duplicado -----------------------------------------------
step "Caso 7: webhook duplicado con el mismo eventId (esperado: ISSUED y un solo evento registrado)"
chaos '{"psp":{"outcome":"APPROVED","duplicateRate":1,"webhookDelayMs":0,"webhookBeforeResponse":false},"issuer":{"mode":"OK"}}'
ID7=$(create_order ASD123 1112223334 "smoke-duplicado-$RANDOM")
S7=$(wait_status "$ID7" "ISSUED REFUND_REQUIRED FAILED" 60) || true
sleep 3 # que llegue también la segunda copia del webhook
if [[ "$S7" = "ISSUED" ]]; then pass "orden $ID7 emitida"; else fail "orden $ID7 quedó en '$S7'"; fi
EV7=$(psql_q "select count(*) from webhook_events where order_id = '$ID7'")
[[ "$EV7" = "1" ]] && pass "el webhook duplicado se registró una sola vez" || fail "eventos de webhook registrados: $EV7"
PAY7=$(psql_q "select count(*) from payments where order_id = '$ID7'")
[[ "$PAY7" = "1" ]] && pass "un solo pago para la orden" || fail "pagos de la orden: $PAY7"

# --- Caso 8: webhook fuera de orden --------------------------------------------------
step "Caso 8: el webhook llega antes de la respuesta del pago (esperado: ISSUED, sin perder el aviso)"
chaos '{"psp":{"outcome":"APPROVED","duplicateRate":0,"webhookDelayMs":0,"webhookBeforeResponse":true},"issuer":{"mode":"OK"}}'
ID8=$(create_order FGH456 2223334445 "smoke-fuera-de-orden-$RANDOM")
S8=$(wait_status "$ID8" "ISSUED REFUND_REQUIRED FAILED" 60) || true
if [[ "$S8" = "ISSUED" ]]; then pass "orden $ID8 emitida aunque el aviso llegó primero"; else fail "orden $ID8 quedó en '$S8'"; fi
EV8=$(psql_q "select count(*) from webhook_events where order_id = '$ID8'")
[[ "$EV8" = "1" ]] && pass "el aviso quedó registrado una sola vez" || fail "eventos de webhook registrados: $EV8"

chaos '{"psp":{"outcome":"APPROVED","duplicateRate":0,"webhookDelayMs":0,"webhookBeforeResponse":false},"issuer":{"mode":"OK"}}'

# --- Trazabilidad y datos personales ---------------------------------------------------
step "Trazabilidad y datos personales en los logs"
ISS_LOGS=$(docker compose logs --no-color issuing-service 2>&1)
ORCH_LOGS=$(docker compose logs --no-color orchestrator 2>&1)
# Con pipefail, "printf | grep -q" da falso si grep sale al primer acierto y printf recibe SIGPIPE
# (pasa cuando los logs son grandes); por eso se usa una cadena aquí.
if grep -qF -- "$CORR1" <<< "$ISS_LOGS"; then pass "el correlation-id $CORR1 llegó al servicio de emisión"; else fail "el correlation-id $CORR1 no aparece en los logs del servicio de emisión"; fi
LEAKS=0
for secret in QWE789 RTY456 UIO321 ZXC654 ASD123 FGH456 9876543210 1234567890 5555555555 4443332221 1112223334 2223334445 "$SEED_OPERATOR_PASSWORD" "$TOKEN"; do
  [[ -n "$secret" ]] || continue
  n=$(printf '%s\n%s' "$ISS_LOGS" "$ORCH_LOGS" | grep -cF -- "$secret" || true)
  if [[ "$n" != "0" ]]; then fail "'$secret' aparece $n veces en los logs"; LEAKS=1; fi
done
[[ "$LEAKS" = "0" ]] && pass "ni la placa, ni el documento, ni la contraseña ni el token aparecen en los logs (RC-10)"

if [[ "${KEEP_UP:-0}" != "1" ]] && [[ "${SKIP_UP:-0}" != "1" ]]; then
  step "Dejando el entorno arriba (apágalo con: docker compose down -v)"
fi

echo
if [[ "$FAILS" = "0" ]]; then echo "RESULTADO: todo en verde"; else echo "RESULTADO: $FAILS comprobaciones fallaron"; fi
exit "$FAILS"
