# Registro de IA

> Fuente: wiki del proyecto (`Proceso/Registro de IA`), copiada el 2026-12-07. La wiki sigue siendo la fuente editable; esta copia deja el registro visible en el repositorio público. Los prompts literales están en [`../ia/prompts-literales.md`](../ia/prompts-literales.md).

La IA se usa como herramienta y cada uso queda documentado. Lo que importa es poder explicar todo lo que se entrega. Este registro se llena durante el trabajo, no al final, y alimenta el reporte de IA (B6).

## 1. Origen y flujo de trabajo

Hasta el 5 dic todo el trabajo se hizo en un **único chat** de Claude, creado dentro del proyecto **DevCore**, un espacio de consultoría técnica cuyo propósito es dar consulta puntual, generar la estructura base de un proyecto nuevo y diagnosticar proyectos existentes. El chat arrancó al compartir el correo de la evaluación con su PDF adjunto. Desde ahí se analizó el documento, se diseñó la solución, se crearon la wiki, el repositorio y el tablero, y se hicieron las auditorías. **Desde el 6 dic** el mismo chat, con acceso al repositorio local, a Azure DevOps y al navegador, siguió siendo el lugar donde se decide y se verifica, y se suma una **sesión de Claude en VS Code**, en paralelo, que ejecuta cambios en el equipo de Edgar (por ejemplo, la exportación de diagramas con la línea de comandos de draw.io). Lo que dice esa sesión se contrasta con el repositorio antes de aceptarlo.

De DevCore vienen los estándares por defecto que aplica policy-sale: arc42, ADR, modelo C4, arquitectura hexagonal con Screaming Architecture, docs-as-code, ramas trunk-based con SemVer, checklist OWASP, métricas DORA, Docker con Compose, ambientes con estrategia de promoción, y Definition of Ready y Definition of Done. DevCore también define el "universo" de entregables de un proyecto nuevo (README, CONTRIBUTING, CLAUDE.md, arc42 con primer ADR y C4 de contexto, Dockerfile y compose), que es lo que se generó en las fases 2 y 3.

El flujo seguido, en orden:

| Fase | Fechas | Qué se hizo | Entradas |
|---|---|---|---|
| 1. Análisis | 1 a 2 dic | En el chat se analizó el documento de la evaluación; Edgar discutió el resultado y fijó el alcance | 1 |
| 2. Diseño y documentación | 1 a 2 dic | Arquitectura, modelo de datos, procesos y diagramas; documentación en la wiki, con glosario | 2 a 5 |
| 3. Repositorio | 2 dic | Estructura base del repositorio, GitHub como principal y Azure DevOps como espejo | 6 y 7 |
| 4. Decisiones y seguimiento | 3 dic | ADR 0001 a 0009, tablero de Azure Boards y revisión de la wiki | 8 y 9 |
| 5. Auditoría | 4 dic | Cuatro auditorías de la documentación con prompts de rol escritos por Edgar | 10 a 13 |
| 6. Cierre de pendientes | 4 dic | Protección de `main`, CI y métricas DORA, versiones base, README maestro, aplicación de los hallazgos de las auditorías, reporte de IA y cierre de las decisiones de diseño abiertas | 14 a 20 |
| 7. Consistencia del modelo y del circuito de pago | 5 dic | Cierre de huecos del modelo de datos, del circuito de pago y de `POST /orders` (ADR-0011); actualización de documentos y validación de los diagramas | 21 |
| 8. Estimación y contratos | 5 y 6 dic | Libro de estimación, escala y reembolsos, y contratos de API | 22 y 23 |
| 9. Construcción del código | 6 dic | Orquestador, simulador, servicio de emisión, consola, entorno de un comando, CI y pruebas | 24 a 27 |
| 10. Auditoría técnica y cierre | 6 y 7 dic | Auditoría técnica del repositorio con código, atención de sus hallazgos, CI, Dependabot, Terraform, validación contra el enunciado y colección de Postman | 28 a 32 |

Después de las fases 3 y 4 la documentación pasó de la wiki al repositorio (`docs/`), con la wiki como fuente única. Las fases 5, 6 y 7 se hicieron sobre documentación, porque aún no había código de servicios; el código se construyó el 6 dic (fase 9). Las entradas 14 a 17 describen trabajo que se hizo en paralelo a las auditorías y antes de que se aplicaran sus hallazgos (entrada 18).

## 2. Herramientas

| Herramienta | Para qué |
|---|---|
| Claude, en un único chat del proyecto DevCore | Análisis, diseño, ADR, arc42, diagramas, estructura del repositorio, código de los servicios, commits y PR, y las auditorías |
| Claude con acceso a Azure DevOps (desde ese mismo chat) | Backlog, plan, tablero y wiki |
| Navegador integrado de Claude | Comprobar visualmente la wiki, los diagramas, GitHub, SonarCloud y el tablero |
| Claude en VS Code (sesión paralela, desde el 6 dic) | Cambios en el equipo de Edgar, como exportar diagramas con draw.io y regenerar los circuitos; sus afirmaciones se verifican contra el repositorio |

## 3. Resumen de entradas

La columna "¿Puedo explicarlo?" la respondió Edgar el 7 dic 2026.

- **Sí:** puede explicar la entrada.
- **En estudio:** hoy no puede explicarla. Se repasa antes de la entrega y pasa a "Sí" cuando pueda. Mientras tanto la entrada no se borra. Si antes de la entrega sigue sin poder explicarla, se aplica la regla 8 de la política de IA (la entrada se borra).
- **Sin responder:** la entrada es posterior a esa respuesta; Edgar la responde cuando haya revisado su resultado.

