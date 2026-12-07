# Métricas DORA y pipeline de CI

> Fuente: wiki del proyecto (`Proceso/Métricas DORA`), copiada el 2026-12-07.

Cómo el pipeline de integración continua ([`ci.yml`](../../.github/workflows/ci.yml)) está pensado para medir las cuatro métricas DORA. Las reglas de integración están en [Convención de commits y ramas](convencion-de-commits.md) y el cierre de cada historia en [DoR y DoD](dor-y-dod.md).

## Qué hace el pipeline

- Corre en cada pull request hacia `main` y en cada push a `main`.
- Lint y pruebas por servicio: Go (`go vet` y `go test -race`) para el orquestador y el simulador, .NET para el servicio de emisión y Node para la consola.
- Cada servicio se activa solo cuando ya tiene código, para que el pipeline no falle mientras la estructura base está vacía. Hoy solo ejecuta el job de detección.
- Ejecución en verde de referencia: [CI #8 en `main`](https://github.com/maomauro/policy-sale/actions/runs/47271079337).

## Cómo se mide cada métrica

Todas salen de los datos que GitHub ya guarda (pull requests, merges y ejecuciones de Actions); no hace falta instrumentación adicional.

| Métrica | Cómo se obtiene | Estado hoy |
|---|---|---|
| Lead time de cambios | Tiempo entre el primer commit de la rama (o la apertura del PR) y su merge a `main` | Medible desde ya |
| Frecuencia de despliegue | Merges a `main` por día. En trunk-based, `main` siempre es desplegable; cuando exista despliegue real, se contarán los despliegues | Aproximada: no hay despliegue |
| Tasa de fallos de cambio | Ejecuciones en rojo en `main` sobre el total de ejecuciones en `main` | Medible desde ya (todas en verde) |
| Tiempo de recuperación (MTTR) | Tiempo entre una ejecución en rojo en `main` y la siguiente en verde | Medible desde ya (sin fallos) |

## Límites

- La solución no está desplegada, así que la frecuencia de despliegue y el MTTR se miden sobre `main` y no sobre producción. Si se despliega a AWS, el pipeline de despliegue se suma al mismo flujo y las métricas pasan a medirse sobre producción.
- Con una sola persona y un plazo corto, las cifras sirven como evidencia de la práctica, no como comparación con otros equipos.
