# Informe de Auditoría Técnica - policy-sale
**Fecha:** 2026-12-06 | **Auditor:** Claude AI

> Seguimiento (6 dic 2026, noche). Los hallazgos de las secciones 2 y 3 y los de documentación del README, CLAUDE.md y CHANGELOG se atendieron en el PR de la rama `fix/auditoria-hallazgos`; cada uno lleva su commit. Lo que sigue abierto aparece sin marcar en el §6. Las secciones 1 a 5 describen el estado de `fd84fec` y no se reescriben.

> Alcance y límites. Se ejecutaron en contenedores las pruebas y el análisis estático de los cuatro servicios sobre `main` (commit `fd84fec`). Lo que no se pudo comprobar con los archivos actuales figura como «No verificable»: los resultados del CI en GitHub, la wiki y el tablero de Azure, el aspecto visual de los diagramas y el `terraform validate`. La consola se probó con Node 24 y no con Node 26, que es la versión del CI.
>
> Las pruebas, la cobertura, `npm audit` y la búsqueda de secretos se ejecutaron en contenedores Docker y no quedó un registro adjunto, así que quien lea este informe debe repetirlas. Con Docker, desde la raíz: `docker run --rm -v "${PWD}/orchestrator:/app" -w /app golang:1.27 go test -race -cover ./...` (las pruebas de PostgreSQL necesitan `TEST_DATABASE_URL`), `dotnet test` en `issuing-service/`, `npm ci && npm test && npm audit --omit=dev` en `console/`, y `git log --all --oneline -- .env '*.tfvars' '*.pem' '*.key'` para el historial de secretos (debe salir vacío).

## 1. Resumen Ejecutivo

**El código está en buen estado, pero la entrega no está completa.** Los cuatro servicios compilan y pasan sus pruebas sin fallos:

| Servicio | Resultado |
|---|---|
| Orquestador y simulador (Go) | `gofmt`, `go vet` y `go test -race` sin hallazgos; cobertura de 75 % a 100 % en casi todos los paquetes |
| Servicio de emisión (.NET) | formato correcto y 83 pruebas pasan |
| Consola | lint, `tsc` estricto y 65 pruebas pasan; `npm audit` sin vulnerabilidades |

No se encontraron secretos en el código ni en el historial, ni `// TODO`, ni `any`, ni código comentado, y casi no hay código muerto. La arquitectura hexagonal se respeta en lo esencial.

**Riesgos más grandes:**
1. **Entregables pendientes.** `review/`, `lead/` y `mobile/` son solo un README que dice «Pendiente», y el video (README §2) y la arquitectura móvil (§5) también. Si forman parte de lo que hay que entregar, es lo que más pesa.
2. **La documentación de estado dice lo contrario del repositorio.** README §6.4 afirma «Hoy no hay código de servicios», CLAUDE.md dice que los demás servicios «son aún carpetas con `.gitkeep`» y el CHANGELOG solo registra «Estructura base». Cualquier lector que los crea desconfiará del resto de la documentación.
3. **La resiliencia no tiene pruebas a nivel de sistema.** `tests/chaos/` y `tests/contract/` están vacías, y el smoke e2e no cubre webhooks duplicados ni fuera de orden ni la reconciliación. Además, ningún contenedor tiene `HEALTHCHECK`, y la regla RC-11 no se encuentra con `-run RC11`.

## 2. Archivos y Limpieza (Basura)

