# ADR-0002: Regla de asignación de lenguaje, Go y C#

> Fuente: wiki del proyecto, página `/Decisiones/ADR-0002-Go-y-CSharp`. Sincronizado el 2026-12-03. La wiki es la fuente única: se edita allí y se copia aquí.

**Estado:** Aceptada · **Fecha:** 3 dic 2026 · **Responsable:** Edgar Mauricio Cifuentes Acosta

## Contexto
El sistema usa Go para orquestar y C# para integrar con el emisor legado. El riesgo es que la lógica de dominio (estados, reglas de negocio) se duplique en ambos lados y se desincronice.

## Opciones consideradas

| Opción | Pros | Contras |
|---|---|---|
| A. Solo Go | Un lenguaje, un pipeline | El modelo del legado se mezcla con el dominio; el alcance del proyecto exige C# |
| B. Solo C# | Un lenguaje, un pipeline | Pierde el ajuste de Go para el orquestador; el alcance del proyecto exige Go |
| C. Ambos sin regla | Libertad por servicio | Dominio duplicado y contratos ambiguos |
| **D. Regla de asignación** | Cada lenguaje donde mejor encaja; frontera clara | Dos cadenas de build y pruebas |

## Decisión
Opción D:
- **Go:** orquestación, estado de la orden y reglas de dominio. Es la única fuente de esas reglas.
- **C#:** solo traducción, validación y normalización frente al legado. No decide estados ni reglas de negocio.
- Ambos se comunican por contratos tipados: `Emitida`, `ErrorDeNegocio`, `ErrorTécnico` y `ResultadoDesconocido`.
- Un lenguaje nuevo requiere su propio ADR.

## Consecuencias
- **Buenas:** sin lógica de dominio duplicada. Cada servicio se prueba aislado contra el simulador.
- **Malas:** dos pipelines, dos imágenes y dos conjuntos de pruebas. El equipo necesita dominar ambos lenguajes.

## Criterios de reversión
- Si aparece lógica de dominio repetida en C# y no se logra devolver a Go, se revisa la regla.
- Si el legado se retira, el servicio C# desaparece y se estandariza en Go.
- Si no hay personas capaces de mantener ambos lados, se reevalúa.
