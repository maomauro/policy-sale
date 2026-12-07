# Pruebas de contrato

`validation-cases.json` fija las reglas de validación de una solicitud de orden (placa, documento, año, tipo de
vehículo y ciudad). Las leen dos pruebas, una por servicio:

- Orquestador (Go): `orchestrator/internal/orders/domain/order_request_test.go`.
- Servicio de emisión (C#): `issuing-service/tests/Emission.Tests/SharedValidationRulesTests.cs`.

Cada caso parte de `base` (una solicitud válida), le aplica `change` y espera el mensaje de `problem`; vacío significa
que la solicitud es válida. `currentYear` fija el año de referencia, porque el rango del año depende de él.

Si una regla cambia, se cambia este archivo y las dos pruebas obligan a actualizar los dos servicios, de modo que uno
no acepte (y cobre) lo que el otro rechaza. Los valores son inventados y no son datos personales.