| Archivo / Ruta | Problema detectado | Acción recomendada |
|---|---|---|
| 33 archivos `.gitkeep` en carpetas que ya tienen código (por ejemplo `orchestrator/internal/orders/domain/`, `orchestrator/migrations/`, `simulator/psp/`, `console/src/app/`, `docs/adr/`, `docs/arc42/`, `lead/`, `mobile/`, `review/`) | Archivos vacíos que ya no cumplen función | Eliminar (`git rm`) |
| 17 `.gitkeep` en carpetas todavía vacías (`orchestrator/internal/{orders,payments,quoting,issuing,operations,reconciliation}/adapters/in`, `.../domain`, `infra/compose`, `infra/docker`, `console/public`, `tests/chaos`, `tests/contract`) | Placeholders; varios son del esqueleto hexagonal que no se usó | Borrar las carpetas que no se usarán (ver §3) y dejar solo las que sí |
| 37 ramas locales ya fusionadas en `main` (por ejemplo `docs/cerrar-auditoria-*`, `feat/breakers-cotizador-pasarela`) | CLAUDE.md dice que la rama «se borra al fusionar» | `git branch -d` en lote |
| `docs/diagramas/circuitos/*.html` (11 archivos, 8,9 MB en total; nueve pesan cerca de 1 MB cada uno) y `circuitos.html` (15 KB) | Páginas generadas guardadas en el repo, además del `.drawio` de 403 KB; el commit `96631d3` cambia 163 000 líneas | Decidir si se versionan o se regeneran; si se quedan, documentar cuál es la fuente |
| `.env` en la raíz | Existe en local, está en `.gitignore` y **nunca** se versionó (historial verificado) | Sin acción |
| `issuing-service/**/bin/` y `obj/` | Presentes en disco pero ignorados | Sin acción |
| `.gitignore` | No cubre `*.log`, `*.tmp` ni `**/node_modules/` fuera de `console/` | Añadir esas tres líneas por prevención |
| `orchestrator/internal/reconciliation/adapters/out/postgres/resume_test.go:44` | `fakeQuoter.set` nunca se usa; es el único código muerto que detectó `deadcode` en orquestador y simulador | Eliminar el método |
| Mensaje de commit `style(e2e): usa [[ en vez de [ …` | `style` no está entre los tipos que fija CLAUDE.md | Corregir solo si se reescribe el historial; si no, ignorar |

No se encontraron ficheros `.log`, `.tmp`, `.DS_Store`, claves, `*.tfvars` ni `node_modules` versionados; tampoco `fmt.Print` ni `console.log` de depuración, ni código comentado, ni `.env` duplicados.

## 3. Auditoría de Arquitectura y Código

- **Aciertos**
  - **Dominios y capas.** La estructura es por dominio, con `domain`, `application` y `adapters`. Ningún `domain/` importa adaptadores, `net/http` ni `pgx`, y los únicos imports entre adaptadores de distintos dominios están en pruebas.
  - **Capa anticorrupción.** El servicio de emisión no tiene estado propio, valida y traduce a los cuatro resultados tipados. Los valores de resiliencia coinciden con el ADR-0005: breaker de 5 fallos / 30 s / 2 éxitos y reintentos de 1, 2, 4, 8 y 16 s.
  - **Consola.** El acceso a datos está en `shared/orchestrator.ts`, hay solo 6 componentes `'use client'` y no hay `any`. La cookie de sesión es `httpOnly`, el flujo en vivo es SSE como dice el ADR-0010, y los encabezados de seguridad están en `next.config.ts`.
  - **Contenedores y red.** Corren sin root, y la red `backend` es interna, sin salida a internet.
  - **Datos personales y cacheo.** La placa y el documento no aparecen en los logs. No hay Redis ni caché en el código, como exige CLAUDE.md.
  - **Historial.** 140 commits: 89 de trabajo y 51 merges de pull request. Los 89 de trabajo llevan `Co-Authored-By`; los 51 merges, generados por GitHub, no. Los tipos de los 89 siguen Conventional Commits salvo uno.
