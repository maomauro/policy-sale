# Convención de commits y ramas

> Fuente: wiki del proyecto (`Proceso/Convención de commits y ramas`), copiada el 2026-12-07. Es la fuente única de las reglas de Git; [`CONTRIBUTING.md`](../../CONTRIBUTING.md) y [`CLAUDE.md`](../../CLAUDE.md) son resúmenes de esta página. Si algo cambia, se cambia primero en la wiki y luego aquí. La decisión de ramas está en la [ADR-0009](../adr/0009-estrategia-de-ramas-y-de-integracion.md).

El historial de commits debe ser real, descriptivo e incremental, y mostrar cómo evolucionó el trabajo; un solo commit con todo el proyecto no sirve. Todo commit tiene estructura y claridad.

## Reglas de commits

- Un cambio lógico por commit. Nunca un commit gigante.
- Formato: `tipo(alcance): resumen en imperativo`, hasta 72 caracteres y sin punto final.
- Tipos: `feat`, `fix`, `docs`, `refactor`, `test`, `chore`, `ci`, `build`.
- Alcance: el dominio o la carpeta (`orders`, `issuing`, `docs`, `infra`).
- Cuerpo, si el cambio no es trivial: qué cambia y por qué, separado del resumen por una línea en blanco.
- Pie: referencia al elemento de Azure Boards (`AB#id`) y la atribución de IA (`Co-Authored-By` y `Claude-Session`). El `AB#id` es obligatorio cuando el commit implementa o cierra una historia del tablero; es opcional en cambios de proceso o de documentación general que no pertenecen a una historia.
- Ejemplo: `docs(adr): registra la decisión de arquitectura hexagonal`.

## Estrategia de ramas (acordada)

Trunk-based ligero, adecuado para una sola persona y un plazo corto. Aplicada desde el primer PR (3 dic 2026) y confirmada el mismo día.

- `main` siempre estable. Su protección en GitHub (PR obligatorio y CI en verde) **no se activó**: el repositorio era privado en un plan gratuito y GitHub no aplica reglas de protección en ese caso (decisión del 4 dic 2026, P-25). La disciplina la pone quien integra: todo cambio entra por rama y PR, con CI en verde. El criterio de reversión era activarla si el repositorio pasaba a público; **el 7 dic 2026 el repositorio pasó a público**, así que ese criterio se cumplió y queda pendiente decidir si se activa.
- Ramas cortas desde `main`, una por historia o tarea, con nombre `tipo/descripcion-corta`. El tipo es el mismo de los commits: `feat/`, `fix/`, `docs/`, `ci/`, `build/`, `chore/`. Si la rama corresponde a una historia, se puede anteponer su id de Azure Boards (`feat/226-descripcion`).
- Nombres descriptivos y profesionales; evitar nombres genéricos como "mínimo" o "arreglos".
- Cada rama se integra con un PR a `main` y se borra al fusionar.
- Sin `develop` ni `release/*`. Las versiones salen con tags SemVer sobre `main`.

## Pull requests

- Todo PR lleva título y descripción estructurados. El título sigue el formato de commit (`tipo(alcance): resumen`).
- La descripción usa la plantilla del repositorio (`.github/pull_request_template.md`): qué cambia, por qué, cómo probarlo, pendientes fuera del PR y checklist.
- Integración: CI en verde y autorrevisión con el checklist del PR (con una sola persona no hay aprobación de un tercero).
- Método de integración: **Create a merge commit** o **Rebase and merge**, porque conservan los commits individuales. Se evita **Squash and merge**, que junta los commits en uno y reemplaza sus mensajes.

## Code review sobre repositorios de terceros

En los fork del code review, los PR se abren solo dentro del fork y nunca contra el repositorio original. Se registra el SHA revisado en cada fork.

## Remotos

- `origin`: GitHub (principal): https://github.com/maomauro/policy-sale
- `azure`: Azure DevOps (espejo): https://dev.azure.com/maomauroc/policy-sale/_git/policy-sale (proyecto privado)

Los commits y los PR se hacen solo en GitHub. Después de cada cambio en `main` se empuja a los dos remotos: `git push origin main` y `git push azure main`. Las ramas de trabajo se suben igual a los dos: `git push -u origin <rama>` y `git push azure <rama>`.

## Dónde está cada regla

| Lugar | Contenido |
|---|---|
| Esta página | Reglas completas (fuente única) |
| `CONTRIBUTING.md` | Resumen del flujo, commits, versionado, DoR y DoD |
| `CLAUDE.md` | Resumen operativo para Claude Code |
| `.github/pull_request_template.md` | Estructura de la descripción del PR |
| [DoR y DoD](dor-y-dod.md) | Definition of Ready y Definition of Done (referencia) |

## Excepciones registradas

- Los seis commits del primer push (3 dic 2026) se hicieron directo en `main`, antes de que existiera la regla de rama y PR.
- El commit `89b492e` (`docs(readme): completa diagrama, decisiones y renuncias, y reporte de IA parcial`) tiene 80 caracteres y la regla dice hasta 72. Ya estaba publicado y fusionado, así que no se reescribió el historial.

## Registro

### Primer push (3 dic 2026)

Seis commits incrementales en `main`, subidos a los dos remotos. El último es `12e24c3`.

