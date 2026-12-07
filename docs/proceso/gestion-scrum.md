# Gestión Scrum

> Fuente: wiki del proyecto (`Proceso/Gestión Scrum`), copiada el 2026-12-07. El backlog y el plan viven en Azure Boards (proyecto privado); el resumen del backlog con sus estados está en [`backlog.md`](backlog.md).

## Jerarquía en Boards
Épica → Feature → Product Backlog Item (historia de usuario) → Task.

## Focos, áreas y sprints
El trabajo se separa por foco, cada uno con su área y su sprint, para no mezclar el backlog de la solución con el resto.

| Foco | Área (Area Path) | Épica | Sprint | Fechas |
|---|---|---|---|---|
| 1 · policy-sale | `policy-sale` | E1, E2, E3 | Sprint 1 · policy-sale | 2 a 4 dic 2026 |
| 2 · Evaluación técnica y liderazgo | `policy-sale\Evaluación técnica` | E4 | Sprint 2 · Evaluación técnica | 5 a 6 dic 2026 |
| 3 · Cierre y entrega | `policy-sale\Cierre y entrega` | E5 | Sprint 3 · Cierre y entrega | 7 dic 2026 (hasta la mañana) |

Prioridad: primero el foco 1; el foco 2 empieza al cerrar el foco 1; el foco 3 al cerrar los focos 1 y 2. Los sprints no se solapan en el calendario de Azure (Delivery Plans no carga iteraciones con fechas superpuestas); si el foco 1 necesita el sábado 5 de dic, se trabaja ese día sin mover las fechas de las iteraciones.

Decisión del 7 dic 2026: solo se entregan el foco 1 y el foco 3. El foco 2 se declara no entregado (ver [Decisiones y renuncias](../adr/decisiones-y-renuncias.md)).

## Convenciones
- Azure Boards es la fuente oficial del estado y del avance del trabajo.
- Cada elemento lleva su ID corto (P-xx, A-xx, C-xx) en el título.
- Los casos de uso (CU-xx) se citan en la descripción de la historia correspondiente y la página de [Casos de uso](../casos-de-uso.md) cita de vuelta la historia (#ID).
- Las decisiones se enlazan a su ADR.
- El equipo trabaja de lunes a domingo durante este periodo.
- Reglas generales del trabajo: [Reglas de trabajo](reglas-de-trabajo.md).

## Ambientes y promoción
**Objetivo, todavía no es práctica.** El esquema previsto es dev → QA → staging → producción, con promoción por pipeline y métricas DORA (frecuencia de despliegue, lead time, MTTR, tasa de fallo de cambios) desde el diseño del pipeline.

**Hoy:** solo existe el entorno local con `docker-compose`. No hay ambientes remotos ni pipeline de despliegue; el CI ejecuta lint y pruebas. Las métricas DORA se miden sobre `main` mientras no haya despliegue (ver [Métricas DORA](metricas-dora.md)).

## Ramas y versionado
Convención de commits y estrategia de ramas (trunk-based, [ADR-0009](../adr/0009-estrategia-de-ramas-y-de-integracion.md)) en [Convención de commits y ramas](convencion-de-commits.md). Versionado semántico (SemVer).