- **Desviaciones**
  1. **Layout de adaptadores inconsistente con CLAUDE.md.** CLAUDE.md fija `adapters/in/` y `adapters/out/`, pero `orders`, `operations` y `payments` usan `adapters/httpapi` y `adapters/postgres` sin `in/out`, mientras que `quoting`, `payments` e `issuing` usan `adapters/out/<cliente>`. Las carpetas `in/` y `out/` vacías son el resto del esqueleto original. **Atendido:** el esqueleto vacío se quitó y CLAUDE.md describe el layout real (`e435ac2`).
  2. **Reglas de negocio en el adaptador HTTP.** El rango de `vehicleYear`, los tipos `CAR`/`MOTORCYCLE`/`TRUCK` y los largos de placa, documento y ciudad se validan en `orders/adapters/httpapi/handler.go` (líneas 124 a 135), no en `orders/domain`. El servicio C# las repite en `RequestValidator.cs`. Hay dos copias de las mismas reglas y un cambio en una puede dejar la otra atrás. **Atendido:** las reglas pasaron a `orders/domain` y los dos servicios prueban los mismos casos de `tests/contract/validation-cases.json` (`ed128e5`, `d777416`).
  3. **Dominios sin `domain/`.** `quoting`, `payments` e `issuing` tienen la carpeta `domain/` vacía. Tiene sentido porque son clientes de terceros, pero la estructura prometida no se nota. **Atendido:** se quitaron las carpetas vacías y CLAUDE.md dice que `domain/` existe solo donde hay reglas propias (`e435ac2`).
  4. **Acoplamiento entre `application`.** `orders/application` importa `payments/application` y `quoting/application`; `reconciliation` importa `orders` y `payments`, y `operations` importa `orders`. `issuing` se acopla solo por `orders/adapters`, que implementa su puerto. Son puertos y no adaptadores, así que es aceptable (atendido con el ADR-0012, `90f885d`); lo declara el [ADR-0012](../adr/0012-dependencias-entre-dominios.md).
- **Riesgos críticos**
  1. **Regla RC-11 sin etiqueta.** Está cubierta por `TestRequire_ElOperadorSaleDelTokenYNoDeLaCabeceraXOperator` y `TestAcciones_AplicaConElOperadorDeLaSesionYNoDeLaCabecera`, pero ningún nombre lleva `RC11`, así que `go test -run RC11` no ejecuta nada. Las otras 19 reglas (RC-01 a RC-20) sí tienen pruebas con su identificador. **Atendido:** las pruebas de RC-11 ahora llevan `RC11` (`210fdc7`).
  2. **Sin `HEALTHCHECK`.** Ningún Dockerfile ni servicio de compose lo define, salvo `postgres`. El orquestador depende de `simulator` e `issuing-service` con `service_started`, y la consola depende del orquestador sin comprobar que esté sano. El relay tolera el arranque tardío, pero un evaluador verá errores transitorios. **Atendido:** los cuatro servicios tienen `HEALTHCHECK` y las dependencias esperan `service_healthy` (`e7908a0`).
  3. **Cobertura baja en puntos concretos.** `cmd/orchestrator/main.go` tiene 0 % (lo cubre el e2e), `platform/httpx` 22 % y `platform/database` 61 %. **Atendido:** `httpx` sube a 95,9 % y `database` tiene pruebas de sus errores de conexión (`320aba6`).
  4. **Puerto del orquestador abierto a toda la red.** `"8080:8080"` publica en todas las interfaces, mientras que el simulador usa `127.0.0.1:8081`. Para el entorno local conviene igualarlos. **Atendido:** ahora es `127.0.0.1:8080:8080` (`b10221a`).
  5. **Autenticación entre orquestador y emisión.** Solo la protege la red interna; ya figura como pendiente en Contratos §7. **Atendido:** el orquestador envía `X-Api-Key` con `ISSUING_API_KEY` y el servicio de emisión responde `401` sin ella (`5cbfa0c`, `f78bea3`, `818959c`).

## 4. Validación de Documentación y Diagramas

