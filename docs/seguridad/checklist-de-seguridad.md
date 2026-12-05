# Checklist de seguridad

> Fuente: wiki del proyecto, página `/Seguridad/Checklist-de-seguridad`. Sincronizado el 2026-12-05. La wiki es la fuente única: se edita allí y se copia aquí.

Sección fija del proyecto, no opcional.

## OWASP Top 10
- [ ] A01 Control de acceso roto: acciones de operador con identidad tomada de la sesión autenticada (ver ADR-0008) y auditoría
- [ ] A02 Fallos criptográficos: placa y documento cifrados, con hash y máscara
- [ ] A03 Inyección: consultas parametrizadas, validación de entrada
- [ ] A04 Diseño inseguro: idempotencia (`Idempotency-Key` obligatoria), límites y circuit breaker
- [ ] A05 Configuración incorrecta: servicio de emisión privado, WAF en el ALB
- [ ] A06 Componentes vulnerables: análisis de dependencias en CI (pendiente: el CI aún no lo ejecuta; se agrega cuando haya código)
- [ ] A07 Autenticación: autenticación mínima propia en la consola, con usuario y credencial verificada (ver ADR-0008); en el canal de venta, clave de API en `POST /orders`, con `401` si falta o es inválida (decidido el 5 dic 2026). Camino a producción: proveedor de identidad externo
- [ ] A08 Integridad: webhooks con firma HMAC
- [ ] A09 Registro y monitoreo: correlation-id y alertas por SLO (diseño de las alertas en [Operación en AWS](../operacion/operacion-en-aws.md))
- [ ] A10 SSRF: llamadas salientes solo a destinos configurados

Ningún ítem está marcado: no hay código que lo evidencie. La forma de comprobar cada uno está en la [estrategia de pruebas](../calidad/estrategia-de-pruebas.md).

## Secretos
Secrets Manager, rotación con doble secreto para HMAC, rotación anual de claves KMS, rotación gestionada de credenciales de RDS. La clave de API del canal de venta se trata como un secreto más. Ningún secreto en el repositorio. Variables, origen y rotación: ver [Secretos y configuración](secretos-y-configuracion.md).

## Datos personales
Ley 1581 de 2012: registro de solicitudes de borrado y aplicación sobre la base de datos y sus copias de seguridad. Diseño del flujo, plazo de 15 días hábiles y manejo de los respaldos: ver [Operación en AWS](../operacion/operacion-en-aws.md), sección 4.
