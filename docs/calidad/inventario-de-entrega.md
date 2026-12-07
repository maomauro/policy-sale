# Inventario de entrega

> Fuente: wiki del proyecto, página `/Proceso/Inventario-de-entrega`. Sincronizado el 2026-12-07. La wiki es la fuente única: se edita allí y se copia aquí.

Lista única de lo que exige la prueba y su estado real, contrastada con el PDF del enunciado, la wiki y el repositorio. Entrega: lunes 7 dic 2026, 9:00 a. m. Se actualiza al cerrar cada ítem: aquí se lleva el registro de todo.

**Marcas.** Nada se marca `[x]` sin evidencia revisada en el repositorio el mismo día.

- `[x]` verificado con evidencia el 7 dic (archivo, prueba o documento revisado)
- `[~]` parcial o con reservas (la reserva está escrita)
- `[?]` dado por hecho antes y **no re-verificado** en la pasada del 7 dic
- `[ ]` pendiente

Pasada del 7 dic, 02:15: de 20 ítems que se habían marcado como hechos, 10 quedaron verificados y 10 pasaron a `[~]` o `[?]`. Segunda pasada, 02:40: se re-verificaron esos 10 leyendo código, pruebas y scripts; el resultado está en cada línea. Hasta las 02:40 nada se ejecutó (no hay Go, .NET ni Docker en este equipo de trabajo): lo verificado era que el código y las pruebas existen y dicen lo que se afirma. Desde la mañana hay ejecuciones reales hechas por VS Code, anotadas en las líneas que las usan y en el historial.

## A. Bloque 1: integración de negocio (25 %), código

