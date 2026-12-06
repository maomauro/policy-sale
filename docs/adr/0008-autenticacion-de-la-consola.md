# ADR-0008: Autenticación de la consola de operaciones

> Fuente: wiki del proyecto, página `/Decisiones/ADR-0008-Autenticacion-de-la-consola`. Sincronizado el 2026-12-06. La wiki es la fuente única: se edita allí y se copia aquí.

**Estado:** Aceptada · **Fecha:** 3 dic 2026 · **Actualizada:** 6 dic 2026 · **Responsable:** Edgar Mauricio Cifuentes Acosta

## Contexto
La consola permite a operaciones ver órdenes y ejecutar acciones sensibles: **reintentar una emisión** y **marcar una orden para reverso**, que afecta dinero. Cada acción debe quedar registrada con **quién** la ejecutó, y esa información debe ser creíble, porque respalda la auditoría (ver ADR-0003).

Hoy el operador se identifica con una cabecera `X-Operator`, un nombre que escribe quien hace la petición y que nadie verifica. La consola también muestra datos personales enmascarados (ver ADR-0007). Hay que decidir cómo se comprueba la identidad del operador.

## Opciones consideradas

| Opción | Pros | Contras |
|---|---|---|
| A. Mantener `X-Operator` sin verificar, con el riesgo documentado | Sin costo adicional; es lo más simple | Cualquiera puede hacerse pasar por otro; el registro de "quién" no es confiable; no sirve para producción |
| **B. Autenticación mínima propia (usuario y credencial verificada)** | El "quién" es verificable; costo moderado; suficiente para demostrar el control | Hay que gestionar y proteger credenciales; no ofrece las ventajas de un proveedor de identidad (como doble factor) |
| C. Proveedor de identidad externo (estándar OIDC, por ejemplo Amazon Cognito) | Es el camino de producción; permite doble factor, roles y baja de usuarios | Más piezas y más tiempo; en entorno local necesita simularse |

*OIDC (OpenID Connect) es un estándar para delegar el inicio de sesión en un servicio externo especializado en identidades, en vez de guardar y verificar las credenciales en el propio sistema.*

## Decisión
Opción B.
- Para entrar a la consola, el operador se identifica con un usuario y una credencial que el sistema verifica.
- El nombre del operador se toma de la **sesión autenticada**, nunca de lo que envíe el cliente. La cabecera `X-Operator` deja de usarse como fuente de identidad.
- **Sesión** (decidido el 6 dic 2026): el orquestador verifica la credencial contra `OPERATORS` al iniciar sesión y emite un token firmado, sin estado, con vencimiento corto (valor por fijar al implementar). La consola lo guarda en una cookie `httpOnly` y lo envía al orquestador, que lo valida y de ahí toma el operador. Al cerrar sesión se borra la cookie. No hay tabla de sesiones.
- Cada acción sensible se registra con el operador verificado y la fecha.
- Las credenciales se guardan protegidas (nunca en claro) y no están en el repositorio.
- Hay un único perfil de operador. Los roles diferenciados quedan para la opción C.
- **Camino a producción:** la opción C. Este ADR la deja documentada como evolución y no se implementa ahora.

## Consecuencias
- **Buenas:** el registro de "quién" es creíble. Nadie puede hacerse pasar por otro operador solo con cambiar una cabecera. El costo es moderado para el alcance.
- **Malas:** hay que gestionar y proteger credenciales. Un token ya emitido sigue siendo válido hasta que vence, aunque el operador cierre sesión: no hay revocación inmediata. No hay doble factor ni baja centralizada de usuarios. Es una solución propia que no escala a muchos operadores.

## Criterios de reversión
- Si el sistema pasa a producción o aumenta el número de operadores, se migra a la opción C.
- Si se exige doble factor o roles diferenciados, se migra a la opción C.
- Si la gestión propia de credenciales genera incidentes o carga desproporcionada, se adelanta la migración.
- Si se necesita revocar una sesión al instante, se agrega una tabla `SESSIONS` o se adelanta la migración a la opción C.