| # | Fecha | Tema | Fase | ¿Puedo explicarlo? |
|---|---|---|---|---|
| 1 | 1 a 2 dic | Análisis de alcance y criterios | 1 | Sí |
| 2 | 1 a 2 dic | Arquitectura de la solución | 2 | Sí |
| 3 | 1 a 2 dic | Modelo de datos | 2 | Sí |
| 4 | 2 dic | Proceso BPMN y diagramas en draw.io | 2 | Sí |
| 5 | 2 dic | Wiki, diagramas C4 y glosario | 2 | Sí |
| 6 | 2 dic | Estructura base del repositorio | 3 | Sí |
| 7 | 2 dic | Repositorio en GitHub y remotos | 3 | Sí |
| 8 | 3 dic | Decisiones de arquitectura, ADR 0001 a 0009 | 4 | Sí |
| 9 | 3 dic | Tablero de Azure Boards y auditoría de la wiki | 4 | Sí |
| 10 | 4 dic | Auditoría de arquitectura | 5 | Sí |
| 11 | 4 dic | Auditoría de proceso y gobierno | 5 | Sí |
| 12 | 4 dic | Auditoría de producto y alcance | 5 | Sí |
| 13 | 4 dic | Auditoría de coherencia entre artefactos | 5 | Sí |
| 14 | 4 dic | Protección de `main` (P-25) | 6 | En estudio |
| 15 | 4 dic | Integración continua y métricas DORA (P-17) | 6 | En estudio |
| 16 | 4 dic | Versiones base de los contenedores (P-12) | 6 | En estudio |
| 17 | 4 dic | README maestro, secciones 3, 6 y 7 (P-24) | 6 | En estudio |
| 18 | 4 dic | Aplicación de los hallazgos de las cuatro auditorías | 6 | En estudio |
| 19 | 4 dic | Reporte de IA, partes 6.2, 6.4 y 6.5 (P-24) | 6 | En estudio |
| 20 | 4 dic | Cierre de decisiones de diseño abiertas | 6 | En estudio |
| 21 | 5 dic | Consistencia del modelo de datos y del circuito de pago (ADR-0011) | 7 | Sí |
| 22 | 5 dic | Libro de estimación, escala y reembolsos (P-22, P-23) | 8 | En estudio |
| 23 | 6 dic | Contratos de API | 8 | En estudio |
| 24 | 6 dic | Orquestador y simulador | 9 | En estudio |
| 25 | 6 dic | Servicio de emisión en C# (P-14) | 9 | En estudio |
| 26 | 6 dic | Consola de operaciones | 9 | En estudio |
| 27 | 6 dic | Entorno de un comando, CI y pruebas | 9 | En estudio |
| 28 | 6 dic | Auditoría técnica del repositorio | 10 | Sí |
| 29 | 6 y 7 dic | Atención de los hallazgos de la auditoría (PR #53) | 10 | Sí |
| 30 | 7 dic | TypeScript 7 en Dependabot y validación del Terraform | 10 | Sí |
| 31 | 7 dic | Validación del avance contra el enunciado | 10 | Sí |
| 32 | 7 dic | Colección de Postman para el flujo de punta a punta y la resiliencia | 10 | Sí |

Las entradas 10 a 13 y 28 son prompts escritos por Edgar, con su texto literal en [`../ia/prompts-literales.md`](../ia/prompts-literales.md).

## 4. Convención de cada entrada

- **Fecha y herramienta:** qué IA se usó.
- **Para qué:** diseño, código, pruebas, documentación o revisión.
- **Qué se pidió:** resumen del prompt.
- **Qué se aceptó, qué se cambió y qué se descartó:** y por qué.
- **Cómo se verificó:** prueba, lectura o ejecución.
- **¿Puedo explicarlo?:** sí, o en estudio. Si al final no se puede explicar, se borra.

## 5. Entradas

### Fase 1. Análisis

#### 1. Análisis de alcance y criterios (1 a 2 dic 2026, Claude en el chat de DevCore)
- **Para qué:** entender qué entregar y cómo se evalúa.
- **Qué se pidió:** a partir del correo de la evaluación y su PDF adjunto, leer la documentación, explicar el foco, qué se desarrolla y qué entregable se espera, y revisarla punto por punto.
- **Aceptado:** el mapa de bloques B1 a B6 con sus pesos y la separación entre lo que se construye (B1) y el contexto de la empresa.
- **Descartado:** los extras que propuso la IA (página pública de documentación, login, despliegue en el VPS, Swagger o Postman, pruebas funcionales y e2e), por no ser necesarios para el alcance.
- **Verificación:** contrastado con los requisitos de la evaluación.
- **¿Puedo explicarlo?:** sí (Edgar, 7 dic 2026).

### Fase 2. Diseño y documentación

#### 2. Arquitectura de la solución (1 a 2 dic 2026, Claude)
- **Para qué:** definir los componentes de B1 antes de codificar.
- **Qué se pidió:** un diagrama de arquitectura de la solución.
- **Aceptado:** orquestador en Go, servicio de emisión en C# como capa anticorrupción, consola en Next.js, simulador de terceros y PostgreSQL.
- **Cambiado:** el despliegue en el VPS pasó a ser un extra, fuera del alcance.
- **Verificación:** contrastado con los requisitos de B1.
- **¿Puedo explicarlo?:** sí (Edgar, 7 dic 2026).

#### 3. Modelo de datos (1 a 2 dic 2026, Claude)
- **Para qué:** definir las entidades de la solución.
- **Qué se pidió:** el modelo entidad-relación de policy-sale.
- **Aceptado:** tablas de órdenes, pagos, eventos, outbox, DLQ, idempotencia, acciones operativas y usuarios.
- **Cambiado:** la IA detectó que guardar solo el hash de placa y documento rompe los reintentos y la reconciliación, y propuso guardarlos cifrados, con hash para búsqueda y versión enmascarada. Edgar lo confirmó (ver [Decisiones y renuncias](../adr/decisiones-y-renuncias.md)).
- **Verificación:** revisión de coherencia contra el flujo de reintentos y la reconciliación.
- **¿Puedo explicarlo?:** sí (Edgar, 7 dic 2026).

#### 4. Proceso BPMN y diagramas en draw.io (2 dic 2026, Claude)
- **Para qué:** entender el proceso de punta a punta y dejarlo diagramado.
- **Qué se pidió:** el proceso en BPMN, con lo que no se construye en otro color, y los diagramas en draw.io.
- **Aceptado:** proceso BPMN, arquitectura, modelo entidad-relación y despliegue con docker-compose, con colores: verde construido, naranja simulado, gris no construido.
- **Cambiado:** el alcance de FAILED lo interpretó la IA como pago rechazado; Edgar lo amplió a pago rechazado o cotización fallida.
- **Verificación:** el XML se validó. Pendiente abrir el archivo `.drawio` en draw.io.
- **¿Puedo explicarlo?:** sí (Edgar, 7 dic 2026).

#### 5. Wiki, diagramas C4 y glosario (2 dic 2026, Claude)
- **Para qué:** dejar la documentación en un solo lugar, navegable y revisada.
- **Qué se pidió:** corregir y publicar los diagramas BPMN y C4, dividir la página de diagramas en subpáginas, revisarlo todo en el navegador y ampliar el glosario.
- **Aceptado:** C4 de nivel 1 a 4, vistas de proceso y de datos, glosario con unos 55 términos en 7 categorías.
- **Cambiado:** un diagrama huérfano se eliminó y sus notas de escala pasaron a arc42 §10. Los diagramas anchos se leen pequeños en la wiki; Edgar decidió dejarlo así.
- **Verificación:** revisión visual en el navegador, página por página.
- **¿Puedo explicarlo?:** sí (Edgar, 7 dic 2026).

### Fase 3. Repositorio

#### 6. Estructura base del repositorio (2 dic 2026, Claude)
- **Para qué:** dejar el repositorio listo para empezar a construir.
- **Qué se pidió:** la estructura base y dónde documentarla.
- **Aceptado:** carpetas por servicio con arquitectura hexagonal y Screaming Architecture por dominio, `README.md`, `CONTRIBUTING.md`, `CLAUDE.md`, `CHANGELOG.md` y archivos de configuración.
- **Cambiado:** se renombraron carpetas para alinearlas con la estructura de entrega (`issuing-service`, `simulator`, `review`, `lead`, `mobile`) y se reordenó el README maestro.
- **Verificación:** revisión del árbol de carpetas y de las referencias entre archivos.
- **¿Puedo explicarlo?:** sí (Edgar, 7 dic 2026).

#### 7. Repositorio en GitHub y remotos (2 dic 2026, Claude)
- **Para qué:** tener el repositorio de entrega y un espejo en Azure DevOps.
- **Qué se pidió:** relacionar GitHub con el repositorio local y con Azure DevOps.
- **Aceptado:** GitHub como principal (`origin`) y Azure DevOps como espejo (`azure`); repositorio privado (el 7 dic 2026 pasó a público para compartir las evidencias).
- **Cambiado:** al inicio se había configurado Azure DevOps como `origin`.
- **Verificación:** lectura de los remotos configurados.
- **¿Puedo explicarlo?:** sí (Edgar, 7 dic 2026).

### Fase 4. Decisiones y seguimiento

#### 8. Decisiones de arquitectura, ADR 0001 a 0009 (3 dic 2026, Claude)
- **Para qué:** documentar las decisiones de arquitectura con la plantilla de ADR del proyecto.
- **Qué se pidió:** construir cada ADR uno por uno, con contexto, opciones con pros y contras, decisión, consecuencias y criterios de reversión, en lenguaje claro y sin extenderse.
- **Aceptado:** la IA propuso las opciones y una recomendación para cada ADR; Edgar eligió la opción de cada uno y fijó su estado como Aceptada (por ejemplo, autenticación mínima propia para la consola y trunk-based para las ramas).
- **Cambiado:** Edgar corrigió el enfoque varias veces. Los títulos se dejaron neutros hasta decidir. El ADR de estilo de código pasó a tres opciones realmente distintas. Se pidió construir el ADR antes de elegir la opción y se acortaron los borradores.
- **Verificación:** lectura de cada ADR contra la plantilla y el alcance de B1 y B5, y una revisión de alineación de los nueve entre sí, con arc42, la checklist de seguridad y el repositorio.
- **¿Puedo explicarlo?:** sí (Edgar, 7 dic 2026).

#### 9. Tablero de Azure Boards y auditoría de la wiki (3 dic 2026, Claude)
- **Para qué:** dar visibilidad del avance y mantener la documentación coherente.
- **Qué se pidió:** consultas compartidas y un dashboard con avance del sprint y del backlog, y una auditoría de toda la wiki.
- **Aceptado:** consultas por foco y por estado, mosaicos de pendientes y hechos, y el dashboard "policy-sale · Avance y backlog". La auditoría encontró referencias desfasadas a `X-Operator`, índices incompletos y frases demasiado cercanas al enunciado, y se corrigieron. En los diagramas se corrigieron seis SVG y se agregó la entidad OPERATORS al modelo de datos.
- **Cambiado:** el widget de lista de pendientes no cargaba al configurarlo por API; se quitó y se explicó cómo añadirlo a mano.
- **Verificación:** revisión visual del dashboard en el navegador y lectura de las 33 páginas de la wiki.
- **¿Puedo explicarlo?:** sí (Edgar, 7 dic 2026).

### Fase 5. Auditoría

#### 10. Auditoría de arquitectura sobre la documentación (4 dic 2026, Claude)
- **Para qué:** revisar qué cubre la documentación y qué le falta, con evidencia.
- **Qué se pidió:** prompt de rol "arquitecto de software senior" con contexto, tarea, restricciones y formato de salida. Texto literal en [`../ia/prompts-literales.md`](../ia/prompts-literales.md). Prompt escrito por Edgar (confirmado el 4 dic 2026).
- **Aceptado:** Edgar pidió resolver los hallazgos de una vez. Se aplicaron los vacíos V1, V2, V3, V7, V9 y V10 (secretos y configuración, contratos de API, estrategia de pruebas, modelo de datos, ADR-0010 como propuesta y ajustes en arc42, checklist e índices) y, de forma parcial, V5 y V8.
- **Descartado o pendiente:** V4 y V6 quedaron pendientes, y el ADR-0010 como Propuesta hasta que Edgar eligiera entre SSE y consulta periódica. Se resolvieron después, el mismo día (entrada 20).
- **Verificación:** la IA leyó el README, `CLAUDE.md`, `docs/`, compose, Dockerfile y CI, y contrastó afirmaciones con búsquedas en el repositorio. No auditó el contenido de los diagramas. Los cambios se revisaron por PR con el CI en verde.
- **¿Puedo explicarlo?:** sí (Edgar, 7 dic 2026).

#### 11. Auditoría de proceso y gobierno (4 dic 2026, Claude)
- **Para qué:** comprobar si el proceso documentado se sostiene en la práctica.
- **Qué se pidió:** prompt de rol "líder técnico de un equipo de ingeniería". Texto literal en [`../ia/prompts-literales.md`](../ia/prompts-literales.md). Prompt escrito por Edgar (confirmado el 4 dic 2026).
- **Aceptado:** Edgar delegó la decisión a la IA. Se aplicó: "desde el primer PR" en lugar de "desde el primer push", ambientes presentados como objetivo, una sola regla de sincronización (primero la wiki y copia a `docs/` en el mismo PR), el criterio de `AB#id` (obligatorio si el commit implementa o cierra una historia) y la nota del DoD que remite a la estrategia de pruebas.
- **Descartado:** el documento de "primer día" y la comprobación automática entre wiki y `docs/` (la wiki está en otro servicio que el CI de GitHub). El commit `89b492e`, de 80 caracteres, quedó como excepción registrada.
- **Registro de IA:** actualizado el 4 dic 2026 con las entradas 14 a 18.
- **Verificación:** el prompt supone un equipo de 4 personas y el proyecto lo hace una; la IA lo señaló y evaluó contra el historial real (28 commits, 7 merges, trailers). No consultó Azure Boards ni GitHub Actions.
- **¿Puedo explicarlo?:** sí (Edgar, 7 dic 2026).

#### 12. Auditoría de producto y alcance (4 dic 2026, Claude)
- **Para qué:** revisar si el alcance, los casos de uso y las renuncias cuentan una historia de producto coherente.
- **Qué se pidió:** prompt de rol "Product Owner". Texto literal en [`../ia/prompts-literales.md`](../ia/prompts-literales.md). Prompt escrito por Edgar (confirmado el 4 dic 2026).
- **Aceptado:** Edgar delegó la decisión a la IA. Se aplicaron las nueve decisiones de producto: canal de venta simulado, regla de pagos en estado final, estado REFUNDED para cerrar el reverso manual, sin cancelación, un solo operador con caso de uso de iniciar sesión, filtros de la consola, borrado de datos solo como diseño y umbral de orden atascada igual al del SLO. También se agregaron CU-11, CU-12 y la regla de prueba RC-14.
- **Cambiado:** la inconsistencia de telemetría se resolvió corrigiendo `decisiones-y-renuncias.md` y no arc42.
- **Pendiente de Edgar (resuelto en la entrada 20):** los recortes "consulta periódica en lugar de SSE" y "reconciliar solo ISSUING" (ADR-0010 y P-15). Edgar mantuvo SSE y las dos reconciliaciones, sin recorte.
- **Verificación:** lectura de casos de uso, decisiones y renuncias, arc42 y ADR. Los recortes se ordenaron por valor y riesgo porque no se consultaron las horas de Boards.
- **¿Puedo explicarlo?:** sí (Edgar, 7 dic 2026).

#### 13. Auditoría de coherencia entre artefactos (4 dic 2026, Claude)
- **Para qué:** encontrar incoherencias y afirmaciones sin verificar antes de la entrega.
- **Qué se pidió:** prompt de rol "auditor independiente de documentación técnica". Texto literal en [`../ia/prompts-literales.md`](../ia/prompts-literales.md). Prompt escrito por Edgar (confirmado el 4 dic 2026).
- **Aceptado:** de los 16 hallazgos, la mayoría quedó resuelta con las auditorías anteriores; se corrigieron además el ADR-0009 (A-02) y el simulador, que pasa a ser un solo binario en `simulator/cmd/simulator` (A-12). Edgar comprobó en GitHub Actions que la CI #8 está en verde (A-13).
- **Descartado:** A-14 (pesos y temas de los bloques en la wiki): Edgar decidió dejarlo como está. A-16 (numeración de los diagramas) se dejó sin cambios por ser cosmético.
- **Pendiente:** ninguno; A-07 (confirmar "¿Puedo explicarlo?" en cada entrada) se respondió el 7 dic 2026, ver la sección 3.
- **Verificación:** búsquedas de texto en el repositorio, conteos sobre `git log` y lectura de `ci.yml`. Lo que requiere Actions, Boards, diagramas o código quedó en una lista aparte.
- **¿Puedo explicarlo?:** sí (Edgar, 7 dic 2026).

### Fase 6. Cierre de pendientes

#### 14. Protección de `main`, P-25 (4 dic 2026, Claude)
- **Para qué:** decidir si se protege la rama principal en GitHub.
- **Qué se pidió:** revisar y aplicar la protección de `main` del backlog.
- **Aceptado:** no aplicable con el plan actual. GitHub avisa que las reglas de protección no se aplican en repositorios privados de cuentas gratuitas, y la evaluación no la exige. No se creó ninguna regla; queda el criterio de reversión (activarla si el repositorio pasa a público o a un plan de pago, o si se suma más gente).
- **Cambiado:** el ADR-0009, arc42, la Convención de commits y las decisiones pasaron de "pendiente" a "cerrado como no aplicable"; el texto viejo del ADR-0009 se corrigió con la Auditoría 4.
- **Verificación:** el aviso de GitHub al intentar crear la regla.
- **¿Puedo explicarlo?:** en estudio (Edgar, 7 dic 2026).

#### 15. Integración continua y métricas DORA, P-17 (4 dic 2026, Claude)
- **Para qué:** dejar el CI en verde y definir cómo se medirán las métricas DORA.
- **Qué se pidió:** documentar el CI y las métricas DORA en el README y en la wiki.
- **Aceptado:** sección de integración continua en el README, página [Métricas DORA](metricas-dora.md) con la forma de calcular cada métrica, y enlace a una ejecución en verde en `main`. Hoy el CI solo ejecuta el job de detección porque aún no hay código.
- **Cambiado:** las decisiones y arc42 se alinearon con el cierre de P-25 en el mismo cambio.
- **Verificación:** ejecución del CI en verde en el PR y en `main`. Edgar comprobó en Actions que la CI #8 está en verde (A-13).
- **¿Puedo explicarlo?:** en estudio (Edgar, 7 dic 2026).

#### 16. Versiones base de los contenedores, P-12 (4 dic 2026, Claude)
- **Para qué:** usar versiones vigentes de los lenguajes y de la base de datos.
- **Qué se pidió:** revisar las versiones base con las páginas oficiales.
- **Aceptado:** Go 1.27, .NET 10 (LTS), Node 26 (LTS) y PostgreSQL 17.
- **Cambiado:** Go y Node se actualizaron en los Dockerfile y en el CI, y las versiones se registraron en `CLAUDE.md` y en arc42 §2.
- **Verificación:** páginas oficiales de cada proyecto y CI en verde. P-12 sigue en curso: `docker compose up` completo se comprueba cuando los servicios tengan código.
- **¿Puedo explicarlo?:** en estudio (Edgar, 7 dic 2026).

#### 17. README maestro, secciones 3, 6 y 7, P-24 (4 dic 2026, Claude)
- **Para qué:** avanzar el README de entrega.
- **Qué se pidió:** completar el diagrama de arquitectura, las decisiones y renuncias, y la parte del reporte de IA que ya se podía escribir.
- **Aceptado:** secciones 3 (diagrama de contenedores) y 7 (decisiones y renuncias) cerradas; reporte de IA con las herramientas usadas y tres casos de error reales de este proyecto (enlaces de la wiki, horas del plan "perdidas" y diagrama dado por huérfano) con la forma en que se detectó cada uno.
- **Pendiente:** secciones 2 (video) y 5 (móvil). Las partes 6.2, 6.4 y 6.5 se completaron en la entrada 19.
- **Verificación:** CI en verde en `main`.
- **¿Puedo explicarlo?:** en estudio (Edgar, 7 dic 2026).

#### 18. Aplicación de los hallazgos de las cuatro auditorías (4 dic 2026, Claude)
- **Para qué:** convertir las salidas de las auditorías en cambios revisados.
- **Qué se pidió:** una auditoría a la vez; Edgar pidió resolver la 1 de una vez y delegó a la IA las decisiones de las auditorías 2 y 3. En la 4 decidió dejar como está el hallazgo A-14.
- **Aceptado:** cada auditoría se aplicó en una rama propia, con cambios primero en la wiki y luego copiados a `docs/`, un PR por auditoría con merge commit y CI en verde. El estado de cada hallazgo figura al final de cada página de auditoría.
- **Descartado:** el documento de "primer día" (Auditoría 2), la comprobación automática wiki y `docs/`, y la renumeración de diagramas.
- **Verificación:** CI en verde en cada PR; lectura de los textos cruzados entre wiki y repositorio. No se verificó contra código, porque no existe.
- **¿Puedo explicarlo?:** en estudio (Edgar, 7 dic 2026).

#### 19. Reporte de IA, partes 6.2, 6.4 y 6.5, P-24 (4 dic 2026, Claude)
- **Para qué:** completar el reporte de IA del README maestro.
- **Qué se pidió:** seguir con P-24 en orden y completar las tres partes pendientes del reporte de IA.
- **Aceptado:** el borrador completo, sin cambios de Edgar: la bitácora de ocho prompts (6.2), el método de revisión con IA sobre la documentación y cómo se aplicará al código (6.4) y la política de ocho reglas (6.5). La IA lo armó solo con lo ya documentado en este registro, las auditorías, las Reglas de trabajo, `CONTRIBUTING.md` y `CLAUDE.md`. Dos puntos nuevos propuestos por la IA, confirmados por Edgar: la regla 6 de la política (datos que no se comparten con la IA) y los cinco pasos de revisión del código en 6.4.
- **Verificación:** lectura del borrador por Edgar y contraste de cada dato con este registro y con las páginas de auditoría. CI en verde en el PR.
- **¿Puedo explicarlo?:** en estudio (Edgar, 7 dic 2026).

#### 20. Cierre de decisiones de diseño abiertas (4 dic 2026, Claude)
- **Para qué:** dejar definido lo que bloqueaba las historias de código (P-08 a P-16 y P-12) antes de implementar.
- **Qué se pidió:** cerrar primero las decisiones pendientes y que la IA sugiriera cómo hacerlo rápido.
- **Aceptado:** Edgar aprobó todas las propuestas de la IA ("ok a todas"): ADR-0010 aceptada con SSE; la reconciliación de P-15 mantiene ISSUING y PAYMENT_PENDING; valores de partida de resiliencia en el ADR-0005 (espera de 10 s hacia el emisor, 5 reintentos con espera de 1 a 16 s y jitter de ±20 %, circuit breaker de 5 fallos, 30 s y 2 éxitos, reconciliación cada 5 min en lotes de 50 con 3 intentos); `SolicitudInválida` se devuelve como `ErrorDeNegocio`; `DELETION_REQUESTS` entra al modelo de datos y al diagrama entidad-relación; `SEARCH_HASH_KEY` no se rota hasta tener el recálculo de hashes. También se cerró V6 y se retiraron pendientes obsoletos de arc42 y Operación en AWS.
- **Cambiado:** nada respecto de la propuesta. Los valores de resiliencia son de partida, sin medición, y se recalibran con las pruebas de caos.
- **Verificación:** el XML del diagrama se validó; los enlaces y las tablas se contrastaron entre la wiki y `docs/`. No se abrió el `.drawio` en draw.io ni se regeneró el SVG del ER de la wiki, si existe.
- **¿Puedo explicarlo?:** en estudio (Edgar, 7 dic 2026).

### Fase 7. Consistencia del modelo y del circuito de pago

#### 21. Consistencia del modelo de datos y del circuito de pago (5 dic 2026, Claude)
- **Para qué:** cerrar, antes de escribir código, los huecos del modelo de datos, del circuito de pago y de `POST /orders`, y dejar los documentos y diagramas coherentes con lo decidido.
- **Qué se pidió:** Edgar pidió revisar si el modelo de datos tenía faltantes para los desarrollos previstos, conservar la huella de los intentos de reconciliación, y que el flujo y el proceso del pago fueran consistentes y coherentes (preguntó cómo quedaba el flujo cuando el aviso de pago llega antes de que exista el pago). Después pidió documentar lo decidido y validar todos los diagramas.
- **Aceptado:** Edgar confirmó cada punto: columnas nuevas (`vehicle_type`, `WEBHOOK_EVENTS` con `order_id`, `provider_payment_id`, `provider_event_id` y `received_at`, fechas de creación y actualización), intentos de reconciliación como eventos `RECONCILIATION_ATTEMPT`, migraciones SQL numeradas, las cinco reglas del [ADR-0011](../adr/0011-consistencia-del-circuito-de-pago.md) y el comportamiento de `POST /orders` (`202` con el estado actual, `Idempotency-Key` obligatoria, `422`, Problem Details, clave de API del canal de venta). La reconciliación pasa a cubrir los cuatro estados no finales.
- **Cambiado:** la IA propuso primero que el aviso de pago se ligara por el pago, con `payment_id` opcional; al preguntar Edgar cómo lo resolvía el flujo, se cambió a ligarlo por `orderId`. La alternativa de enviar la creación del pago por el outbox se descartó porque obliga a rehacer cuatro diagramas.
- **Descartado:** nada del alcance. Quedan fuera, por depender de otra decisión abierta, las referencias al simulador en los diagramas.
- **Verificación:** la IA comparó los 24 diagramas con las decisiones: 9 páginas estaban desactualizadas y faltaban el estado REFUNDED y la transición de FAILED a REFUND_REQUIRED, ya decididos antes. Tras actualizarlos se validó el XML (sin identificadores duplicados ni referencias rotas) y los enlaces relativos de `docs/`. Un error de la IA: al reescribir el índice de ADR se le quedó fuera una línea; se detectó al comparar con el repositorio y se corrigió. Pendiente: revisión visual de los diagramas en draw.io y regenerar el SVG del ER de la wiki.
- **¿Puedo explicarlo?:** sí (Edgar, 7 dic 2026).

### Fase 8. Estimación y contratos

> Las entradas 22 a 31 se reconstruyeron el 7 dic 2026 a partir del historial de git, del tablero y de la conversación, porque no se registraron al momento de hacerse. En lo que el historial no muestra (el texto exacto de cada prompt, lo que se descartó en cada paso) el campo dice «no se conserva»: el 7 dic 2026 Edgar dijo que no recuerda el texto, y no se rellena de memoria.

#### 22. Libro de estimación, escala y reembolsos (5 dic 2026, Claude)
- **Para qué:** responder el bloque de estimación y justificar la escala de referencia y la ausencia de reembolsos automáticos (P-22 y P-23).
- **Qué se pidió:** no se conserva el texto del prompt; Edgar no lo recuerda (7 dic 2026).
- **Aceptado:** el libro de estimación con rango y supuestos (`docs(estimacion)`) y el documento de escala y reembolsos (`docs/arquitectura/escala-y-reembolsos.md`), que declara que sus números son los del enunciado, sin pruebas de carga.
- **Verificación:** commits del 5 dic en `main`, con CI en verde. No se contrastaron las horas con el tablero en esta entrada.
- **¿Puedo explicarlo?:** en estudio (Edgar, 7 dic 2026).

#### 23. Contratos de API (6 dic 2026, Claude)
- **Para qué:** fijar cómo hablan entre sí el canal de venta, el orquestador, el servicio de emisión, la pasarela y la consola, antes de codificar.
- **Qué se pidió:** no se conserva el texto del prompt; Edgar no lo recuerda (7 dic 2026).
- **Aceptado:** cabecera, cuerpo y tope de `POST /orders`; receptor de webhooks de pago con firma `X-Signature` (HMAC-SHA256 del cuerpo crudo); llamada del orquestador al servicio de emisión con `X-Api-Key`; contrato del simulador; aclaración de avisos adelantados, estado del pago y `paymentId` distinto (`docs(api)`).
- **Verificación:** los contratos se contrastaron después con el código (auditoría técnica, entrada 28); las pruebas de contrato compartidas entre Go y C# usan `tests/contract/validation-cases.json`.
- **¿Puedo explicarlo?:** en estudio (Edgar, 7 dic 2026).

### Fase 9. Construcción del código

#### 24. Orquestador y simulador (6 dic 2026, Claude)
- **Para qué:** construir el Bloque 1 en Go: órdenes, pagos, outbox, resiliencia, reconciliación y los terceros simulados.
- **Qué se pidió:** no se conserva el texto del prompt; Edgar no lo recuerda (7 dic 2026).
- **Aceptado (según el historial):** migraciones y `/health`; dominio de órdenes y repositorio en PostgreSQL; `POST /orders` con cotizador y pasarela; webhooks firmados, duplicados y fuera de orden; protección de placa y documento (ADR-0007); outbox con relay, reintentos, DLQ y breaker del emisor; breakers del cotizador y la pasarela; reconciliación de los cuatro estados no finales; simulador con cotizador, pasarela y emisor legado con caos. Varios `fix` posteriores corrigieron lo que la revisión encontró (pagos aprobados adelantados, cifrado con contexto, endurecer el relay, plazo por llamada).
- **Cambiado y descartado:** no se conserva.
- **Verificación:** pruebas con `go test -race`, `go vet` y el e2e; la auditoría técnica del 6 dic (entrada 28) revisó el resultado.
- **¿Puedo explicarlo?:** en estudio (Edgar, 7 dic 2026).

#### 25. Servicio de emisión en C#, P-14 (6 dic 2026, Claude)
- **Para qué:** capa anticorrupción hacia el emisor legado, con contrato limpio y resultados tipados.
- **Qué se pidió:** no se conserva el texto del prompt; Edgar no lo recuerda (7 dic 2026).
- **Aceptado (según el historial):** servicio con resultados tipados (Emitida, ErrorDeNegocio, ErrorTécnico, ResultadoDesconocido), logs JSON con `correlationId` y `externalRef`, y exigencia de la clave de API del orquestador. Las reglas de validación se compartieron con Go mediante casos de contrato.
- **Verificación:** 83 pruebas y formato correcto en la auditoría técnica; `dotnet test` y `dotnet format` en el CI.
- **¿Puedo explicarlo?:** en estudio (Edgar, 7 dic 2026).

#### 26. Consola de operaciones (6 dic 2026, Claude)
- **Para qué:** consola en Next.js, React y TypeScript estricto para el operador.
- **Qué se pidió:** no se conserva el texto del prompt; Edgar no lo recuerda (7 dic 2026).
- **Aceptado (según el historial):** login con token firmado, lista con paginación y orden, detalle de la orden con su línea de tiempo, acciones del operador (reintentar emisión y marcar el reverso) con confirmación y registro de quién las ejecuta, y flujo en vivo por SSE con `LISTEN/NOTIFY` (ADR-0010).
- **Verificación:** 65 pruebas, lint y `tsc` estricto en la auditoría técnica; el job `console` del CI en Node 26.
- **¿Puedo explicarlo?:** en estudio (Edgar, 7 dic 2026).

#### 27. Entorno de un comando, CI y pruebas (6 dic 2026, Claude)
- **Para qué:** que todo levante con un comando y que el CI pruebe los cuatro servicios.
- **Qué se pidió:** no se conserva el texto del prompt; Edgar no lo recuerda (7 dic 2026).
- **Aceptado (según el historial):** `./start.sh`, `HEALTHCHECK` en los cuatro servicios con `service_healthy`, job e2e con el smoke, pruebas de contrato compartidas, `global.json` para fijar el SDK de .NET 10.
- **Verificación:** CI en verde en el PR y en `main`.
- **¿Puedo explicarlo?:** en estudio (Edgar, 7 dic 2026).

### Fase 10. Auditoría técnica y cierre

#### 28. Auditoría técnica del repositorio (6 dic 2026, Claude)
- **Para qué:** revisar el repositorio ya con código: pruebas, análisis estático, archivos sobrantes, arquitectura, documentación y diagramas.
- **Qué se pidió:** prompt de rol "Arquitecto de Software Senior y Auditor Técnico", con cinco pasos: limpieza y archivos basura, validación de la arquitectura, consistencia de documentación y diagramas, deuda técnica y calidad, e informe en Markdown en la carpeta de calidad. Texto literal en [`../ia/prompts-literales.md`](../ia/prompts-literales.md). Prompt escrito por Edgar (confirmado el 7 dic 2026).
- **Aceptado:** el informe [`docs/calidad/auditoria-tecnica-2026-12-06.md`](../calidad/auditoria-tecnica-2026-12-06.md), con 18 mejoras y un checklist de entrega. Dejó explícito lo que no se pudo verificar: el CI en GitHub, la wiki y el tablero, el aspecto visual de los diagramas y el `terraform validate`; la consola se probó con Node 24 y no con Node 26.
- **Verificación:** la IA ejecutó pruebas y análisis en contenedores; no quedó registro adjunto, y el informe da los comandos para repetirlo.
- **¿Puedo explicarlo?:** sí (Edgar, 7 dic 2026).

#### 29. Atención de los hallazgos de la auditoría, PR #53 (6 y 7 dic 2026, Claude y Claude en VS Code)
- **Para qué:** atender el informe en un solo pull request desde `fix/auditoria-hallazgos`.
- **Qué se pidió:** Edgar pidió no dejar nada pendiente y dar los comandos de commit por grupos lógicos; los comandos los ejecuta él en Git Bash. La sesión de VS Code ejecutó los cambios que requerían su equipo (exportar diagramas con draw.io y regenerar circuitos).
- **Aceptado:** se atendieron los puntos de CI (`staticcheck`, `govulncheck`, umbral de cobertura, sin `--if-present`), Dependabot y `SECURITY.md`, `engines` de la consola a Node 26, el smoke con webhook duplicado y fuera de orden, la estrategia de pruebas, los textos de los diagramas 8e y 9e, y los SVG de 8e, 9c y 9e en la wiki. El PR llegó a 28 commits.
- **Cambiado:** el umbral de cobertura iba a ser 60 % para los dos servicios Go; al medir (orquestador 61,0 %, simulador 68,0 %), el del simulador pasó a 65 %.
- **Descartado:** los otros 21 SVG de la wiki no se re-exportaron porque no se encontró el conversor que los generó.
- **Errores de la IA:** (1) un comando de `gh pr create` con un `--body-file` de ejemplo que Edgar ejecutó literal, y el PR #53 salió con el cuerpo de ejemplo; se detectó al ver el PR y se corrigió con `gh pr edit`. (2) Dije que había que corregir un «Security Hotspot» de SonarCloud (To review: 1); al abrir la página no había ninguno: era el contador de un filtro, y el problema real era que el análisis se canceló.
- **Verificación:** checks del PR; la IA revisó cada afirmación de la sesión de VS Code contra el repositorio.
- **¿Puedo explicarlo?:** sí (Edgar, 7 dic 2026).

#### 30. TypeScript 7 en Dependabot y validación del Terraform (7 dic 2026, Claude)
- **Para qué:** resolver un fallo del CI aparecido tras fusionar y cerrar la verificación de Terraform.
- **Qué se pidió:** Edgar mostró el log del job `console` en rojo («typescript-eslint does not support TS 7.0»).
- **Aceptado:** la IA comparó el lockfile de la rama (TypeScript 6.0.3) con la ruta del error y dedujo que era un PR de Dependabot; lo confirmó Edgar al ver la lista de ejecuciones (PR #59, TypeScript 6.0.3 a 7.0.2). Se cerró el #59 y se agregó a `dependabot.yml` una regla que ignora los saltos mayores de TypeScript (PR #63). `terraform validate` pasó con Terraform 1.9 y el proveedor AWS v6.75.0 (PR #65), y se corrigieron arc42 y Operación en AWS, que decían «no validado» (PR #66).
- **Errores de la IA:** el primer comando de Docker para validar Terraform falló (`terraform has no command named "sh"`) porque la imagen oficial ya trae `terraform` como comando de entrada; se corrigió con `--entrypoint sh`. Además, la causa del fallo era una hipótesis hasta que Edgar mostró la lista de ejecuciones; se le pidió la rama antes de actuar.
- **Verificación:** CI #120 y #123 en verde en `main`; salida de `terraform validate`.
- **¿Puedo explicarlo?:** sí (Edgar, 7 dic 2026).

#### 31. Validación del avance contra el enunciado (7 dic 2026, Claude)
- **Para qué:** comprobar que no falte nada de lo pedido por la evaluación antes de empezar los focos 2 y 3.
- **Qué se pidió:** Edgar compartió el PDF de la evaluación y pidió validar que no faltara nada de lo hecho.
- **Aceptado:** la IA contrastó el enunciado con el repositorio y encontró huecos en bloques ya dados por hechos: en el Bloque 4, el razonamiento de las alternativas de AWS, la primera partida de costo que se dispara al crecer 10 veces, las alertas que deliberadamente no se disparan, y el borrado en caché y almacenamiento analítico; en el simulador, el 5 % de peticiones con formato inválido y el 10 % de duplicados por defecto; y en el registro de IA, las entradas posteriores al 5 dic.
- **Verificación:** búsquedas de texto en el repositorio y lectura del código del simulador (`chaos.go`).
- **¿Puedo explicarlo?:** sí (Edgar, 7 dic 2026).

#### 32. Colección de Postman para el flujo de punta a punta y la resiliencia (7 dic 2026, Claude y Claude en VS Code)
- **Para qué:** tener una colección ejecutable con `newman` que pruebe el flujo de la orden, el caos del simulador y la idempotencia, además del smoke e2e.
- **Qué se pidió:** Edgar escribió un prompt de rol «QA Automation Engineer» para ejecutarlo en la sesión de VS Code, que escanea el código y genera la colección. Texto literal de su primer borrador (10:06):

> Actúa como un QA Automation Engineer. Necesito que analices todo el workspace actual y generes una Colección de Postman (en formato JSON) para probar el flujo de punta a punta y la resiliencia del sistema.
>
> **Tareas a realizar:**
> 1. Escanea el código (rutas, controladores, DTOs, docker-compose.yml) para identificar los puertos reales, los endpoints exactos y los esquemas JSON de entrada/salida.
> 2. Genera el JSON de la colección de Postman con las siguientes carpetas:
>
> - **Happy Path:** Crear orden (con `Idempotency-Key`), simular webhook de pago, consultar estado final.
> - **Caos y Resiliencia:** Peticiones para activar el caos en el simulador, disparar una orden en medio del fallo, verificar que no se pierda (estado fallido/encolado) y recuperar el sistema.
> - **Reglas de Negocio e Idempotencia:** Enviar la misma `Idempotency-Key` dos veces, enviar webhook duplicado, y enviar webhook con firma inválida (debe fallar).
>
> **Requisitos estrictos del JSON:**
> - **Variables de Entorno:** Define `base_url`, `idempotency_key` y `order_id`.
> - **Tests Automáticos (Scripts):** En cada request, incluye validaciones de status code y scripts que extraigan el ID de la respuesta (`pm.environment.set(...)`) para usarlo automáticamente en la siguiente petición.
> - **Nombres exactos:** Usa las rutas y los campos que hayas encontrado en el código, no inventes.
>
> **Salida:**
> Entrégame únicamente el bloque de código JSON crudo listo para guardar como `e2e-collection.postman_collection.json`, y al final un comando corto de cómo ejecutarlo usando `newman`.

- **Cambiado:** antes de ejecutarlo, la IA del chat revisó el borrador contra el `docker-compose.yml` y los `.env` y señaló cinco huecos, que se incorporaron a una versión reestructurada del prompt (la que se ejecuta): (1) la firma del webhook necesita un script previo con HMAC y su secreto como variable; (2) hay dos servicios, el orquestador (`127.0.0.1:8080`) y el simulador (`127.0.0.1:8081`, donde vive `POST /chaos`), y el borrador tenía una sola `base_url`; (3) `POST /orders` exige la cabecera `X-Api-Key`; (4) el secreto del webhook no debe copiarse del `.env` al JSON; (5) el caos debe revertirse al final para no alterar el smoke ni las corridas siguientes. También se pidió escribir los archivos en `tests/postman/` en lugar de imprimir el JSON completo, sin modificar código y sin el perfil `annex-b`.
- **Aceptado y descartado:** pendiente; se registra cuando la sesión de VS Code entregue la colección y se revise.
- **Verificación prevista:** leer la colección contra el código (rutas, cabeceras, códigos de estado y cuerpos) y correrla con `newman` sobre el sistema levantado en limpio, antes de que entre al pull request. Las afirmaciones de la sesión de VS Code se contrastan con el repositorio, como en el resto del proyecto.
- **¿Puedo explicarlo?:** sí (Edgar, 7 dic 2026, 10:14). Se refiere al prompt y a su cambio; el resultado se revisa cuando llegue la colección.

## 6. Pendiente de registrar

El trabajo siguiente con IA (los huecos de las entradas 31, los focos 2 y 3 y las secciones 2 y 5 del README) se registra al hacerse, con lo que Edgar acepte, cambie y descarte en cada caso, y no al final.
