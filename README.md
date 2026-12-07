# policy-sale

Plataforma de venta de pólizas de seguro de vehículos: cotización, pago y emisión, con orquestación resiliente. Una orden no se pierde ni se duplica aunque los terceros fallen.

> Estado: los cuatro servicios (orquestador, emisión, simulador y consola) están en `main`, con el CI en verde y una prueba de punta a punta. Pendiente: el video (§2). No se entregan, por decisión del 7 dic 2026 y declarados en [§7](docs/adr/decisiones-y-renuncias.md#entregables-del-enunciado-que-no-se-entregan): la arquitectura móvil (§5) y los entregables de `review/`, `lead/` y `mobile/`.

## 1. Cómo levantar todo en un comando

Requisitos: Docker con Compose v2 y bash (Linux o macOS; en Windows, Git Bash o WSL).

```bash
./start.sh
```

La primera vez crea `.env` con secretos aleatorios generados en tu máquina (no se sube al repositorio), construye las imágenes y levanta PostgreSQL, el simulador, el servicio de emisión, el orquestador y la consola. Tarda unos minutos mientras se construyen las imágenes. Si `.env` ya existe, no lo toca. Cualquier argumento pasa a `docker compose up` (por ejemplo `./start.sh -d` para dejarlo en segundo plano).

| Qué | Dónde |
|---|---|
| Consola de operaciones | <http://localhost:3000>. El usuario y la contraseña del operador los imprime `start.sh` la primera vez y quedan en `.env` (`SEED_OPERATOR_USERNAME` y `SEED_OPERATOR_PASSWORD`) |
| API del orquestador | <http://localhost:8080> |
| Panel de caos del simulador | <http://localhost:8081/chaos> (solo desde tu máquina) |

**Probar una venta.** Crea una orden como lo haría el canal de venta; aparece en la consola y avanza sola hasta emitida:

```bash
curl -s -X POST http://localhost:8080/orders \
  -H "X-Api-Key: $(grep '^CHANNEL_API_KEY=' .env | cut -d= -f2-)" \
  -H "Idempotency-Key: demo-1" -H "Content-Type: application/json" \
  -d '{"plate":"ABC123","document":"1020304050","vehicleYear":2020,"vehicleType":"CAR","cityCode":"11001"}'
```

**Provocar fallos.** El simulador acepta cambios parciales de su configuración. Con esto la pasarela rechaza los pagos: crea otra orden con una `Idempotency-Key` distinta (con la misma clave la API devuelve la orden anterior) y termina en `FAILED`:

```bash
curl -s -X POST http://localhost:8081/chaos -H "Content-Type: application/json" -d '{"psp":{"outcome":"REJECTED"}}'
curl -s -X POST http://localhost:8081/chaos/reset   # vuelve al camino feliz
```

**Apagar.** `docker compose down` conserva los datos; `docker compose down -v` los borra.

**Si el orquestador no arranca con `password authentication failed`.** Postgres fija su contraseña al crear el volumen de datos. Si ya existía uno de una corrida anterior con otro `.env`, la contraseña nueva no coincide. Se resuelve con `docker compose down -v && ./start.sh` (borra los datos locales).

**Sin el script.** Es equivalente: `cp .env.example .env`, completar los valores sin rellenar (cómo generar cada uno: [Secretos y configuración](docs/seguridad/secretos-y-configuracion.md)) y `docker compose up --build`.

## 2. Video de sustentación

Pendiente.

## 3. Diagrama de arquitectura

Vista de contenedores (C4, nivel 2). Los diagramas completos (contexto, componentes, procesos, datos y secuencias) están en [`docs/architecture.md`](docs/architecture.md), con su fuente editable en [`docs/diagramas/`](docs/diagramas/).

```mermaid
flowchart LR
    OP([Operador]) --> CON[Consola<br/>Next.js]
    CON --> ORQ[Orquestador<br/>Go]
    ORQ --> DB[(PostgreSQL<br/>órdenes y outbox)]
    ORQ --> ISS[Servicio de emisión<br/>C# · capa anticorrupción]
    ORQ --> COT[Cotizador<br/>simulado]
    ORQ --> PSP[Pasarela de pagos<br/>simulada]
    PSP -. webhook firmado .-> ORQ
    ISS --> LEG[Emisor legado<br/>simulado]
```

El orquestador es el único dueño del estado de la orden y de las reglas de dominio. El servicio de emisión solo traduce y valida frente al emisor legado. Los terceros se reemplazan por simuladores en Go con inyección de caos. Ver [arc42](docs/arc42/arc42.md).

## 4. Decisiones técnicas y por qué

Las decisiones se registran como ADR en [`docs/adr/`](docs/adr/).

Resumen de la arquitectura: hexagonal (puertos y adaptadores) con Screaming Architecture; cada servicio se organiza por dominio y, dentro de cada dominio, `domain`, `application` y `adapters`.

### 4.1 Arquitectura en AWS, costos y operación

Es un **diseño**: no hay nada desplegado en AWS. Detalle y fuentes en [`docs/operacion/operacion-en-aws.md`](docs/operacion/operacion-en-aws.md) y [`docs/operacion/costo-anual-aws.md`](docs/operacion/costo-anual-aws.md).

```mermaid
flowchart LR
    U([Canal de venta y operador]) --> WAF[WAF]
    WAF --> ALB[ALB<br/>subredes públicas, 2 zonas]
    ALB --> ORQ
    ALB --> CON
    subgraph VPC["VPC us-east-1: tareas y base en subredes privadas, 2 zonas"]
        ORQ[Orquestador<br/>ECS Fargate, 2 tareas]
        CON[Consola<br/>ECS Fargate, 2 tareas]
        ORQ --> ISS[Servicio de emisión<br/>ECS Fargate, 2 tareas]
        ORQ --> RDS[(RDS PostgreSQL<br/>Multi-AZ, KMS)]
    end
    ISS --> NAT[NAT Gateway<br/>una por zona]
    ORQ --> NAT
    NAT --> LEG([Emisor legado, cotizador y pasarela])
    PSP([Pasarela]) -. webhook firmado .-> WAF
    ORQ -.-> SM[Secrets Manager]
    ORQ -.-> CW[CloudWatch] --> SNS[SNS: correo]
```

1. **Qué y por qué no lo otro.** ECS Fargate (no EKS: el plano de control cuesta unos USD 876 al año; no Lambda: el flujo en vivo y el relay necesitan procesos y conexiones largas). Outbox en PostgreSQL (no SQS, SNS ni EventBridge: estado y evento deben guardarse juntos y hay un solo consumidor). RDS PostgreSQL Multi-AZ (no Aurora ni DynamoDB: el modelo es relacional y transaccional, y a 0,12 rps de media no hace falta más). ALB con WAF (no API Gateway: un solo canal de venta y una conexión larga para el flujo en vivo). El razonamiento completo está en la [sección 1.1](docs/operacion/operacion-en-aws.md#11-por-qué-estas-opciones-y-no-las-otras).
2. **Infraestructura como código.** [`infra/terraform/`](infra/terraform/) define la base de datos (RDS y su llave KMS). `terraform validate` pasa; no se aplicó.
3. **Secretos y rotación.** Secrets Manager y KMS; variables por servicio y rotación en [`docs/seguridad/secretos-y-configuracion.md`](docs/seguridad/secretos-y-configuracion.md).
4. **Observabilidad.** Tres SLO: disponibilidad de `POST /orders` 99,9 %; de PAID a ISSUED en menos de 5 minutos en el 99 % de las órdenes; cero órdenes atascadas más de 30 minutos. Las alertas críticas y de aviso, y las que **deliberadamente no** se disparan (CPU de una tarea, un reintento, el circuit breaker abierto, una orden en REFUND_REQUIRED, webhooks duplicados) están en las secciones [2](docs/operacion/operacion-en-aws.md#2-sli-slo-y-alertas) y [2.1](docs/operacion/operacion-en-aws.md#21-alertas-que-deliberadamente-no-se-disparan).
5. **Costo.** USD 337,15 al mes, USD 4.045,75 al año, con supuestos explícitos y sin pruebas de carga. Al crecer 10 veces, la primera partida que se dispara son los logs de CloudWatch (19 veces, unos USD 540 más al año); el cómputo y la base de datos pueden dar un salto mayor, pero solo se sabe con pruebas de carga. Ver [Qué se dispara al crecer 10 veces](docs/operacion/costo-anual-aws.md#qué-se-dispara-al-crecer-10-veces).
6. **Qué se rompe primero.** El emisor legado: es lento y ambiguo en los timeouts, y toda orden pagada pasa por él. La API no depende de él (outbox) y lo que sufre es el SLO de emisión. Se detecta por la edad del mensaje más antiguo del outbox, que sube antes de que un cliente espere 5 minutos ([sección 3](docs/operacion/operacion-en-aws.md#3-cuello-de-botella-el-emisor-legado)).
7. **Consistencia y borrado (habeas data).** No hay caché ni almacenamiento analítico; si se agrega analítica, no recibe placa ni documento. El borrado se hace en PostgreSQL dentro del plazo de 15 días hábiles (Ley 1581 de 2012, art. 15) y las copias de seguridad expiran solas en un máximo de 7 días, con las solicitudes ya ejecutadas reaplicadas si se restaura. Cuadro de rezagos en la [sección 4](docs/operacion/operacion-en-aws.md#4-habeas-data-borrado-en-la-base-en-las-copias-de-seguridad-y-en-otros-almacenes).

## 5. Arquitectura móvil

No se entrega. Decisión del 7 dic 2026: el Bloque 3 (móvil) no se alcanza a hacer con la calidad que se pide. No hay memorando sobre `mauron85/react-native-background-geolocation` ni respuestas sobre offline first, batería, consumo de datos, distribución y permisos, y la librería no se recomienda ni se descarta. Ver [Entregables del enunciado que no se entregan](docs/adr/decisiones-y-renuncias.md#entregables-del-enunciado-que-no-se-entregan).

## 6. Reporte de IA

La bitácora completa de uso, con lo que se aceptó, cambió y descartó en cada caso, está en el registro de IA de la wiki del proyecto y se resume aquí.

### 6.1 Herramientas usadas y para qué

| Herramienta | Para qué |
|---|---|
| Claude, en el chat del proyecto DevCore (hasta el 5 dic fue el único lugar de trabajo) | Análisis del alcance, diseño de la arquitectura, borradores de ADR, arc42 y diagramas, estructura del repositorio, código de los servicios, redacción de commits y PR, y auditorías |
| Claude con acceso a Azure DevOps (desde ese mismo chat) | Crear y mantener el backlog, el plan, el tablero y la wiki, y validar enlaces y estados |
| Navegador integrado de Claude | Comprobar visualmente la wiki, los diagramas, GitHub, SonarCloud y el tablero |
| Claude en VS Code (sesión paralela, desde el 6 dic) | Cambios que se ejecutan en el equipo de Edgar: pruebas, el perfil de caos del simulador y la exportación de diagramas. Lo que reporta se contrasta con el repositorio antes de aceptarlo |
| draw.io (aplicación y línea de comandos) | Fuente editable de los diagramas (`policy-sale-diagramas.drawio`) y exportación a SVG |

Todo lo que genera la IA pasa por revisión antes de entrar: cada decisión de arquitectura la elige y la acepta una persona, y cada cambio llega por rama y pull request con CI en verde.

### 6.2 Bitácora de prompts

Los prompts que más pesaron en el proyecto, con lo que se aceptó, cambió o descartó en cada caso. El registro completo (una entrada por tema, con cómo se verificó cada una) está en la wiki, página Registro de IA.

| Fecha | Qué se pidió | Qué se aceptó, cambió o descartó |
|---|---|---|
| 1 a 2 dic | Analizar el documento de la evaluación: qué se desarrolla y qué se entrega | **Aceptado:** el mapa de bloques B1 a B6 y la separación entre lo que se construye y el contexto. **Descartado:** los extras que propuso la IA (página pública de documentación, login, despliegue en el VPS, Swagger o Postman, pruebas e2e) |
| 1 a 2 dic | Un diagrama de arquitectura de la solución | **Aceptado:** orquestador en Go, servicio de emisión en C#, consola en Next.js, simulador y PostgreSQL. **Cambiado:** el despliegue en el VPS pasó a ser un extra fuera del alcance |
| 1 a 2 dic | El modelo entidad-relación | **Cambiado:** la IA detectó que guardar solo el hash de placa y documento rompe los reintentos y la reconciliación, y propuso guardarlos cifrados, con hash para búsqueda y versión enmascarada. Edgar lo confirmó ([ADR-0007](docs/adr/0007-proteccion-de-placa-y-documento.md)) |
| 2 dic | El proceso en BPMN y los diagramas en draw.io | **Cambiado:** la IA entendió FAILED como pago rechazado; Edgar lo amplió a pago rechazado o cotización fallida |
| 3 dic | Construir los ADR 0001 a 0009 uno por uno, con opciones, pros y contras, decisión, consecuencias y criterios de reversión | **Aceptado:** las opciones y recomendaciones de la IA, con la elección y el estado de cada ADR a cargo de Edgar. **Cambiado:** Edgar corrigió el enfoque varias veces (títulos neutros hasta decidir, tres opciones realmente distintas en el ADR de estilo de código, borradores más cortos) |
| 4 dic | Cuatro auditorías de la documentación con prompts de rol: arquitecto de software senior, líder técnico, Product Owner y auditor independiente | **Aceptado:** la mayoría de los hallazgos, aplicados cada uno en su rama y pull request. **Descartado:** el documento de "primer día" y la comprobación automática entre la wiki y `docs/` |
| 4 dic | Revisar si se protege `main` (P-25) | **Aceptado:** no aplica con el plan actual, porque GitHub no aplica las reglas en repositorios privados de cuentas gratuitas; se cerró con criterio de reversión |
| 4 dic | Revisar las versiones base de los contenedores con las páginas oficiales | **Aceptado:** Go 1.27, .NET 10, Node 26 y PostgreSQL 17; se actualizaron los Dockerfile y el CI |
| 5 dic | Revisar si el modelo de datos tenía faltantes y cómo queda el flujo cuando el aviso de pago llega antes de que exista el pago | **Cambiado:** la IA propuso ligar el aviso al pago con un `payment_id` opcional; Edgar preguntó cómo lo resolvía el flujo y se cambió a ligarlo por `orderId` ([ADR-0011](docs/adr/0011-consistencia-del-circuito-de-pago.md)). **Descartado:** crear el pago por el outbox, porque obligaba a rehacer cuatro diagramas |
| 6 dic | Auditoría técnica del repositorio ya con código: archivos sobrantes, arquitectura, documentación y diagramas, deuda técnica e informe en `docs/calidad` (prompt 5) | **Aceptado:** el informe [`auditoria-tecnica-2026-12-06.md`](docs/calidad/auditoria-tecnica-2026-12-06.md), con 18 mejoras y un checklist de entrega. **Declarado por el informe:** lo que no pudo verificar (el CI en GitHub, la wiki y el tablero, el aspecto de los diagramas y `terraform validate`) |
| 6 a 7 dic | Atender el informe de la auditoría técnica en un solo pull request, sin dejar nada pendiente | **Aceptado:** CI con `staticcheck` y `govulncheck`, Dependabot, `SECURITY.md` y smoke con webhook duplicado y fuera de orden. **Cambiado:** el umbral de cobertura del simulador subió de 60 % a 65 % al medirlo (68,0 %). **Descartado:** re-exportar los otros 21 SVG de la wiki |
| 7 dic | El log en rojo del job `console` («typescript-eslint does not support TS 7.0») | **Aceptado:** la causa era un pull request de Dependabot (TypeScript 6.0.3 a 7.0.2); se cerró y se ignoran los saltos mayores de TypeScript |
| 7 dic | Validar contra el enunciado que no faltara nada de lo hecho | **Aceptado:** los huecos que halló en el Bloque 4 y en el simulador. **Cambiado:** el 10 % de duplicados y el 5 % de formato inválido quedaron como perfil opcional `annex-b`, no como valor por defecto, para que el smoke siga siendo predecible |

Los cinco prompts de auditoría los escribió Edgar: cuatro sobre la documentación (4 dic) y uno sobre el repositorio ya con código (6 dic). Los cuatro primeros siguen la misma estructura: rol, contexto, tarea, restricciones y formato de salida. Las restricciones son parte del prompt, por ejemplo "no inventes métricas, fechas ni autores" y "separa vacío real de decisión razonable". El quinto pide una auditoría técnica en cinco pasos: archivos sobrantes, arquitectura, documentación y diagramas, deuda técnica e informe en Markdown. El texto literal de los cinco, tal como se escribieron, está en [`docs/ia/prompts-literales.md`](docs/ia/prompts-literales.md) y en la wiki, página Auditorías de IA.

### 6.3 La alucinación

Casos reales de este proyecto en los que la IA se equivocó, y cómo se detectaron:

1. **Enlaces de la wiki que no funcionaban.** La IA validó los enlaces comparando las rutas con los guiones normalizados, y los dio por buenos. Al abrirlos en Azure DevOps, varios mostraban "Page does not exist", porque Azure resuelve las rutas de otra forma. Se detectó al hacer clic en los enlaces, no leyendo las rutas. Se corrigió renombrando las páginas y se verificó recorriendo todos los enlaces.
2. **Horas del plan "perdidas".** La IA afirmó que las horas planificadas se habían perdido en el tablero. No era cierto: estaban en las descripciones de las historias. Al restaurarlas, se vio que la estimación que la IA había puesto era inflada (76 h frente a unas 33 h reales). Se detectó al contrastar las descripciones con el campo de esfuerzo.
3. **Diagrama dado por huérfano.** La IA propuso eliminar un diagrama SVG como si no se usara, pero estaba incrustado en una página. Se detectó al comprobar las referencias antes de borrar; el diagrama se conservó y se actualizó.
4. **Pull request con el cuerpo de ejemplo.** Para abrir el PR #53 la IA dio un `gh pr create` con un `--body-file` de ejemplo; se ejecutó tal cual y el PR salió con ese cuerpo. Se detectó al ver el PR en GitHub y se corrigió con `gh pr edit`.
5. **Un «Security Hotspot» que no existía.** La IA dijo que había que corregir un hotspot de SonarCloud («To review: 1»). Al abrir la página no había ninguno: era el contador de un filtro, y el problema real era que el análisis se había cancelado.
6. **Terraform en Docker con el comando equivocado.** El primer `docker run` para validar el Terraform falló (`terraform has no command named "sh"`) porque la imagen oficial ya trae `terraform` como comando de entrada. Se corrigió con `--entrypoint sh` y se repitió la validación.

La lección común: la IA da por verificado lo que solo comprobó por texto, y entrega como definitivo lo que era un ejemplo o una hipótesis. Por eso cada cambio se valida por la vía que usará quien lo lea (abrir el enlace, mirar el tablero, correr el CI).

### 6.4 IA aplicada al code review

**No hay pasada de IA sobre un repositorio de terceros.** El Bloque 2 (code review) no se entrega (§7), así que falta la comparación de qué vio la IA y qué no en un repositorio ajeno. Lo que sigue es lo que sí se hizo: la IA aplicada a la documentación y a la auditoría del código propio, y el método que se seguiría con el código.

Hasta el 4 dic no había código de servicios, así que la IA se aplicó primero a revisar la documentación y el repositorio. De ese uso sale el método que se sigue con el código. El 6 dic se hizo una auditoría técnica de todo el repositorio ya con código: [`docs/calidad/auditoria-tecnica-2026-12-06.md`](docs/calidad/auditoria-tecnica-2026-12-06.md).

**Lo que se hizo (4 dic).** Cuatro auditorías, cada una con un prompt de rol propio:

- **Sin inventar.** Cada prompt prohíbe inventar datos y obliga a separar el vacío real de la decisión razonable.
- **Con límites declarados.** Cada auditoría dice qué leyó y qué no pudo verificar (el contenido de los diagramas, el estado de Azure Boards, las ejecuciones de GitHub Actions). Esos puntos quedaron en una lista aparte, para comprobarlos a mano.
- **Contra los hechos.** En la auditoría de proceso, la IA señaló que el prompt suponía un equipo de 4 personas y el proyecto lo hace una; evaluó contra el historial real de git (28 commits, 7 merges) y no contra el supuesto.
- **Con hallazgos útiles.** Entre otros, detectó que el ADR-0009 conservaba el texto de una decisión ya cerrada (P-25), en la wiki y en `docs/`. Se corrigió.
- **Como propuestas.** Los hallazgos no se aplican solos: Edgar los acepta, cambia o descarta. Cada auditoría se aplicó en su propia rama y pull request, con merge commit y CI en verde.

**Cómo se aplica al código:**

1. Autorrevisión con la checklist de la plantilla de pull request.
2. Antes de abrir el pull request, la IA revisa el diff y reporta hallazgos con archivo y línea. No modifica el código por su cuenta.
3. Cada hallazgo se verifica ejecutando algo (prueba, linter o CI), no solo leyéndolo. Es la lección de 6.3.
4. Una persona decide qué se aplica. Lo aplicado y lo descartado queda en la descripción del pull request y, si cambia una decisión, en un ADR.
5. La revisión de la IA no reemplaza al CI en verde ni a la revisión por pull request de la Definition of Done.

### 6.5 Política de uso de IA para el equipo

1. **Se usa y se documenta.** Todo uso relevante queda en el registro de IA, con lo aceptado, cambiado y descartado, mientras se trabaja y no al final.
2. **Se entrega solo lo que se puede explicar.** Quien firma un cambio debe poder defenderlo. Si no puede justificar una línea, se borra.
3. **La persona decide.** La IA propone opciones y recomendaciones. Las decisiones de arquitectura las elige y las acepta una persona, y quedan en un ADR con sus criterios de reversión.
4. **Se verifica por la vía de quien lo va a usar.** Abrir el enlace, mirar el tablero, correr el CI. La IA da por verificado lo que solo comprobó por texto (ver 6.3).
5. **Todo cambio entra por rama y pull request con CI en verde.** Los commits son descriptivos, llevan la atribución de IA en el pie (`Co-Authored-By` y `Claude-Session`) y `AB#id` cuando cierran una historia.
6. **Datos que no se comparten con la IA.** Secretos y credenciales, datos personales reales (placa, documento) y el contenido confidencial de la evaluación. En los prompts y en los ejemplos se usan datos ficticios.
7. **La salida de la IA es una propuesta hasta que se aplica.** Las auditorías y revisiones guardan su prompt literal y el estado de cada hallazgo.
8. **Cada entrada del registro la confirma quien la firma.** La pregunta "¿Puedo explicarlo?" se responde por entrada; si la respuesta es no, la entrada se borra.

## 7. Decisiones y renuncias

Si falta tiempo se recorta alcance funcional, no calidad. El registro completo está en [`docs/adr/decisiones-y-renuncias.md`](docs/adr/decisiones-y-renuncias.md) y las decisiones de arquitectura, en los [ADR](docs/adr/README.md).

### Qué se dejó fuera y por qué

| Renuncia | Motivo |
|---|---|
| App móvil y notificaciones al cliente (prototipo opcional) | Fuera del alcance construido; tampoco se entregan el memorando ni las decisiones de arquitectura móvil (§5) |
| Bloque 2: code review de repositorios de terceros (`review/`) | No se entrega: sin fork, informe, PR en un fork ni mensaje al desarrollador. Falta la pasada de IA sobre un repositorio ajeno (§6.4). No se abrió ningún PR contra un repositorio de terceros |
| Bloque 3: móvil (`mobile/`) | No se entrega: sin memorando de la librería, respuestas de arquitectura móvil ni prototipo (§5) |
| Bloque 5: liderazgo (`lead/`) | No se entrega: sin plan de 30, 60 y 90 días, ADR de lenguajes, conversación difícil, métricas ni deuda técnica. La estimación con equipo de 5 existe en `docs/estimacion/` y no se llevó a `lead/` |
| Telemetría vehicular opcional | No se construye; si se usara, quedaría fuera del camino crítico de la compra |
| Cancelación de órdenes y interfaz de cliente final | No hay cancelación: las órdenes sin completar vencen por `valid_until`. El canal de venta es simulado |
| Peajes, asistencias y analítica | Son contexto de la plataforma, no parte de la solución |
| Cola SQS | La cola es una tabla outbox en PostgreSQL; basta para el pico de 50 rps y deja una ruta de crecimiento |
| Redis o caché | Innecesario a esta escala |
| Reembolsos automáticos | Una orden pagada que no se puede emitir queda en REFUND_REQUIRED y la resuelve una persona. El emisor legado puede agotar la espera habiendo emitido: un reembolso automático devolvería el dinero de una póliza que sí existe (pérdida directa y póliza activa sin pago), y reintentar sin límite podría emitirla dos veces. Con un operador se evita el error más costoso y queda evidencia: la línea de tiempo de la orden, con la consulta previa al emisor, y quién decidió y cuándo. El costo es que el cliente puede esperar más y alguien debe atender la cola. Si esos casos se vuelven frecuentes y la consulta previa es confiable, se evalúa automatizar los que no tengan ambigüedad. Argumento completo: [ADR-0003](docs/adr/0003-sin-reembolsos-automaticos.md) |
| Proveedor de identidad externo (OIDC) para la consola | Se usa autenticación mínima propia; el proveedor externo es el camino a producción |
| Despliegue en AWS | Nada está desplegado. Se entrega el diseño, el costo anual y el Terraform de RDS y KMS, validado con `terraform validate` y no aplicado ([operación en AWS](docs/operacion/operacion-en-aws.md)) |
| Pruebas de carga y de caos sostenido | No se hicieron. Hay pruebas de caos puntuales con el simulador y el smoke de punta a punta; por eso los parámetros de resiliencia siguen sin medición |
| Anexo B del simulador por defecto | El simulador arranca en camino feliz. Los fallos mínimos del Anexo B (10 % de webhooks duplicados, 5 % con formato inválido, cotizador de 100 ms a 3 s) están en el perfil opcional `CHAOS_PROFILE=annex-b`, para que el smoke sea predecible. Detalle en [contratos §6.5](docs/api/contratos.md) |
| Diagramas SVG de la wiki sin re-exportar | Se re-exportaron los de 8e, 9c y 9e tras la auditoría; los otros 21 no, porque no se encontró el conversor que los generó. La fuente editable es [`policy-sale-diagramas.drawio`](docs/diagramas/policy-sale-diagramas.drawio) |
| Protección de la rama `main` en GitHub | GitHub no la aplica en repositorios privados de cuentas gratuitas; la disciplina de rama y pull request con CI en verde la reemplaza |

### Qué se haría con más tiempo

- Publicar en SQS desde el relay del outbox y usar un proveedor de identidad externo con doble factor para la consola.
- Desplegar en AWS (ECS Fargate, RDS Multi-AZ) con Terraform y medir las métricas DORA sobre producción.
- Definir los parámetros del job de reconciliación con datos reales y completar la estimación de costos.
- Medir los parámetros de resiliencia con pruebas de carga y de caos sostenido, hoy sin hacer.
- Activar la protección de `main` cuando el repositorio pase a público o a un plan de pago.

---

## Componentes

| Carpeta | Qué es | Tecnología |
|---|---|---|
| `orchestrator/` | Orquestador de órdenes (máquina de estados, outbox, reconciliación) | Go |
| `issuing-service/` | Servicio de emisión; capa anticorrupción del emisor legado | C# / .NET |
| `console/` | Consola de operaciones | Next.js + TypeScript |
| `simulator/` | Simulador de terceros con inyección de caos | Go |
| `mobile/` | No se entrega (declarado en §7) | |
| `review/` | No se entrega (declarado en §7) | |
| `lead/` | No se entrega (declarado en §7) | |
| `docs/` | Documentación como código (arc42, ADR, C4, seguridad, operación) | Markdown / draw.io |
| `infra/` | Terraform para AWS (RDS y KMS); el Compose está en la raíz y cada servicio trae su Dockerfile | |
| `tests/` | Pruebas e2e, de contrato y de caos | |

Datos: PostgreSQL (sin caché). Despliegue objetivo: AWS (ECS Fargate, RDS Multi-AZ).

## Integración continua

[![CI](https://github.com/maomauro/policy-sale/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/maomauro/policy-sale/actions/workflows/ci.yml)

GitHub Actions valida cada cambio ([`ci.yml`](.github/workflows/ci.yml)): corre en cada pull request y en cada push a `main`.

- Lint y pruebas por servicio: Go (`go vet` y `go test -race`) para el orquestador y el simulador, .NET para el servicio de emisión y Node para la consola. Cada servicio se activa solo cuando ya tiene código.
- Prueba de punta a punta (job `e2e`): levanta todo con `./start.sh -d`, el mismo camino de la sección 1, y corre [`tests/e2e/smoke.sh`](tests/e2e/smoke.sh) contra el sistema real: camino feliz, reintento del emisor sin póliza duplicada, error de negocio, sesión del operador, consola, flujo en vivo y que la placa y el documento no aparezcan en los logs.
- Ejecución en verde: CI #103 en `main` ([commit 6b70e87](https://github.com/maomauro/policy-sale/commit/6b70e87)), con todos los jobs incluido `e2e` (2 min 40 s). Historial completo en [Actions](https://github.com/maomauro/policy-sale/actions/workflows/ci.yml).
- Métricas DORA: el pipeline está diseñado para medirlas con los datos de GitHub (PR, merges y ejecuciones). Cómo se calcula cada una: [Métricas DORA](https://dev.azure.com/maomauroc/policy-sale/_wiki/wikis/policy-sale.wiki?pagePath=/Proceso/Metricas%20DORA).

## Contribuir

Ver [CONTRIBUTING.md](CONTRIBUTING.md).