| Artefacto | ¿Está actualizado? | Observación |
|---|---|---|
| README §1 (levantar todo) | Sí | `./start.sh`, los puertos, la cabecera `X-Api-Key`, `POST /chaos` y `/chaos/reset` coinciden con el código y con `docker-compose.yml`. |
| README (resto) | No | «Estado: en construcción»; §2 video «Pendiente»; §5 móvil «Pendiente»; §6.4 dice «Hoy no hay código de servicios». La tabla de componentes describe `infra/` como «Docker, Compose para local y Terraform», pero `infra/compose` e `infra/docker` están vacías. |
| `CLAUDE.md` | No | La sección «Comandos» dice que solo el orquestador tiene código y que los demás son carpetas con `.gitkeep`. |
| `CHANGELOG.md` | No | Solo tiene «Estructura base del repositorio»; faltan los 140 commits de trabajo. |
| ADRs (0001 a 0011) | Sí | El índice coincide con los archivos, todos están en «Aceptada» y los que se contrastaron con el código se cumplen: SSE (ADR-0010), token firmado sin estado en cookie `httpOnly` (ADR-0008), outbox en PostgreSQL (ADR-0001), valores del breaker (ADR-0005) y sin Redis. |
| `docs/api/contratos.md` | Parcial | §4 sigue titulado «(propuesta)» aunque las acciones del operador ya están implementadas, y `docs/README.md` lo llama «borrador». §5.1 coincide con el servicio C#. |
| `docs/architecture.md` | Parcial | Declara sincronización del 2026-12-03, anterior a varias decisiones del 4 al 6 dic. |
| Diagramas `.drawio` (24 páginas) | No verificable | El texto menciona los componentes reales (emisión, consola, outbox, compose), pero no se renderizaron las páginas, así que no se puede asegurar que coincidan con el código. |
| arc42 / Terraform | Sí | arc42 admite que el Terraform solo cubre RDS y KMS y que no se validó (P-20); coincide con `infra/terraform/` (6 recursos). ECS, ALB, WAF y Secrets Manager no están en el código. |
| Enlaces relativos de los `.md` | Sí | 0 rotos. |
| Wiki y tablero de Azure | No verificable | No hay acceso desde el repositorio. |

## 5. Deuda Técnica y Mejoras

**Alta**
1. Completar o declarar como no entregados `review/`, `lead/` y `mobile/`, además del video (README §2) y la arquitectura móvil (§5).
2. Actualizar README §6.4, CLAUDE.md «Comandos» y el CHANGELOG para que describan el estado real.
3. Agregar `HEALTHCHECK` (o `healthcheck` en compose) a los cuatro servicios y usar `condition: service_healthy` en las dependencias.
4. Etiquetar la prueba de RC-11 con su identificador, por ejemplo `TestRC11_...`.
5. Llenar `tests/chaos` y `tests/contract`, o quitarlas del README. Ampliar el smoke con webhook duplicado, webhook fuera de orden y reconciliación. **Atendido:** `tests/contract` tiene los casos compartidos (`d777416`); el smoke suma el webhook duplicado y el fuera de orden (`da76dec`); `tests/chaos/README.md` declara que la reconciliación no entra al smoke porque corre cada 5 minutos y la cubren las pruebas de integración.

**Media**
6. Mover las reglas de validación de `orders` al dominio y definirlas en un único documento común con el servicio C#.
7. Unificar el layout de adaptadores con lo que dice CLAUDE.md (o actualizar CLAUDE.md) y eliminar las carpetas `in/` y `out/` que quedaron vacías.
8. Agregar al CI análisis estático (`staticcheck` o `golangci-lint`), un umbral de cobertura y escaneo de vulnerabilidades (`govulncheck`; `npm audit` y `dotnet list package --vulnerable` ya salieron limpios en esta corrida). **Atendido** en `8347d46`: `staticcheck`, `govulncheck`, umbral de cobertura (60 % orquestador, 65 % simulador; medidas el 6 dic en 61,0 % y 68,0 %) y los pasos de vulnerabilidades de .NET y consola.
9. Quitar `--if-present` de los pasos de consola en el CI: si alguien renombra un script, hoy se omite en silencio. Quitar también el job `detect`, cuyo comentario («mientras la estructura base aún está vacía») ya no aplica. **Atendido** en `8347d46`.
10. Cambiar `"8080:8080"` por `"127.0.0.1:8080:8080"`.
11. Pasar `engines` de la consola a Node 26 (hoy `>=22.12`), para igualar la versión base de CLAUDE.md. **Atendido** en `71ab472` (`>=26`).
12. Añadir `.github/dependabot.yml` y un `SECURITY.md`. Hoy `.github/` solo tiene la plantilla de PR y el workflow. **Atendido** en `71ab472`.

