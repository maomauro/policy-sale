# ADR-0012: Dependencias entre las capas de aplicación de los dominios

> Fuente: wiki del proyecto, página `/Decisiones/ADR-0012-Dependencias-entre-dominios`. Sincronizado el 2026-12-06. La wiki es la fuente única: se edita allí y se copia aquí.

**Estado:** Aceptada · **Fecha:** 6 dic 2026 · **Responsable:** Edgar Mauricio Cifuentes Acosta

## Contexto
El [ADR-0004](0004-estilo-de-arquitectura-del-codigo.md) organiza el código del orquestador por dominio (`orders`, `quoting`, `payments`, `issuing`, `reconciliation`, `operations`), cada uno con `domain`, `application` y `adapters`, y dice que el dominio no depende de nada externo. No dice si la capa `application` de un dominio puede usar la de otro. Hoy ya lo hace: el flujo de una orden necesita cotizar y cobrar, y la reconciliación y la operación necesitan consultar y mover órdenes. La auditoría técnica del 6 dic señaló que ese acoplamiento no estaba declarado.

## Opciones consideradas

| Opción | Pros | Contras |
|---|---|---|
| A. Prohibir todo import entre dominios | Dominios independientes | Obliga a duplicar tipos y puertos, o a pasar todo por un intermediario |
| **B. Permitir imports en una sola dirección, solo de puertos, tipos y errores** | Refleja el flujo real del negocio; sin ciclos; el acoplamiento queda declarado y se puede revisar | Hay acoplamiento entre capas `application`: un cambio en un puerto afecta a quien lo importa |
| C. Mover los tipos compartidos a `platform` | Las dependencias apuntan hacia abajo | `platform` crece con tipos de negocio y se pierde la estructura por dominio |

## Decisión
Opción B, con cinco reglas:

1. **Orden permitido entre capas `application`:** `reconciliation` → `orders` y `payments`; `operations` → `orders`; `orders` → `payments` y `quoting`. `quoting`, `payments` e `issuing` no importan a ningún otro dominio.
2. **Qué se importa:** puertos, tipos de solicitud y respuesta, errores y, de `orders`, su `domain` (la orden y su estado). Nunca adaptadores de otro dominio, salvo en `main.go` (raíz de composición) y en las pruebas de integración.
3. **Inversión de dependencias:** un adaptador puede implementar el puerto de otro dominio importando su `application`. Hoy `orders/adapters/postgres` implementa `issuingapp.Orders`; así `issuing` no conoce a `orders`.
4. **Ningún `domain/` importa otro dominio.**
5. **Sin ciclos:** ninguna capa importa hacia `reconciliation` ni `operations`.

## Consecuencias
- **Buenas:** el acoplamiento queda declarado y es revisable. La lógica de cada dominio se sigue probando sin base de datos ni terceros. El sentido de las dependencias coincide con el del flujo de negocio.
- **Malas:** un cambio en un puerto de `payments` afecta a `orders` y a `reconciliation`. La regla se vigila por revisión y no por una herramienta.

## Criterios de reversión
- Si aparece un import contrario al orden o un ciclo, se mueve el tipo compartido a un paquete propio o se replantea el límite entre dominios.
- Si las revisiones no logran sostener la regla, se agrega una prueba automática que revise los imports.
