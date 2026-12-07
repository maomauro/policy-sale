# Inventario de entrega

> Fuente: wiki del proyecto, página `/Proceso/Inventario-de-entrega`. Sincronizado el 2026-12-07. La wiki es la fuente única: se edita allí y se copia aquí.

Lista única de lo que exige la prueba y su estado real, contrastada el 7 dic 2026 (01:55, hora Colombia) con el PDF del enunciado, la wiki y el repositorio. Entrega: lunes 7 dic 2026, 9:00 a. m. Se actualiza al cerrar cada ítem: aquí se lleva el registro de todo.

Marcas: `[x]` hecho y verificado · `[ ]` pendiente · `[~]` parcial.

## A. Bloque 1: integración de negocio (25 %), código

- [x] Orquestador en Go: `POST /orders` con `Idempotency-Key`, máquina de estados persistida, ramas FAILED y REFUND_REQUIRED
- [x] `POST /webhooks/payments` con firma HMAC, idempotencia y eventos fuera de orden
- [x] Reintentos con backoff y jitter, DLQ, circuit breaker hacia el emisor, outbox
- [x] Job de reconciliación con consulta por referencia externa antes de reintentar
- [x] REFUND_REQUIRED visible para operaciones, sin reembolso automático, explicado en el README (§7)
- [x] Correlation-id en todos los saltos y sin datos sensibles en claro en los logs
- [x] Servicio de emisión en C#: contrato limpio, errores ocultos en HTTP 200 convertidos, idempotente, pruebas unitarias
- [x] Consola en Next.js, React y TypeScript estricto: lista con filtros, detalle con línea de tiempo, acciones con confirmación y operador registrado, SSE
- [x] Simulador: webhooks duplicados, latencias, timeout del emisor "pero sí emitió", ventana de caída total
- [ ] Simulador: 5 % de peticiones con formato inválido
- [ ] Simulador: duplicados al 10 % **por defecto**
- [ ] Simulador: valores del Anexo B (cotizador 500 en ~5 % y latencia de 100 ms a 3 s; emisor con timeout de 8 s) o declararlos en "Decisiones y renuncias"
- [x] `./start.sh` levanta servicios, base, consola y simulador
- [x] Diseño coherente con 10.000 órdenes al día y picos de 50 rps (arc42 §10)
- [x] Historial de commits real e incremental
- [x] Bonus: CI verde en el proyecto propio (+3) y pruebas de contrato con evidencia (+3, `tests/contract/`); pruebas de carga: no hechas

## B. Bloque 2: code review (25 %), sin empezar

Todo en `/review/README.md` (hoy dice "Pendiente").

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

## C. Bloque 3: móvil (10 %), sin empezar

- [ ] Memorando de máximo 2 páginas sobre `mauron85/react-native-background-geolocation`: ¿se adopta?, alternativas con costo total (licencia comercial y mantener un fork), recomendación y condiciones de reversa, con evidencia del repo
- [ ] README §5: offline first (lote, compresión, backpressure, idempotencia en servidor)
- [ ] README §5: batería (Android y iOS, y producto)
- [ ] README §5: consumo de datos por vehículo con supuestos, contra el tope de 20 MB al mes
- [ ] README §5: distribución y permisos (Google Play, OTA contra tiendas)
- [ ] Prototipo React Native (opcional, +5): solo si sobra tiempo
- [ ] Declarar en `mobile/README.md` lo que se haga o no se haga

## D. Bloque 4: AWS, costos y operación (12 %)

El enunciado pide que esté **en el README** con diagrama. Hoy vive en `docs/operacion/` y el README no lo contiene ni lo enlaza como sección.

- [x] Arquitectura objetivo en AWS (ECS Fargate, RDS Multi-AZ, ALB con WAF) en `docs/operacion/operacion-en-aws.md`
- [ ] Razonamiento de las alternativas (EKS o Lambda; SQS, SNS o EventBridge; Aurora o DynamoDB; API Gateway o ALB): por qué no
- [x] Fragmento de IaC real: `infra/terraform` (RDS), `terraform validate` pasado el 7 dic, no aplicado
- [x] Secretos y configuración (`docs/seguridad/secretos-y-configuracion.md`)
- [x] 3 SLI con SLO y alertas
- [ ] Alertas que deliberadamente **no** se disparan, y por qué
- [x] Estimación de costo: USD 4.045,75 al año (`docs/operacion/costo-anual-aws.md`)
- [ ] Línea mensual con supuestos (≈ USD 337 al mes) que pide el enunciado
- [ ] Primera partida de costo que se dispara al crecer 10 veces
- [x] Primer cuello de botella: el emisor legado
- [~] Consistencia y borrado: base y copias de seguridad cubiertas; faltan caché y almacenamiento analítico y el rezago
- [ ] Integrar o enlazar todo lo anterior en una sección del README, con el diagrama