- [x] `POST /orders` con `Idempotency-Key` obligatoria, `400` si falta (`orchestrator/internal/orders/adapters/httpapi/handler.go`)
- [x] Máquina de estados explícita con 9 estados y el mapa de transiciones permitidas (`orders/domain/status.go`), con pruebas RC-08 (solo las permitidas, los finales sin salida)
- [x] `POST /webhooks/payments` con firma HMAC (`payments/adapters/httpapi/handler.go`) e idempotencia por evento (`provider_event_id` UNIQUE, migración 0001); pruebas RC-02 de duplicados, también simultáneos
- [x] Eventos fuera de orden: pruebas RC-03 (el aviso adelantado queda pendiente y se aplica al llegar a PAYMENT_PENDING) y caso 8 del smoke e2e
- [~] Backoff con jitter (±20 %, `platform/outbox/outbox.go`), DLQ, circuit breaker y outbox: código y pruebas RC-05, RC-06 y RC-07 existen. **Reserva importante:** las pruebas que usan PostgreSQL (las de `issuing_flow_test.go`, `webhook_test.go` y otras) se omitían en el CI porque el job de Go no definía `TEST_DATABASE_URL`; solo las cubría el smoke e2e. El 7 dic se agregó PostgreSQL 17 al job de Go (`ci.yml`, commit `a5b6519`) y falta ver su primera ejecución en el PR. Ejecutadas el 7 dic con PostgreSQL 17 local: 372 pruebas pasan, 0 fallan (ver sección I)
- [x] Consulta por referencia externa antes de reintentar: el servicio de emisión consulta al emisor por `ExternalRef` antes de emitir (`IssuePolicyService`, `ILegacyIssuer.FindAsync`) y la reconciliación asegura el mensaje en ISSUING. Reserva: el enunciado la describe en el job de reconciliación; aquí la consulta vive en el servicio de emisión
- [x] REFUND_REQUIRED sin reembolso automático: el README §7 ahora explica el porqué (riesgo de devolver dinero de una póliza emitida, o de emitir dos veces), el costo y cuándo se automatizaría, y enlaza el ADR-0003 con el argumento completo (7 dic)
- [x] Correlation-id: orquestador, servicio de emisión, consola y simulador (`httpx.Correlation`); el caso del smoke comprueba que llega al servicio de emisión
- [x] Sin datos sensibles en logs: el smoke (paso final de trazabilidad, RC-10; tiene 8 casos más ese paso) revisa que placa, documento, contraseña y token no aparezcan en los logs del orquestador ni de emisión, y el servicio de emisión tiene `SensitiveTextTests`. Reserva: el smoke se leyó; VS Code lo ejecutó el 7 dic (26 comprobaciones en verde, ver el historial al final)
- [x] Servicio de emisión en C#: consulta antes de emitir, validación y pruebas (`RequestValidatorTests`, `IssuePolicyServiceTests`, `IssuingEndpointTests`, `LegacyIssuerClientTests`, `SensitiveTextTests`, `SharedValidationRulesTests`)
- [x] Consola: `strict: true`, sin `any`, y tipos derivados del contrato con Zod (`shared/contract.ts` usa `z.infer`, validado en ejecución)
- [x] Consola: filtros y búsqueda por estado y placa exacta (`filters.ts`), línea de tiempo (`order-detail.tsx`), acciones con confirmación y motivo (`order-actions.tsx`), operador registrado (smoke caso 5) y SSE con `EventSource` (`use-order-stream.ts`)
- [x] Simulador: modo de caída del emisor, `TIMEOUT_BUT_ISSUED`, `duplicateRate` configurable por `POST /chaos`, cotizador con 5 % de error por defecto y latencia configurable
- [~] Simulador: 5 % de formato inválido. Hecho el 7 dic (commit `721d165`): `psp.invalidRate` (webhook corrupto firmado sobre los bytes enviados) y `quoter.invalidRate` (200 con cuerpo cortado; el cliente del orquestador ya lo trata como ilegible, con prueba). Pruebas de Go en verde y cobertura del simulador de 68,0 % a 69,0 %. Reserva: se verificó con pruebas unitarias y leyendo `handler.go` (400 antes de procesar); no se corrió de punta a punta con el perfil activo
- [~] Simulador: duplicados al 10 %. Disponible en el perfil opcional `CHAOS_PROFILE=annex-b` (commits `721d165` y `aec215d`); el valor por defecto sigue en 0 para no romper el smoke. Se declara en "Decisiones y renuncias"
- [~] Simulador: latencia del cotizador de 100 ms a 3 s en el perfil `annex-b` (por defecto sigue en 50 a 300 ms). El timeout del emisor no se baja a 8 s: el orquestador espera 10 s (ADR-0005), así que se activa a pedido con `POST /chaos` y `TIMEOUT_BUT_ISSUED`. Declarado en "Decisiones y renuncias"
- [~] `./start.sh` levanta todo con un comando: el script valida Docker y `.env`, y el compose tiene `healthcheck` y `depends_on: service_healthy` en los servicios; no se ejecutó hoy. **Antes del video, correrlo en limpio** en tu equipo
- [x] Diseño coherente con 10.000 órdenes al día y picos de 50 rps (arc42 §10: unos 0,12 rps de media y picos de 50 rps)
- [~] Historial de commits real e incremental: 185 commits del 3 al 7 dic, con mensajes descriptivos y ninguno "initial commit"; **sigue abierto** hasta el último commit y debe revisarse al cierre
- [x] Bonus pruebas de contrato (+3): `tests/contract/validation-cases.json` lo consumen las pruebas de Go (`order_request_test.go`) y de C# (`SharedValidationRulesTests.cs`)
- [?] Bonus CI verde en el proyecto propio (+3): se vio la ejecución #123 en verde; reconfirmar tras el último merge. Pruebas de carga o de caos: no hechas (`tests/chaos` solo tiene un README)

## B. Bloque 2: code review (25 %), no se entrega