1. `chore: agrega archivos de configuración del repositorio` (`.gitignore`, `.gitattributes`, `.editorconfig`).
2. `docs: agrega README, CONTRIBUTING, CLAUDE.md y CHANGELOG`.
3. `chore: crea la estructura base por servicio y dominio`.
4. `build: agrega Dockerfile por servicio y docker-compose base` (con `.env.example`).
5. `docs(diagramas): agrega las fuentes editables de los diagramas`.
6. `docs: agrega el esqueleto de docs, review, lead y mobile`.

### Primer PR (3 dic 2026)

- Rama: `ci/github-actions-workflow`, un commit: `7411db8 ci: agrega pipeline mínimo de integración continua`. Fusionado con merge commit (PR #1).
- Agrega `.github/workflows/ci.yml` (lint y pruebas por servicio, activados solo cuando el servicio tiene código). Corresponde a P-17.
- El CI corrió en verde en el PR y en `main`. Hoy solo ejecuta el job de detección, porque aún no hay código en los servicios.
- La rama se había nombrado `ci/pipeline-minimo` y se renombró antes del PR. La rama con el nombre anterior ya no existe en los remotos (verificado al intentar borrarla).

### Alineación de reglas (3 dic 2026)

PR #2, rama `docs/alinear-reglas-git`, 3 commits, fusionado con merge commit en `main`. El CI corrió en verde en el PR y en `main`.

1. `docs(contributing): alinea el flujo de ramas, commits y DoD con la wiki`.
2. `docs(claude): documenta ramas, PR y regla del fork en CLAUDE.md`.
3. `chore(github): agrega la plantilla de pull request`.

Desde el primer PR, todo cambio entra por rama y PR.

### Documentación al repositorio, P-26 (3 dic 2026)

Rama `docs/llevar-docs-al-repo`, un commit (`c03a04a`): `docs(arquitectura): lleva arc42, ADR y seguridad de la wiki a docs/`. Fusionado en `main`. Lleva a `docs/` arc42, los tres ADR con su índice, la checklist de seguridad, los casos de uso y el registro de decisiones y renuncias, y deja `docs/architecture.md` como mapa de los diagramas. La wiki sigue siendo la fuente única; cada archivo copiado indica su página de origen y la fecha de sincronización.

### Sincronización de ADR y arc42 (4 dic 2026)

PR #4, rama `docs/sincronizar-adr-0001-0009`, 5 commits, fusionado con merge commit en `main` (`8eb1d6a`). El CI corrió en verde en `main` (CI #8). Lleva a `docs/` los ADR 0001 a 0009 con su índice, arc42, los casos de uso, la checklist de seguridad, el registro de decisiones y renuncias y el archivo `.drawio` alineado con la [ADR-0008](../adr/0008-autenticacion-de-la-consola.md) (sesión autenticada y entidad OPERATORS). El quinto commit corrige los enlaces a la wiki tras renombrar sus páginas a la convención de Azure (guiones simples en el archivo, espacios en el título).

### Protección de `main`, P-25 (4 dic 2026)

No aplicable con el plan actual. GitHub avisa que las reglas de protección no se aplican en repositorios privados de cuentas gratuitas, y el enunciado de la prueba no la exige. No se creó ninguna regla. Criterio de reversión: activar un ruleset en `main` (PR obligatorio, check `detect` requerido, sin forzar push ni borrar) si el repositorio pasa a público o a un plan de pago, o si se suma más gente al equipo.

### Integración continua y métricas DORA, P-17 (4 dic 2026)

Pull request 5, rama `docs/ci-verde-y-dora`, 2 commits, fusionado con merge commit en `main` (`51934e8`). El CI corrió en verde en el PR y en `main` ([ejecución en `main`](https://github.com/maomauro/policy-sale/actions/runs/47348346813)).

1. `docs(readme): agrega la sección de integración continua y métricas DORA`.
2. `docs(adr): alinea decisiones y arc42 con el cierre de P-25`.

El README enlaza una ejecución en verde y la página [Métricas DORA](metricas-dora.md).

### Versiones base de los contenedores, P-12 (4 dic 2026)

Pull request 6, rama `build/actualizar-versiones-base`, 2 commits, fusionado con merge commit en `main` (`9ac663a`). El CI corrió en verde en el PR y en `main`.

1. `build: actualiza Go a 1.27 y Node a 26 en Dockerfile y CI`.
2. `docs: registra las versiones base en CLAUDE.md y arc42`.

Versiones base revisadas con las páginas oficiales: Go 1.27, .NET 10 (LTS), Node 26 (LTS) y PostgreSQL 17. P-12 queda en curso: `docker compose up` completo se comprueba cuando los servicios tengan código.

### README maestro, secciones 3, 6 y 7, P-24 (4 dic 2026)

Pull request 7, rama `docs/readme-secciones-3-6-7`, un commit, fusionado con merge commit en `main` (`b494b71`). El CI corrió en verde en `main` ([ejecución](https://github.com/maomauro/policy-sale/actions/runs/47358305804)).

1. `docs(readme): completa diagrama, decisiones y renuncias, y reporte de IA parcial`.

Cierra las secciones 3 (diagrama de contenedores) y 7 (decisiones y renuncias) y deja el reporte de IA con las herramientas y los casos de error. Siguen pendientes las secciones 2 (video) y 5 (móvil) y las partes 6.2, 6.4 y 6.5.
