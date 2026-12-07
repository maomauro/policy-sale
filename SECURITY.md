# Política de seguridad

policy-sale es un proyecto de evaluación técnica. No hay versiones publicadas: solo se mantiene la rama `main`.

## Cómo reportar una vulnerabilidad

No abras un issue público. Usa el reporte privado de GitHub: en la pestaña **Security** del repositorio, **Report a vulnerability**. Incluye:

- qué servicio afecta (orquestador, servicio de emisión, simulador o consola),
- los pasos para reproducirlo,
- el impacto que ves, sin datos personales reales.

## Qué esperar

Se confirma la recepción y se evalúa el reporte. Una corrección se hace en una rama aparte y se integra por pull request, como el resto del trabajo (ver `CONTRIBUTING.md`).

## Alcance

- Las credenciales del repositorio (`.env.example`) son valores vacíos o de ejemplo. Los secretos reales se generan en cada máquina con `./start.sh` y no se versionan.
- El simulador de terceros (`simulator/`) existe para pruebas y no es un objetivo de seguridad; su panel de caos se publica solo en `127.0.0.1`.
- Los controles de seguridad vigentes están en `docs/seguridad/checklist-de-seguridad.md` y la gestión de secretos en `docs/seguridad/secretos-y-configuracion.md`.