**No se entrega** (decisión del 7 dic 2026, 09:57). Declarado en «Decisiones y renuncias», README §7 y la carpeta. Los ítems siguientes quedan sin hacer a propósito: no son pendientes. Carpeta: `/review/README.md`. En Azure Boards figuran en estado Removed con la etiqueta `no-se-entrega` (consulta compartida «No se entrega (foco 2)» y mosaicos del dashboard).

- [ ] Fork de los 3 repos y SHA exacto de cada uno (`git rev-parse HEAD`)
- [ ] Informe: tabla por repo con la plantilla del Anexo C (ID, severidad, repo y SHA, archivo y línea, evidencia, impacto en negocio, recomendación, esfuerzo)
- [ ] Mínimo 6 hallazgos por repo, al menos 2 arquitectónicos o de seguridad, y distinguir lo razonable en un ejemplo pero inaceptable en producción
- [ ] Comparación transversal de los 3 stacks (el enunciado la valora)
- [ ] **Un** PR real en el fork de **uno** de los tres, que corrija los 2 o 3 hallazgos más graves, con pruebas que fallen antes y pasen después. Nunca contra el repo original
- [ ] Mensaje al desarrollador, máximo 250 palabras
- [ ] Puertas de calidad en ese fork: linter y workflow de GitHub Actions con enlace a una ejecución verde
- [ ] Checklist de PR (máximo 2 páginas) y propuesta de Definition of Done
- [ ] Filtro técnico para un senior fullstack (§5.4, máximo 1 página): ejercicio, señales a favor y en contra, cómo evaluar a quien usó IA, qué no vale la pena evaluar
- [ ] Citar las licencias de los repos revisados

## C. Bloque 3: móvil (10 %), no se entrega

**No se entrega** (decisión del 7 dic 2026, 09:57). Declarado en «Decisiones y renuncias», README §7 y la carpeta. Los ítems siguientes quedan sin hacer a propósito: no son pendientes. Carpeta: `/mobile/README.md`; README §5.

- [ ] Memorando de máximo 2 páginas sobre `mauron85/react-native-background-geolocation`: ¿se adopta?, alternativas con costo total (licencia comercial y mantener un fork), recomendación y condiciones de reversa, con evidencia del repo
- [ ] README §5: offline first (lote, compresión, backpressure, idempotencia en servidor)
- [ ] README §5: batería (Android y iOS, y producto)
- [ ] README §5: consumo de datos por vehículo con supuestos, contra el tope de 20 MB al mes
- [ ] README §5: distribución y permisos (Google Play, OTA contra tiendas)
- [ ] Prototipo React Native (opcional, +5): solo si sobra tiempo
- [ ] Declarar en `mobile/README.md` lo que se haga o no se haga

## D. Bloque 4: AWS, costos y operación (12 %)

El enunciado pide que esté **en el README** con diagrama. Hecho el 7 dic: README §4.1 con diagrama Mermaid y los siete puntos, que enlazan a `docs/operacion/` (wiki primero, luego el repo).