## E. Bloque 5: liderazgo (15 %), sin empezar

Todo en `/lead/README.md` (hoy dice "Pendiente"). Respuestas cortas y específicas.

- [ ] Plan de 30, 60 y 90 días para 8 personas (2 senior, 4 semi senior, 2 practicantes; Go, C# y dos frontends Next.js), con lo que se mide desde el día 1
- [ ] ADR real: estandarizar en un lenguaje, mantener ambos o regla de asignación (contexto, opciones, decisión, consecuencias, criterios de reversa)
- [ ] Conversación difícil con el senior que entrega sin pruebas, y con negocio: máximo 300 palabras en total
- [ ] Métricas de ingeniería (DORA u otras), cómo se obtienen y el riesgo de optimizarlas en vacío
- [ ] Deuda técnica: cómo se hace visible y financiable, con un ejemplo en dinero o riesgo
- [~] Estimación del Bloque 1 con equipo de 5, rango y 3 supuestos: ya existe `docs/estimacion/P-22-estimacion-rango-y-supuestos.xlsx`; falta llevarla a `lead/README.md`

## F. Bloque 6: reporte de IA (8 %) en el README §6

- [~] 6.1 Herramientas: desactualizada (dice "un único chat"; falta VS Code y draw.io)
- [~] 6.2 Bitácora: al menos 5 prompts **completos, tal como los escribiste**; hay 4 literales (las auditorías) y llega hasta el 5 dic
- [~] 6.3 La alucinación: hay 3 casos; agregar los 3 de esta sesión (PR #53 con cuerpo de ejemplo, "hotspot" de SonarCloud inexistente, `docker run` con el entrypoint equivocado)
- [ ] 6.4 IA aplicada al code review: pasada de IA sobre un repo del Bloque 2 y comparación (qué vio la IA y tú no, al revés, y qué reportó mal). Depende de B
- [x] 6.5 Política de uso de IA (una página)
- [~] Wiki "Registro de IA": 31 entradas; faltan "Qué se pidió" de las entradas 22 a 28 y confirmar "¿Puedo explicarlo?" en las 31

## G. Decisiones y renuncias (README §7, wiki, `docs/adr/decisiones-y-renuncias.md`)

- [ ] Cabecera "Sincronizado el 2026-12-06": actualizar
- [ ] Referenciar el ADR-0012 (dependencias entre dominios): hoy 0 menciones
- [ ] Vaciar la sección "Pendiente" vencida (el tope de 8 s de `POST /orders` y `X-Api-Key` ya están decididos en los contratos)
- [ ] Quitar "(propuesta)" de `POST /orders/{id}/actions`: ya está implementado
- [ ] Terraform: "validado el 7 dic, no aplicado"
- [ ] Renuncias reales: sin despliegue en AWS, sin pruebas de carga, simulador sin el 5 % inválido ni el Anexo B, 21 SVG de la wiki sin re-exportar
- [ ] Decisiones de calidad: cobertura 60 % y 65 %, `staticcheck`, `govulncheck`, Dependabot sin saltos mayores de TypeScript, `SECURITY.md`, Node 26
- [ ] README §7: replicar y ajustar "Qué se haría con más tiempo"

## H. Video (5 %), obligatorio

- [ ] 10 a 15 min, YouTube "No listado", cámara encendida y voz propia
- [ ] Agenda: arquitectura y 2 decisiones (3 min), demo en vivo con compra exitosa y compra que falla y se recupera (4), hallazgo más importante del code review (3), decisión de la librería móvil (2), qué harías distinto con un mes y un equipo (2)
- [ ] Enlace en README §2

## I. Cierre y entrega

- [ ] README en el orden exigido: levantar, video, diagrama, decisiones técnicas, móvil, reporte de IA, decisiones y renuncias
- [ ] `CHANGELOG.md` revisado contra el 6 y 7 dic
- [ ] P-24 (README maestro y ADR) en Azure Boards: decidir A (dejar Committed con comentario) o B (cerrar)
- [ ] Cerrar épicas E1 a E3 y features F1 a F9
- [ ] Informe de auditoría técnica: actualizar la última línea (entregar o declarar `review/`, `lead/`, `mobile/`, video y arquitectura móvil)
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
2. D y A (huecos del Bloque 4 y del simulador), con tope a las 02:45.
3. B, E, C y F-6.4, en ese orden, a partir de las 02:45.
4. H, I.

## Historial de este inventario

- 7 dic 2026, 01:55: creado a partir del PDF del enunciado, la wiki y el repositorio. Correcciones respecto de listas previas de la sesión: el PR del Bloque 2 es uno solo en un solo fork; se agregó el filtro para contratar un senior (§5.4); el Bloque 4 debe estar en el README.
