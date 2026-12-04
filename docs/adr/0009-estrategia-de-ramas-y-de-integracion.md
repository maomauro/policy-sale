# ADR-0009: Estrategia de ramas y de integración en Git

> Fuente: wiki del proyecto, página `/Decisiones/ADR-0009-Estrategia-de-ramas-y-de-integracion`. Sincronizado el 2026-12-04. La wiki es la fuente única: se edita allí y se copia aquí.

**Estado:** Aceptada · **Fecha:** 3 dic 2026 · **Responsable:** Edgar Mauricio Cifuentes Acosta

## Contexto
El proyecto lo desarrolla una sola persona, con revisión final por parte de evaluadores. Hay que definir en qué ramas se trabaja y cómo llegan los cambios a la rama principal. El historial de commits debe ser real e incremental, de modo que se pueda ver cómo evolucionó el trabajo.

## Opciones consideradas

| Opción | Pros | Contras |
|---|---|---|
| A. Git flow (ramas de larga vida: develop, release, hotfix) | Mucho control sobre versiones y publicaciones | Pesado para una persona; más ramas que mantener y fusiones más complejas |
| **B. Trunk-based (ramas cortas que se integran a `main` por pull request)** | Simple; cambios pequeños y frecuentes; `main` siempre refleja el estado actual | Depende de la disciplina, porque `main` puede romperse si no hay controles |
| C. Commits directos a `main`, sin ramas | Lo más rápido | No hay revisión ni espacio para probar un cambio antes de integrarlo; menos trazabilidad |

## Decisión
Opción B.
- Una sola rama principal, `main`, y ramas cortas por cada cambio, con el nombre `tipo/descripcion-corta`.
- Los cambios entran a `main` por **pull request** (solicitud de integración con descripción y revisión).
- La integración usa **merge commit o rebase**, nunca *squash*. El squash fusionaría los commits de la rama en uno solo y borraría el historial incremental.
- Los commits siguen la convención de la wiki (tipo y alcance, en español).

## Consecuencias
- **Buenas:** flujo simple y ligero. El historial se conserva completo. Cada cambio queda asociado a un pull request.
- **Malas:** `main` no tiene protección de rama en GitHub, porque el repositorio es privado en un plan gratuito y GitHub no aplica esas reglas (decisión del 4 dic 2026). Depende de la disciplina de quien integra: PR y CI en verde en cada cambio. Con una sola persona, la "revisión" del pull request es limitada.

## Criterios de reversión
- Si se suman más personas al equipo, se activa la protección de `main` y se exige revisión antes de integrar.
- Si el repositorio pasa a público o a un plan de pago, se activa la protección de `main` (PR obligatorio y CI en verde).
- Si hay que mantener varias versiones publicadas a la vez, se evalúan ramas de versión.
- Si `main` se rompe con frecuencia, se refuerzan las puertas automáticas (pruebas y análisis) antes de integrar.