- [x] Arquitectura objetivo en AWS (ECS Fargate, RDS Multi-AZ, ALB con WAF) en `docs/operacion/operacion-en-aws.md`
- [x] Razonamiento de las alternativas (EKS o Lambda; SQS, SNS o EventBridge; Aurora o DynamoDB; API Gateway o ALB): sección 1.1 de Operación en AWS. Dato verificado en fuente oficial: el plano de control de EKS cuesta USD 0,10 por clúster-hora; el ALB cierra la conexión inactiva a los 60 s y el orquestador envía una línea de vida cada 15 s (`main.go`, `streamHeartbeat`)
- [x] Fragmento de IaC real: `infra/terraform` (RDS y llave KMS), `terraform validate` pasado el 7 dic, no aplicado
- [x] Secretos y configuración (`docs/seguridad/secretos-y-configuracion.md`: variables por servicio, rotación y Secrets Manager)
- [x] 3 SLI con SLO y alertas (`operacion-en-aws.md` §2). Reservas: los umbrales de alerta son una propuesta y el runbook sigue pendiente
- [x] Alertas que deliberadamente **no** se disparan, y por qué (sección 2.1: 7 señales, con dónde se ven). Reserva escrita: una orden en REFUND_REQUIRED no avisa y el aviso por antigüedad queda para el runbook
- [x] Estimación de costo: USD 4.045,75 al año (`docs/operacion/costo-anual-aws.md`); la suma de las 13 líneas se recalculó el 7 dic
- [x] Línea mensual con supuestos: USD 337,15 al mes (4.045,75 entre 12), con columna mensual por línea
- [x] Primera partida de costo que se dispara al crecer 10 veces: los logs de CloudWatch (19 veces); el ALB sube más en dinero; cómputo y base de datos dependen de pruebas de carga, que no se hicieron. Total a 10 veces con las cuatro partidas que escalan con el tráfico: unos USD 5.896,87 al año
- [x] Primer cuello de botella: el emisor legado (`operacion-en-aws.md` §3), con cómo se detecta antes que el cliente (edad del mensaje más antiguo del outbox; el umbral de 2,5 minutos es propuesta)
- [x] Consistencia y borrado: base, copias de seguridad, caché (no hay) y almacenamiento analítico (no se construye; regla de diseño) con cuadro de rezagos, en la sección 4. Reserva: `DELETION_REQUESTS` solo guarda `document_hash`; las solicitudes por placa pedirían `plate_hash` (cambio de modelo, no hecho)
- [~] Integrar o enlazar todo lo anterior en una sección del README, con el diagrama: hecho en README §4.1; **falta ver el diagrama Mermaid renderizado en GitHub** (no hay `mmdc` en este equipo), y el nombre exacto del bloque 4 no se reordena (el README conserva el orden exigido)

## E. Bloque 5: liderazgo (15 %), no se entrega

**No se entrega** (decisión del 7 dic 2026, 09:57). Declarado en «Decisiones y renuncias», README §7 y la carpeta. Los ítems siguientes quedan sin hacer a propósito: no son pendientes. Carpeta: `/lead/README.md`. Lo único hecho es la estimación (`docs/estimacion/`).

