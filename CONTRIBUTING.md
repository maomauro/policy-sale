# Guía de contribución

Resumen de las reglas de trabajo. Las reglas completas están en la wiki del proyecto (fuente única): [Convención de commits y ramas](https://dev.azure.com/maomauroc/policy-sale/_wiki/wikis/policy-sale.wiki?pagePath=/Proceso/Convencion%20de%20commits).

## Flujo de trabajo

1. Toda tarea parte de un elemento del backlog en Azure Boards (historia, tarea o bug).
2. Crear una rama corta desde `main` con el nombre `tipo/descripcion-corta`, por ejemplo `feat/idempotencia-post-orders`. Los tipos son los de los commits. Si la rama corresponde a una historia, se puede anteponer su id (`feat/241-idempotencia-post-orders`).
3. Abrir un Pull Request hacia `main` con la plantilla del repositorio y enlazado al elemento de trabajo cuando aplique.
4. Integrar con CI en verde y autorrevisión con el checklist del PR. Método de integración: merge commit o rebase; no squash, para conservar los commits.
5. Borrar la rama al fusionar.
6. En los fork del code review, los PR se abren solo dentro del fork; nunca contra el repositorio original.

Estrategia: trunk-based ligero. `main` siempre estable; sin `develop` ni `release/*`.

## Commits

[Conventional Commits](https://www.conventionalcommits.org/) en español: `tipo(alcance): resumen en imperativo`, hasta 72 caracteres y sin punto final. Tipos: `feat`, `fix`, `docs`, `refactor`, `test`, `chore`, `ci`, `build`. Un cambio lógico por commit. Pie `AB#id`: obligatorio si el commit implementa o cierra una historia del tablero; opcional en cambios de proceso o documentación general.

```
feat(orders): agrega idempotencia en POST /orders
```

## Versionado

SemVer (`MAJOR.MINOR.PATCH`) con tags sobre `main`. Los cambios relevantes se registran en `CHANGELOG.md`.

## Definition of Ready

- Tiene un objetivo claro y valor para el negocio.
- Tiene criterios de aceptación verificables.
- Está estimada y cabe en el sprint.
- Sus dependencias están identificadas.
- Está enlazada al caso de uso o a la decisión que la origina.

## Definition of Done

- Cumple todos sus criterios de aceptación.
- Tiene pruebas automatizadas que pasan, con cobertura en las reglas críticas.
- Linter y análisis estático sin errores. Cómo se verifica hoy cada punto: `docs/calidad/estrategia-de-pruebas.md`.
- El pipeline de CI está en verde.
- Sin secretos en el código y con las revisiones de seguridad aplicables.
- Documentación actualizada (arc42, ADR o README según corresponda); la wiki es la fuente única: se edita primero y se copia a `docs/` en el mismo PR.
- Revisada mediante pull request.

## Decisiones de arquitectura

Toda decisión que afecte la estructura, un contrato o una dependencia clave se registra como ADR en `docs/adr/`.

## Seguridad

- Nunca subir secretos: usar variables de entorno y `.env.example` sin valores reales.
- Los datos personales (placa, documento) se cifran y se enmascaran al mostrar.
