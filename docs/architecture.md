# Arquitectura

> Fuente: wiki del proyecto, páginas bajo `/Arquitectura/Diagramas`. Sincronizado el 2026-12-03. La wiki es la fuente única: se edita allí y se copia aquí.

Colección de los diagramas de policy-sale. La arquitectura sigue el modelo C4: contexto, contenedores, componentes y código. El detalle por sección está en [`arc42/arc42.md`](arc42/arc42.md).

## Fuente editable

Todos los diagramas están en un solo archivo, [`diagramas/policy-sale-diagramas.drawio`](diagramas/policy-sale-diagramas.drawio) (abrir con draw.io; cada diagrama es una página del archivo).

## Contenido por categoría

| Categoría | Páginas del archivo `.drawio` |
|---|---|
| Situación actual (as-is) | 0a. Situación actual · 0b. Proceso BPMN as-is |
| Proceso to-be (BPMN) | 1 (partes 1 y 2) proceso principal · 1a. procesar webhook · 1b. emisión y capa anticorrupción · 1c. reconciliación (job) · 1d. operaciones (consola) |
| Arquitectura (C4) | 9a. contexto · 9b. contenedores · 9c. componentes del Orquestador · 9d. componentes del Servicio de emisión · 9e. componentes de la Consola · 4. despliegue (docker-compose) · 4b. despliegue en AWS (objetivo) |
| Datos y dominio | 3. modelo entidad-relación · 6. estados de la orden · 7. modelo de dominio (el nivel 4 de C4 se documenta con UML) |
| Comportamiento (UML) | 5. casos de uso · 8a. compra exitosa · 8b. webhook duplicado o fuera de orden · 8c. timeout pero sí emitió · 8d. emisor caído y circuit breaker · 8e. operador resuelve una orden |

## Relacionado

[Casos de uso](casos-de-uso.md) · [Decisiones de arquitectura](adr/README.md) · [Decisiones y renuncias](adr/decisiones-y-renuncias.md) · [Checklist de seguridad](seguridad/checklist-de-seguridad.md)