**Baja**
13. Decidir qué hacer con los 11 HTML de circuitos (8,9 MB en total). **Atendido:** se quedan versionados; el `.drawio` es la fuente, el README de diagramas documenta cómo regenerarlos y los circuitos 8e y 9e se regeneraron con los textos nuevos.
14. Eliminar `fakeQuoter.set`, el único código muerto.
15. Corregir el comentario de `tests/e2e/smoke.sh`: dice «tres casos» y enumera seis. **Atendido** en `da76dec` (ahora son nueve casos).
16. Actualizar la fecha de sincronización de `docs/architecture.md`. **Atendido:** 2026-12-06.
17. Marcar §4 de Contratos como implementada y quitar «(borrador)» de `docs/README.md`. **Atendido** (el commit de sincronización de Contratos §4).
18. Borrar las 37 ramas locales fusionadas.

## 6. Checklist de Entrega (Acciones a tomar)

- [x] `git rm` de los 33 `.gitkeep` que ya conviven con archivos reales (`7b718e4`)
- [x] Decidir y borrar las carpetas vacías del esqueleto (`adapters/in`, `adapters/out`, `*/domain` sin uso, `infra/compose`, `infra/docker`) (`e435ac2`)
- [x] Borrar las 37 ramas locales fusionadas (hecho en local, no deja commit)
- [x] Añadir `*.log`, `*.tmp` y `**/node_modules/` al `.gitignore` (`34e27b4`)
- [x] Eliminar `fakeQuoter.set` en `resume_test.go` (`ec6e861`)
- [x] Reescribir README §6.4, el estado «en construcción» y la fila de `infra/` en la tabla de componentes (fila de `infra/` en `e435ac2`)
- [x] Actualizar CLAUDE.md «Comandos» y el CHANGELOG
- [x] Marcar §4 de `contratos.md` como implementada; actualizar la fecha de `docs/architecture.md`
- [x] Renombrar la prueba de RC-11 con su identificador (`210fdc7`)
- [x] Agregar `HEALTHCHECK` y `service_healthy` en compose (`e7908a0`)
- [x] Publicar `8080` solo en `127.0.0.1` (`b10221a`)
- [x] Ampliar `tests/e2e/smoke.sh` con webhook duplicado y fuera de orden; la reconciliación queda declarada fuera del smoke en `tests/chaos/README.md` (`da76dec`)
- [x] Agregar `staticcheck`, umbral de cobertura y `govulncheck` al CI; quitar `--if-present` y el job `detect` (`8347d46`)
- [x] Agregar Dependabot, `SECURITY.md` y `engines` de la consola a Node 26 (`71ab472`)
- [x] Actualizar la estrategia de pruebas (`7be6896`) y los textos de los diagramas 8e y 9e (`c9b00f4`)
- [x] Mover las reglas de validación al dominio o documentar la duplicación con el servicio C# (`ed128e5`, `d777416`)
- [x] Autenticar al orquestador ante el servicio de emisión (`5cbfa0c`, `f78bea3`, `818959c`)
- [x] Subir la cobertura de `httpx` y `database` (`320aba6`)
- [x] Declarar las dependencias entre dominios (ADR-0012, `90f885d`, `b55a52f`)
- [~] Entregar o declarar `review/`, `lead/`, `mobile/`, el video y la arquitectura móvil: `review/`, `lead/`, `mobile/` y la arquitectura móvil quedaron declarados como no entregados el 7 dic 2026 (README §7 y cada carpeta); el video sigue pendiente
- [x] Verificar los diagramas contra el código: se revisaron los textos de 1b, 8e, 9e y CU-10, se regeneraron los circuitos 8e y 9e y se re-exportaron a la wiki los SVG de 8e, 9c y 9e (`215e9bb` en la wiki). Los otros 21 SVG de la wiki no se re-exportaron porque no se encontró el conversor que los generó
- [x] Verificar la ejecución real del CI en Node 26: en el PR #53 el job `console` pasó en Node 26, y `main` también salió en verde tras fusionarlo (CI #120)
- [x] Ejecutar `terraform validate`: pasa con Terraform 1.9 y el proveedor AWS v6.75.0 (7 dic 2026, con Docker en el equipo del autor). No se ejecutó `plan` ni `apply`