- [ ] Plan de 30, 60 y 90 días para 8 personas (2 senior, 4 semi senior, 2 practicantes; Go, C# y dos frontends Next.js), con lo que se mide desde el día 1
- [ ] ADR real: estandarizar en un lenguaje, mantener ambos o regla de asignación (contexto, opciones, decisión, consecuencias, criterios de reversa)
- [ ] Conversación difícil con el senior que entrega sin pruebas, y con negocio: máximo 300 palabras en total
- [ ] Métricas de ingeniería (DORA u otras), cómo se obtienen y el riesgo de optimizarlas en vacío
- [ ] Deuda técnica: cómo se hace visible y financiable, con un ejemplo en dinero o riesgo
- [~] Estimación del Bloque 1 con equipo de 5, rango y 3 supuestos: ya existe `docs/estimacion/P-22-estimacion-rango-y-supuestos.xlsx`; falta llevarla a `lead/README.md`

## F. Bloque 6: reporte de IA (8 %) en el README §6

- [x] 6.1 Herramientas: actualizada (chat de DevCore, Azure DevOps, navegador integrado, VS Code desde el 6 dic y draw.io)
- [x] 6.2 Bitácora: 5 prompts **completos, tal como los escribiste** (las 5 auditorías, texto literal en `docs/ia/prompts-literales.md`) y filas hasta el 7 dic
- [x] 6.3 La alucinación: 6 casos (los 3 anteriores y PR #53 con cuerpo de ejemplo, "hotspot" de SonarCloud inexistente, `docker run` con el entrypoint equivocado)
- [ ] 6.4 IA aplicada al code review: pasada de IA sobre un repo del Bloque 2 y comparación (qué vio la IA y tú no, al revés, y qué reportó mal). **No se hace**: depende del Bloque 2, que no se entrega; la sección 6.4 del README lo declara al inicio
- [x] 6.5 Política de uso de IA: unas 250 palabras, cabe en una página. Reserva: la regla 8 dice que la entrada que no se puede explicar se borra; hoy hay 13 en estudio (ver abajo)
- [~] Wiki "Registro de IA": 32 entradas. "Qué se pidió" de las entradas 22 a 27: no se conserva (Edgar no lo recuerda; está declarado en la página y no se rellenó de memoria); la 28 ya tiene su prompt. "¿Puedo explicarlo?" respondido el 7 dic: 19 en Sí y 13 **En estudio** (14 a 20 y 22 a 27, de las cuales 24 a 27 son el código). Pendiente: repasarlas con Claude y pasarlas a Sí antes de la entrega; las que no se puedan explicar se borran. El repo no tiene copia del registro

## G. Decisiones y renuncias (README §7, wiki, `docs/adr/decisiones-y-renuncias.md`)

- [x] Cabecera "Sincronizado" actualizada al 2026-12-07 (wiki primero, luego el repo)
- [x] ADR-0012 referenciado en "Decisiones tomadas", junto con el ADR-0004
- [x] Sección "Pendiente" depurada: el tope de 8 s y `X-Api-Key` pasaron a decididos; quedan solo la recalibración (P-15) y los valores provisionales del cotizador
- [x] Quitado "(propuesta)" de `POST /orders/{id}/actions`: decidido el 6 dic e implementado
- [x] Terraform: "validado el 7 dic, no aplicado", ahora también con la llave KMS
- [x] Renuncias reales agregadas a la wiki, al repo y al README: sin despliegue en AWS, sin pruebas de carga ni de caos sostenido, Anexo B del simulador solo como perfil opcional y los 21 SVG de la wiki sin re-exportar (evidencia: `docs/calidad/auditoria-tecnica-2026-12-06.md`, línea de verificación de diagramas)
- [x] Decisiones de calidad agregadas (sección propia): cobertura 60 % y 65 %, `staticcheck`, `govulncheck`, Dependabot sin saltos mayores de TypeScript, `SECURITY.md`, Node 26; cada una contrastada con `ci.yml`, `dependabot.yml`, `SECURITY.md` y `console/package.json`
- [x] README §7: tabla de renuncias ampliada (4 filas nuevas y reembolsos explicado) y "con más tiempo" con una línea nueva; §7 releído de corrido contra la wiki y sin contradicciones

## H. Video (5 %), obligatorio

- [ ] 10 a 15 min, YouTube "No listado", cámara encendida y voz propia
- [ ] Agenda: arquitectura y 2 decisiones (3 min), demo en vivo con compra exitosa y compra que falla y se recupera (4), hallazgo más importante del code review (3), decisión de la librería móvil (2), qué harías distinto con un mes y un equipo (2)
- [ ] Enlace en README §2
- [ ] Con el foco 2 fuera, propuesta (por confirmar con Edgar): la agenda se reduce a arquitectura y 2 decisiones, demo (compra exitosa y compra que falla y se recupera) y qué harías distinto con un mes y un equipo; decir en el video que el code review y la decisión móvil no se entregan

## I. Cierre y entrega

- [ ] Cerrar el historial de commits y reconfirmar el CI en verde tras el último merge
- [~] CI: los tests de Go que usan PostgreSQL no corrían (faltaba `TEST_DATABASE_URL`). Verificado el 7 dic con PostgreSQL 17 local: 372 pruebas pasan, 0 fallan, 0 omitidas, cobertura del orquestador 82,8 % con base de datos y 61,1 % sin ella. Decidido el 7 dic: se agregó el servicio al job de Go (`ci.yml`, commit `a5b6519`, ya en la rama); **falta ver la primera ejecución en verde en el PR**, y la estrategia de pruebas ya lo refleja
- [~] Correr `./start.sh` en limpio en tu equipo antes de grabar el video. El smoke e2e ya se ejecutó el 7 dic (26 comprobaciones en verde, sin `CHAOS_PROFILE`); `annex-b` no se debe usar con el smoke
- [~] Colección Postman (`tests/postman/e2e-collection.postman_collection.json` y `local.postman_environment.json`): generada por VS Code el 7 dic, 3 carpetas y 33 requests. Edgar reporta que con el sistema levantado newman pasa 75 aserciones sin fallos (carpetas por separado: 18, 26 y 31). Revisados los archivos: las variables `api_key`, `webhook_secret`, `operator_username` y `operator_password` van vacías. Reserva: la ejecución no la vi yo; falta revisar el contenido contra el código y versionarla (aún no tiene commit)
- [ ] README en el orden exigido: levantar, video, diagrama, decisiones técnicas, móvil, reporte de IA, decisiones y renuncias
- [x] `CHANGELOG.md` revisado contra el 6 y 7 dic: corregido el conteo del smoke y agregadas las entradas del 7 dic (7 dic)
- [x] P-24 (README maestro y ADR) en Azure Boards: se dejó en Committed con un comentario que corrige el del 4 dic y lista lo pendiente (7 dic, opción A)
- [~] Cerrar épicas E1 a E3 y features F1 a F9: hechos E1, E2 y F1 a F8 (Done, 7 dic). Siguen abiertos E3 y F9 porque P-24 está en Committed hasta que el README quede completo. F13 y A-19 (Reporte de IA) pasaron a E3 con la etiqueta foco-1
- [x] Azure Boards refleja el foco 2 como no entregado (7 dic, 10:28): E4, F10, F11, F12 y 17 PBIs en Removed con la etiqueta `no-se-entrega` y un comentario de la decisión (A-14 queda en Done); consulta compartida «No se entrega (foco 2)» (21 elementos) y dos mosaicos en el dashboard «policy-sale · Avance y backlog»
- [x] Informe de auditoría técnica: última línea actualizada (`review/`, `lead/`, `mobile/` y arquitectura móvil declarados como no entregados; el video sigue pendiente)
- [ ] Revisión final contra los descalificadores: código que no puedas explicar, PR contra un repo de terceros, hallazgos inventados, entrega sin video
- [ ] `main` actualizado en GitHub y en Azure; no publicar el enunciado
- [ ] Entrega a las 9:00

## J. Después de entregar (no bloquea)

- [ ] 7 PRs de Dependabot (#54 a #58, #60 a #62)
- [ ] SonarCloud: el análisis falla, causa sin confirmar
- [ ] Limpieza de `C:\c`, `C:\tmp`, archivos `.tgz` y `C:\dev\ps-prueba`
- [ ] Re-exportar los 21 SVG de la wiki
- [ ] Pruebas de carga (bonus +3)

## Orden de trabajo acordado

1. G y F (documentación ya definida), en un solo PR con la wiki primero.
2. D (huecos del Bloque 4); el simulador (A) ya se implementó como perfil opcional; la re-verificación de los `[?]` ya se hizo, con tope a las 02:45.
3. B, E, C y F-6.4: fuera de la entrega por decisión del 7 dic, 09:57 (se declaran, no se hacen).
4. H, I.

## Historial de este inventario

- 7 dic 2026, 01:55: creado a partir del PDF del enunciado, la wiki y el repositorio. Correcciones respecto de listas previas de la sesión: el PR del Bloque 2 es uno solo en un solo fork; se agregó el filtro para contratar un senior (§5.4); el Bloque 4 debe estar en el README.
- 7 dic 2026, 02:15: se detectó que ítems como "historial de commits" se habían marcado como hechos sin verificar. Se introdujo la marca `[?]` y se revisó cada `[x]` contra el repositorio: 10 de 20 quedaron verificados.
- 7 dic 2026, 02:40: segunda pasada sobre los 10 ítems restantes (código, pruebas y scripts leídos, nada ejecutado). Hallazgos nuevos: el CI no corre las pruebas de Go que usan PostgreSQL; el simulador tiene por defecto latencia de 50 a 300 ms (Anexo B: 100 ms a 3 s) y duplicados en 0.
- 7 dic 2026, mañana: VS Code implementó el perfil `annex-b` (commits `721d165`, `aec215d`, `c5edd48`) y ejecutó pruebas reales: simulador con `gofmt`, `go vet`, `staticcheck` y `go test -race` en verde, cobertura de 68,0 % a 69,0 %; orquestador con `go vet` y `go test -race` en verde; smoke e2e con 26 comprobaciones en verde; `GET /chaos` con `CHAOS_PROFILE=annex-b` devuelve los valores del perfil. Con PostgreSQL 17 local, 372 pruebas del orquestador pasan (cobertura 82,8 %). Corrección: el smoke tiene 8 casos y un paso final de trazabilidad, no 9 casos. Una corrida de `orders/domain` falló solo porque se montó únicamente `orchestrator/` (la prueba lee `tests/contract/`); con la raíz del repo pasa. No verificado: el rechazo del webhook corrupto de punta a punta con `annex-b` activo y la recuperación por reconciliación (leídos en código y ADR-0005).
- 7 dic 2026, mañana: bloque G hecho (wiki primero, luego `docs/adr/decisiones-y-renuncias.md` y README §7). Cada afirmación nueva se contrastó con el repo: `ci.yml` (umbrales 60 y 65, `staticcheck` v0.8.2, `govulncheck` v1.9.0, Node 26), `dependabot.yml`, `SECURITY.md`, `infra/terraform` (RDS y KMS), migración 0001 (`numeric(14,2)`) y ADR-0003 y ADR-0012. Los 21 SVG se agregaron como renuncia después de hallar la evidencia en el informe de auditoría. Bloque G cerrado.
- 7 dic 2026, mañana: bloque F cerrado salvo 6.4: 5 prompts literales, 6 casos de alucinación, herramientas actualizadas y Registro de IA con "¿Puedo explicarlo?" respondido (18 Sí y 13 En estudio) y "Qué se pidió" de 22 a 27 declarado como no conservado.
- 7 dic 2026, mañana: bloque D cerrado salvo la vista del diagrama en GitHub. Wiki primero (Operación en AWS y Costo anual en AWS), luego el espejo en `docs/operacion/` y README §4.1. Cuentas verificadas con código: las 13 líneas del costo suman 4.045,75; el mes da 337,15; las cuatro partidas a 10 veces suman +1.851,12 (total 5.896,87). Datos externos contrastados con la fuente oficial: EKS USD 0,10 por clúster-hora y tiempo de inactividad del ALB de 60 s. Hallazgo: una orden en REFUND_REQUIRED no tiene aviso y depende de que alguien mire la consola; queda declarado.
- 7 dic 2026, 09:57: Edgar decide no entregar el foco 2 (Bloques 2, 3 y 5 y la parte 6.4). Se declara en la wiki (Decisiones y renuncias), en el README (§5, §6.4, §7 y tabla de componentes) y en `review/`, `lead/` y `mobile/`. Boards: E1, E2 y F1 a F8 en Done; P-24 en Committed con comentario. Corrección de paso: la nota de cobertura en renuncias decía que se medía sin base de datos y ya no es así.
- 7 dic 2026, 10:28: Registro de IA con 32 entradas (la 32, "¿Puedo explicarlo?", respondida: 19 Sí y 13 En estudio). Boards declara el foco 2 como no entregado (Removed, etiqueta `no-se-entrega`, comentarios, consulta y mosaicos del dashboard); F13 y A-19 (Reporte de IA) pasan a foco-1. VS Code genera la colección Postman (75 aserciones en verde según su reporte, sin commit).
