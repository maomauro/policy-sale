# Costo anual de la infraestructura en AWS

> Fuente: wiki del proyecto, página `/Arquitectura/Costo-anual-en-AWS`. Sincronizado el 2026-12-07. La wiki es la fuente única: se edita allí y se copia aquí.

Estado: estimación de diseño (historia P-21). Nada está desplegado. La arquitectura que se cotiza está en [Operación en AWS](operacion-en-aws.md). Moneda: USD. Región: us-east-1 (Norte de Virginia). Precios de las páginas oficiales de AWS, consultados el 2026-12-04.

## Total: USD 4.045,75 al año (USD 337,15 al mes)

El enunciado pide la cifra mensual; el total anual dividido entre 12 da USD 337,15.

| Concepto | Precio base | Año (USD) | Mes (USD) |
|---|---|---|---|
| ECS Fargate: 6 tareas de 0,5 vCPU y 1 GB (x86) | 0,0404784 por vCPU-hora; 0,004446 por GB-hora | 1.297,45 | 108,12 |
| RDS PostgreSQL db.t4g.medium Multi-AZ | 0,129 por hora | 1.130,04 | 94,17 |
| RDS almacenamiento gp3, 50 GB Multi-AZ | 0,23 por GB-mes | 138,00 | 11,50 |
| RDS respaldos de 7 días | Sin cargo hasta el 100 % del almacenamiento provisionado | 0,00 | 0,00 |
| 2 NAT Gateway, horas | 0,045 por hora | 788,40 | 65,70 |
| NAT, 100 GB al mes procesados | 0,045 por GB | 54,00 | 4,50 |
| 4 IPv4 públicas (2 de las NAT, 2 del ALB) | 0,005 por hora | 175,20 | 14,60 |
| ALB, horas | 0,0225 por hora | 197,10 | 16,43 |
| ALB, 1 LCU promedio | 0,008 por LCU-hora | 70,08 | 5,84 |
| WAF: 1 web ACL, 3 grupos de reglas, 3 M de peticiones al mes | 5 por ACL; 1 por regla gestionada; 0,60 por millón de peticiones | 117,60 | 9,80 |
| Secrets Manager: 5 secretos, 50 mil llamadas al mes | 0,40 por secreto al mes; 0,05 por 10.000 llamadas | 27,00 | 2,25 |
| KMS: 1 clave, 100 mil peticiones al mes | 1 por clave al mes; 0,03 por 10.000 peticiones (20.000 gratis) | 14,88 | 1,24 |
| CloudWatch: 15 alarmas, 10 GB de logs al mes | 0,10 por alarma al mes; 0,50 por GB de logs (10 alarmas y 5 GB gratis) | 36,00 | 3,00 |
| **Total** | | **4.045,75** | **337,15** |

## Supuestos

- **Horas:** 8.760 al año, todo encendido. Sin Savings Plans ni instancias reservadas.
- **Cómputo:** 3 servicios con 2 tareas cada uno, de 0,5 vCPU y 1 GB, en x86. Es el supuesto menos firme: no hay pruebas de carga.
- **Base de datos:** clase `db.t4g.medium` y 50 GB, los valores asumidos en `infra/terraform/variables.tf` (P-20). Los respaldos caben en el almacenamiento gratuito mientras no superen el tamaño provisionado.
- **Tráfico:** 10.000 órdenes al día (media del enunciado), unas 3 M de peticiones al mes en el WAF, 100 GB al mes por las NAT y 1 LCU promedio. Son estimaciones sin medición.
- **Monitoreo y secretos:** 15 alarmas, 5 secretos, 10 GB de logs al mes.

## Qué se dispara al crecer 10 veces

Escenario: 100.000 órdenes al día y picos de 500 rps. Supuesto: las partidas que dependen del tráfico crecen en proporción (10 veces) y las fijas no. No hay pruebas de carga, así que es una cuenta, no una medición.

| Partida que crece con el tráfico | Hoy (año) | A 10 veces (año) | Aumento (año) |
|---|---|---|---|
| ALB, LCU | 70,08 | 700,80 | +630,72 |
| Logs de CloudWatch (10 a 100 GB al mes) | 30,00 | 570,00 | +540,00 |
| NAT, datos procesados (100 GB a 1 TB al mes) | 54,00 | 540,00 | +486,00 |
| WAF, peticiones (3 a 30 M al mes) | 21,60 | 216,00 | +194,40 |
| **Aumento de estas cuatro** | | | **+1.851,12** |

Con esas cuatro, el total pasa de USD 4.045,75 a unos USD 5.896,87 al año (46 % más). Las horas de ALB y NAT, las IPv4, el WAF fijo y las claves no se mueven.

- **La primera que se dispara:** los **logs de CloudWatch** son los que más crecen en proporción (19 veces, no 10) porque hoy casi caben en el cupo gratuito de 5 GB. El ALB sube más en dinero (+630,72), pero es el precio normal del tráfico. Los logs se controlan: se baja el nivel, se muestrea y se fija una retención corta.
- **Lo que puede dar un salto grande y no se sabe:** el cómputo y la base de datos. Cada 6 tareas de Fargate más suman USD 1.297,45 al año, y subir de escalón la instancia de RDS sube el cargo por hora (el precio se confirma en la página de RDS al dimensionar). Cuánto hace falta se sabe solo con pruebas de carga, que no se hicieron.
- **Más cómputo no arregla el cuello de botella.** El primero que se rompe es el emisor legado ([Operación en AWS](operacion-en-aws.md), sección 3): agregar tareas no acelera la emisión, así que el gasto en cómputo no es la respuesta a un pico.

## Costos que no están en el total

- SNS (un tema con correo: pocos mensajes al mes), ECR, Route 53 y ACM.
- Logs de CloudWatch por encima de lo gratuito, y tráfico de salida a internet.
- Créditos de CPU de la familia `db.t4g` si se agotan.

## Qué mueve el número

- **Una sola NAT:** ahorra unos USD 438 al año, pero esa zona queda como punto único de falla y contradice el diseño Multi-AZ.
- **Fargate en ARM:** ahorra unos USD 259 al año, si las imágenes se construyen para ARM.
- **WAF:** desde el 1 de febrero de 2027 AWS cambia el modelo de cobro a 0,01 por hora por recurso protegido más las peticiones. Con este diseño daría unos USD 8 menos al año que lo calculado aquí.
- **Cómputo y base de datos:** juntos son el 60 % del total; dimensionarlos con pruebas de carga es lo que más afinaría la cifra.

## Fuentes

- Fargate: https://aws.amazon.com/fargate/pricing/
- NAT Gateway: https://aws.amazon.com/network-firewall/pricing/
- IPv4 públicas: https://aws.amazon.com/vpc/pricing/
- ALB: https://aws.amazon.com/elasticloadbalancing/pricing/
- WAF: https://aws.amazon.com/waf/pricing/
- Secrets Manager: https://aws.amazon.com/secrets-manager/pricing/
- KMS: https://aws.amazon.com/kms/pricing/
- CloudWatch: https://aws.amazon.com/cloudwatch/pricing/
- RDS PostgreSQL (instancia Multi-AZ, gp3, regla de respaldos): https://aws.amazon.com/rds/postgresql/pricing/
