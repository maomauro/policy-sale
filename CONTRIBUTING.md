# Guía de contribución

## Flujo de trabajo

1. Toda tarea parte de un elemento del backlog en Azure Boards (historia, tarea o bug).
2. Crear una rama desde `main` con el nombre `tipo/<id>-descripcion-corta`, por ejemplo `feature/241-idempotencia-post-orders`. La estrategia de ramas definitiva (trunk-based o Git flow) se fija en un ADR.
3. Abrir un Pull Request hacia `main` enlazado al elemento de trabajo.
4. Merge solo con revisión aprobada y pipeline en verde.

## Commits

[Conventional Commits](https://www.conventionalcommits.org/): `feat`, `fix`, `docs`, `refactor`, `test`, `chore`, `ci`.

```
feat(orders): agrega idempotencia en POST /orders
```

## Versionado

SemVer (`MAJOR.MINOR.PATCH`). Los cambios relevantes se registran en `CHANGELOG.md`.

## Definition of Ready

- Historia con criterios de aceptación verificables.
- Dependencias identificadas.
- Estimada y priorizada.

## Definition of Done

- Código revisado y fusionado en `main`.
- Pruebas automáticas que cubren el cambio, en verde en el pipeline.
- Sin hallazgos nuevos en el checklist de seguridad (OWASP Top 10).
- Documentación actualizada en `docs/` (arc42, ADR o diagramas si aplica).
- Sin secretos en el código ni en el historial.

## Decisiones de arquitectura

Toda decisión que afecte la estructura, un contrato o una dependencia clave se registra como ADR en `docs/adr/`.

## Seguridad

- Nunca subir secretos: usar variables de entorno y `.env.example` sin valores reales.
- Los datos personales (placa, documento) se cifran y se enmascaran al mostrar.
