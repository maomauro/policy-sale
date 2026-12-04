# policy-sale

Plataforma de venta de pólizas de seguro de vehículos: cotización, pago y emisión, con orquestación resiliente. Una orden no se pierde ni se duplica aunque los terceros fallen.

> Estado: **en construcción**. Las secciones pendientes están marcadas.

## 1. Cómo levantar todo en un comando

```bash
cp .env.example .env   # completar las variables sin valor
docker compose up --build
```

Levanta PostgreSQL, el simulador, el servicio de emisión, el orquestador (puerto 8080) y la consola (puerto 3000). Hasta que los servicios tengan código, solo se puede levantar PostgreSQL con `docker compose up postgres`.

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

## 5. Arquitectura móvil

Pendiente.

## 6. Reporte de IA

Estado: en construcción. Las partes pendientes están marcadas. La bitácora completa de uso, con lo que se aceptó, cambió y descartó en cada caso, está en el registro de IA de la wiki del proyecto y se resume aquí.

### 6.1 Herramientas usadas y para qué

| Herramienta | Para qué |
|---|---|
| Claude, en un único chat del proyecto DevCore | Análisis del alcance, diseño de la arquitectura, borradores de ADR, arc42 y diagramas, estructura del repositorio, redacción de commits y PR, y auditorías de la documentación |
| Claude con acceso a Azure DevOps (desde ese mismo chat) | Crear y mantener el backlog, el plan y la wiki, y validar enlaces y estados |
| Navegador integrado de Claude | Comprobar visualmente la wiki, los diagramas, GitHub y el tablero |

Todo lo que genera la IA pasa por revisión antes de entrar: cada decisión de arquitectura la elige y la acepta una persona, y cada cambio llega por rama y pull request con CI en verde.

### 6.2 Bitácora de prompts

Pendiente.

### 6.3 La alucinación

Casos reales de este proyecto en los que la IA se equivocó, y cómo se detectaron:

1. **Enlaces de la wiki que no funcionaban.** La IA validó los enlaces comparando las rutas con los guiones normalizados, y los dio por buenos. Al abrirlos en Azure DevOps, varios mostraban "Page does not exist", porque Azure resuelve las rutas de otra forma. Se detectó al hacer clic en los enlaces, no leyendo las rutas. Se corrigió renombrando las páginas y se verificó recorriendo todos los enlaces.
2. **Horas del plan "perdidas".** La IA afirmó que las horas planificadas se habían perdido en el tablero. No era cierto: estaban en las descripciones de las historias. Al restaurarlas, se vio que la estimación que la IA había puesto era inflada (76 h frente a unas 33 h reales). Se detectó al contrastar las descripciones con el campo de esfuerzo.
3. **Diagrama dado por huérfano.** La IA propuso eliminar un diagrama SVG como si no se usara, pero estaba incrustado en una página. Se detectó al comprobar las referencias antes de borrar; el diagrama se conservó y se actualizó.

La lección común: la IA da por verificado lo que solo comprobó por texto. Por eso cada cambio se valida por la vía que usará quien lo lea (abrir el enlace, mirar el tablero, correr el CI).

### 6.4 IA aplicada al code review

Pendiente.

### 6.5 Política de uso de IA para el equipo

Pendiente.

## 7. Decisiones y renuncias

Si falta tiempo se recorta alcance funcional, no calidad. El registro completo está en [`docs/adr/decisiones-y-renuncias.md`](docs/adr/decisiones-y-renuncias.md) y las decisiones de arquitectura, en los [ADR](docs/adr/README.md).

### Qué se dejó fuera y por qué

| Renuncia | Motivo |
|---|---|
| App móvil y notificaciones al cliente (prototipo opcional) | Fuera del alcance construido; se entregan por documento las decisiones de arquitectura móvil |
| Telemetría vehicular opcional | No se construye; si se usara, quedaría fuera del camino crítico de la compra |
| Cancelación de órdenes y interfaz de cliente final | No hay cancelación: las órdenes sin completar vencen por `valid_until`. El canal de venta es simulado |
| Peajes, asistencias y analítica | Son contexto de la plataforma, no parte de la solución |
| Cola SQS | La cola es una tabla outbox en PostgreSQL; basta para el pico de 50 rps y deja una ruta de crecimiento |
| Redis o caché | Innecesario a esta escala |
| Reembolsos automáticos | Una orden pagada que no se puede emitir queda en REFUND_REQUIRED y la resuelve una persona, para no mover dinero ante un resultado incierto |
| Proveedor de identidad externo (OIDC) para la consola | Se usa autenticación mínima propia; el proveedor externo es el camino a producción |
| Protección de la rama `main` en GitHub | GitHub no la aplica en repositorios privados de cuentas gratuitas; la disciplina de rama y pull request con CI en verde la reemplaza |

### Qué se haría con más tiempo

- Publicar en SQS desde el relay del outbox y usar un proveedor de identidad externo con doble factor para la consola.
- Desplegar en AWS (ECS Fargate, RDS Multi-AZ) con Terraform y medir las métricas DORA sobre producción.
- Definir los parámetros del job de reconciliación con datos reales y completar la estimación de costos.
- Activar la protección de `main` cuando el repositorio pase a público o a un plan de pago.

---

## Componentes

| Carpeta | Qué es | Tecnología |
|---|---|---|
| `orchestrator/` | Orquestador de órdenes (máquina de estados, outbox, reconciliación) | Go |
| `issuing-service/` | Servicio de emisión; capa anticorrupción del emisor legado | C# / .NET |
| `console/` | Consola de operaciones | Next.js + TypeScript |
| `simulator/` | Simulador de terceros con inyección de caos | Go |
| `mobile/` | Prototipo móvil (opcional) | React Native |
| `review/` | Informe de code review y enlace al PR en el fork | Markdown |
| `lead/` | Liderazgo técnico: plan, ADR, métricas, estimación | Markdown |
| `docs/` | Documentación como código (arc42, ADR, C4, seguridad, operación) | Markdown / draw.io |
| `infra/` | Docker, Compose para local y Terraform para AWS | |
| `tests/` | Pruebas e2e, de contrato y de caos | |

Datos: PostgreSQL (sin caché). Despliegue objetivo: AWS (ECS Fargate, RDS Multi-AZ).

## Integración continua

[![CI](https://github.com/maomauro/policy-sale/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/maomauro/policy-sale/actions/workflows/ci.yml)

GitHub Actions valida cada cambio ([`ci.yml`](.github/workflows/ci.yml)): corre en cada pull request y en cada push a `main`.

- Lint y pruebas por servicio: Go (`go vet` y `go test -race`) para el orquestador y el simulador, .NET para el servicio de emisión y Node para la consola. Cada servicio se activa solo cuando ya tiene código.
- Ejecución en verde: [CI #8 en `main`](https://github.com/maomauro/policy-sale/actions/runs/47271079337). Historial completo en [Actions](https://github.com/maomauro/policy-sale/actions/workflows/ci.yml).
- Métricas DORA: el pipeline está diseñado para medirlas con los datos de GitHub (PR, merges y ejecuciones). Cómo se calcula cada una: [Métricas DORA](https://dev.azure.com/maomauroc/policy-sale/_wiki/wikis/policy-sale.wiki?pagePath=/Proceso/Metricas%20DORA).

## Contribuir

Ver [CONTRIBUTING.md](CONTRIBUTING.md).
