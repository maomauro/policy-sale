# ADR-0004: Estilo de arquitectura del código de los servicios

> Fuente: wiki del proyecto, página `/Decisiones/ADR-0004-Estilo-de-arquitectura-del-codigo`. Sincronizado el 2026-12-03. La wiki es la fuente única: se edita allí y se copia aquí.

**Estado:** Aceptada · **Fecha:** 3 dic 2026 · **Responsable:** Edgar Mauricio Cifuentes Acosta

## Contexto
El sistema depende de tres terceros externos (cotizador, pasarela de pagos y emisor legado) que fallan de forma independiente y cuyos contratos pueden cambiar. Hay que decidir cómo se organiza el código dentro de cada servicio de backend. Si la lógica de negocio queda mezclada con el código que habla con esos terceros o con la base de datos, cambiar o probar cualquiera de ellos obliga a tocar todo.

## Opciones consideradas

| Opción | Pros | Contras |
|---|---|---|
| A. Capas clásicas (controladores, servicios, repositorios) | Conocida por todos; rápida de montar | El negocio queda repartido por capas; los terceros y la base se filtran al dominio; es difícil de probar sin ellos |
| **B. Hexagonal / limpia (dominio al centro, puertos y adaptadores)** | El negocio no depende de terceros ni de la base; cada tercero se sustituye o simula en las pruebas | Más estructura inicial y más archivos |
| C. Por funcionalidad (*vertical slice*: el código se agrupa por caso de uso) | Poco código y cambios localizados; muy ágil en equipos pequeños | El negocio compartido tiende a repetirse; el aislamiento de terceros depende de la disciplina de cada caso de uso |

## Decisión
Opción B, aplicada de forma ligera.
- El núcleo con las reglas de negocio (estados de la orden, reintentos, reconciliación) no conoce a nadie fuera de él.
- Se comunica con el exterior por **puertos** (interfaces que describen lo que necesita), solo en las fronteras reales: cotizador, pasarela de pagos, emisor y persistencia. Los **adaptadores** (código que habla con cada uno) los implementan.
- Las carpetas se organizan por dominio de negocio (órdenes, pagos, emisión), no por tipo técnico (*Screaming Architecture*). Al abrir el repositorio se ve qué hace el sistema.
- Aplica a los servicios de backend. Las reglas de dominio viven en el orquestador (ver ADR-0002).
- En el servicio de emisión (C#), que solo traduce y no decide reglas de negocio (ver ADR-0002), se aplica en versión mínima: un puerto hacia el emisor legado y su adaptador, sin capa de dominio propia.

## Consecuencias
- **Buenas:** las reglas críticas se prueban sin terceros ni base de datos, usando adaptadores falsos o los simuladores. Cambiar un tercero afecta solo su adaptador. El repositorio se entiende por dominio.
- **Malas:** más estructura y más archivos para un sistema pequeño. Quien se une al equipo debe entender el patrón. Hay que vigilar que no se rompan los límites con atajos.

## Criterios de reversión
- Si un servicio resulta ser solo traducción sin reglas de negocio, se simplifica su estructura para no sobredimensionarla.
- Si el costo de mantener los puertos supera su beneficio en pruebas y cambios, se reduce el número de puertos.
- Si los límites se rompen de forma repetida y no se pueden hacer cumplir con revisiones, se reevalúa el patrón.
