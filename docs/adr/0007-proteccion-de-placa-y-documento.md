# ADR-0007: Protección de la placa y el documento del cliente

> Fuente: wiki del proyecto, página `/Decisiones/ADR-0007-Proteccion-de-placa-y-documento`. Sincronizado el 2026-12-03. La wiki es la fuente única: se edita allí y se copia aquí.

**Estado:** Aceptada · **Fecha:** 3 dic 2026 · **Actualizada:** 5 dic 2026 · **Responsable:** Edgar Mauricio Cifuentes Acosta

## Contexto
Para cotizar y emitir una póliza el sistema maneja datos personales: la **placa** del vehículo y el **documento** de identidad del cliente. Si esos datos se filtran (por un respaldo, un acceso indebido o un registro de logs), el daño recae en el cliente y en el negocio. Además, la ley colombiana de protección de datos personales (*habeas data*) exige proteger estos datos y poder eliminarlos.

El equipo de operaciones, sin embargo, necesita buscar órdenes por placa o documento y verlas en la consola.

## Opciones consideradas

| Opción | Pros | Contras |
|---|---|---|
| A. Guardar en claro y proteger solo con permisos de acceso | Muy simple; búsqueda directa | Cualquier filtración de la base o de un respaldo expone todo |
| B. Solo cifrado general de la base de datos o del disco | Fácil de activar; sin cambios en el código | Quien accede a la base ve los datos en claro; solo protege contra robo del disco |
| **C. Cifrado del campo, hash para buscar y máscara para mostrar** | Protege aunque se filtre la base; permite buscar sin descifrar | Más trabajo; la búsqueda es solo por valor exacto; hay que gestionar claves |

## Decisión
Opción C:
- **Cifrado a nivel de campo:** la placa y el documento se guardan cifrados. Las claves se gestionan aparte de los datos, en el servicio de claves de AWS (*KMS*) cuando se despliegue en la nube.
- **Hash con clave para buscar:** junto al dato cifrado se guarda una huella irreversible calculada con una clave secreta (*HMAC*). Permite encontrar una orden por placa o documento exactos sin descifrar nada. Se usa una huella con clave y no un hash simple, porque una placa tiene pocas combinaciones posibles y un hash simple se podría adivinar probándolas todas.
- **Máscara al mostrar:** la consola muestra la placa parcialmente oculta (por ejemplo, solo los últimos caracteres), salvo donde sea imprescindible verla completa. El documento no se muestra: solo se guarda cifrado y se busca por su hash.
- **Nunca en logs en claro:** ningún registro del sistema contiene la placa completa ni el documento.
- Las claves no se guardan en el repositorio. Se gestionan según la estrategia de secretos del proyecto.

## Consecuencias
- **Buenas:** una filtración de la base o de un respaldo no expone los datos. Operaciones puede buscar y trabajar sin ver el dato completo. Se alinea con la protección de datos personales.
- **Malas:** la búsqueda es solo por valor exacto, no por fragmentos. Hay que gestionar y rotar claves. El cifrado añade algo de trabajo y de complejidad a las pruebas.

## Criterios de reversión
- Si operaciones necesita buscar por fragmentos de placa o documento de forma habitual, se reevalúa el esquema de búsqueda.
- Si la gestión de claves resulta desproporcionada para el alcance, se simplifica manteniendo al menos el cifrado y la ausencia en logs.
- Si cambia la normativa aplicable, se revisa la decisión.
