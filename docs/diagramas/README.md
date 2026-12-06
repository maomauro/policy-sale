# Diagramas de policy-sale

Índice de la carpeta `docs/diagramas/`. La lista por categoría, con los enlaces a los demás documentos, está en [`../architecture.md`](../architecture.md).

## Estructura de la carpeta

```
docs/diagramas/
├── README.md                     este índice
├── policy-sale-diagramas.drawio  fuente editable de todos los diagramas
├── circuitos.html                menú de entrada a todos los circuitos
└── circuitos/                    los 10 circuitos (HTML y su fuente .workflow.json)
```

| Archivo o carpeta | Qué es | Cómo se usa |
|---|---|---|
| `policy-sale-diagramas.drawio` | Fuente editable de todos los diagramas: 24 páginas. Es la fuente; los circuitos derivan de él | Abrir con draw.io; cada diagrama es una página. No se mueve: lo citan `architecture.md`, `operacion/operacion-en-aws.md` y el README raíz |
| `circuitos.html` | Menú de los 10 circuitos, ordenados en cuatro etapas (problema, solución, escenarios, modelo y arquitectura), con buscador y una ruta sugerida | Abrir en el navegador y entrar a cada circuito desde ahí |
| `circuitos/` | Un circuito por bloque del drawio, cada uno con su `.html` y su `.workflow.json`: `circuito-as-is` (páginas 0a y 0b), `circuito-to-be` (1), `circuito-subprocesos` (1a a 1d), `circuito-datos-despliegue` (3, 4 y 4b), `circuito-uml-1` (5, 6 y 7), `circuito-uml-2` (8a a 8e) y `circuito-c4` (9a a 9e). Además, tres circuitos transversales: `circuito-bpmn` (página 1 con sus subprocesos 1a a 1d en un solo lienzo, navegables desde cada paso [+]), `circuito-compra` (estados de la orden, caminos de falla y reconciliación; se regenera si cambian los ADR, los contratos o el drawio) y `circuito-dinamico.html` (9 escenarios interactivos; no tiene `.workflow.json`, se edita a mano) | Abrir el `.html`. El `.workflow.json` es la fuente de Archify con la que se regenera el `.html`. Cada circuito tiene el botón «Volver» hacia `circuitos/index.html`, que redirige al menú (`meta.parentHref`; Archify solo enlaza archivos de la misma carpeta) |
| `.$policy-sale-diagramas.drawio.bkp` | Respaldo que deja draw.io al guardar, si aparece | No se versiona ni se edita |

Los circuitos de Archify derivan de los documentos y del drawio: si hay una diferencia, mandan los documentos y el drawio. Las marcas «⚠ sin verificar» son intencionales: señalan valores que ningún documento fija todavía.

Para regenerar un circuito: `node <ruta-de-archify>/bin/archify.mjs deliver workflow circuitos/<circuito>.workflow.json circuitos/<circuito>.html --quality <perfil>`, con el perfil que indica `meta.quality_profile` del `.workflow.json`. El recibo `*.delivery.json` que deja Archify no se versiona.
## Índice de páginas del `.drawio`

### Situación actual (as-is)
| Página | Qué muestra |
|---|---|
| 0a. Situación actual (as-is) | El flujo directo, sin orquestador, y dónde se rompe |
| 0b. Proceso BPMN as-is | El mismo proceso en BPMN. Los números rojos son los 13 hallazgos |

### Proceso to-be (BPMN)
| Página | Qué muestra | Documentos relacionados |
|---|---|---|
| 1 (1 de 2): solicitud, cotización y pago | De la solicitud al pago | ADR-0011 |
| 1 (2 de 2): emisión y cierre | Del pago aprobado a ISSUED, DLQ y REFUND_REQUIRED | ADR-0005, ADR-0003 |
| 1a. Procesar webhook | `POST /webhooks/payments`: termina en PAID, FAILED o evento guardado | ADR-0006, ADR-0011 |
| 1b. Emisión y capa anticorrupción | Validar, consultar al emisor, traducir y devolver un resultado tipado | ADR-0002, contratos §5 |
| 1c. Reconciliación (job) | Job periódico sobre CREATED, QUOTED, PAYMENT_PENDING e ISSUING | ADR-0005, ADR-0011 |
| 1d. Operaciones (consola) | El operador revisa y resuelve una orden, con confirmación y registro | ADR-0008 |

### Datos y dominio
| Página | Qué muestra | Documentos relacionados |
|---|---|---|
| 3. Modelo entidad-relación | Las tablas del orquestador en Postgres | [`../datos/modelo-de-datos.md`](../datos/modelo-de-datos.md) |
| 6. UML: estados de la orden | Máquina de estados y transiciones permitidas | arc42 §4, decisiones y renuncias |
| 7. UML: modelo de dominio | Clases, con la orden como raíz de agregado | ADR-0004 |

### Despliegue
| Página | Qué muestra | Documentos relacionados |
|---|---|---|
| 4. Despliegue (docker-compose) | Entorno local con un solo comando, redes `backend` y `edge` | `docker-compose.yml` |
| 4b. Despliegue en AWS (objetivo) | Arquitectura objetivo en AWS | [`../operacion/operacion-en-aws.md`](../operacion/operacion-en-aws.md) |

### Comportamiento (UML)
| Página | Qué muestra | Documentos relacionados |
|---|---|---|
| 5. Casos de uso | CU-01 a CU-12, con actores y terceros simulados | [`../casos-de-uso.md`](../casos-de-uso.md) |
| 8a. Compra exitosa | Camino feliz de punta a punta | arc42 §6 |
| 8b. Webhook duplicado, inválido o fuera de orden | Firma inválida, duplicado y aviso adelantado | ADR-0006, ADR-0011 |
| 8c. Timeout pero sí emitió | El reintento consulta antes de emitir y no reemite | ADR-0005, contratos §5 |
| 8d. Emisor caído y circuit breaker | Breaker abierto, mensaje en cola, DLQ y REFUND_REQUIRED | ADR-0005, ADR-0003 |
| 8e. Operador resuelve una orden | Reintento o reverso manual de una orden en REFUND_REQUIRED | ADR-0008, ADR-0010 |

### Arquitectura (C4)
| Página | Qué muestra |
|---|---|
| 9a. Contexto | Quién usa el sistema y con qué terceros habla |
| 9b. Contenedores | Los contenedores que se construyen y cómo se hablan |
| 9c. Componentes del Orquestador | Por dentro del orquestador (Go), hexagonal ligera |
| 9d. Componentes del Servicio de emisión | Por dentro de la capa anticorrupción (C# / .NET) |
| 9e. Componentes de la Consola | Por dentro de la consola (Next.js) |

## Convenciones

- Los pasos con borde grueso y [+] son subprocesos que se abren en otra página.
- ✓N es la solución al hallazgo N de la página 0.
- En la leyenda de las páginas de procesos, casos de uso y despliegue: verde, se construye; naranja, simulado (también se construye); gris con borde punteado, no se construye y solo sirve para entender.
- No hay página 2: la numeración salta de 1d a 3 y se conserva así porque los documentos citan las páginas por su número.
- Los documentos citan las páginas por su nombre (por ejemplo, «8c» o «1c»). Antes de renombrar una página hay que buscar esas citas en `docs/`.
