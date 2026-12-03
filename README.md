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

Pendiente: ver [`docs/architecture.md`](docs/architecture.md) y las fuentes editables en [`docs/diagramas/`](docs/diagramas/).

## 4. Decisiones técnicas y por qué

Las decisiones se registran como ADR en [`docs/adr/`](docs/adr/).

Resumen de la arquitectura: hexagonal (puertos y adaptadores) con Screaming Architecture; cada servicio se organiza por dominio y, dentro de cada dominio, `domain`, `application` y `adapters`.

## 5. Arquitectura móvil

Pendiente.

## 6. Reporte de IA

Pendiente.

## 7. Decisiones y renuncias

Pendiente: qué se dejó fuera, por qué y qué se haría con más tiempo.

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

## Contribuir

Ver [CONTRIBUTING.md](CONTRIBUTING.md).
