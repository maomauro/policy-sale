# Definition of Ready y Definition of Done

> Fuente: wiki del proyecto (`Proceso/DoR y DoD`), copiada el 2026-12-07.

## Definition of Ready (una historia entra al sprint si...)
- [ ] Tiene un objetivo claro y valor para el negocio
- [ ] Tiene criterios de aceptación verificables
- [ ] Está estimada y cabe en el sprint
- [ ] Sus dependencias están identificadas
- [ ] Está enlazada al caso de uso o a la decisión que la origina

## Definition of Done (una historia se cierra si...)
- [ ] Cumple todos sus criterios de aceptación
- [ ] Tiene pruebas automatizadas que pasan, con cobertura en las reglas críticas
- [ ] Linter y análisis estático sin errores
- [ ] El pipeline de CI está en verde
- [ ] Sin secretos en el código y con las revisiones de seguridad aplicables
- [ ] Documentación actualizada (arc42, ADR o README según corresponda); la wiki es la fuente única: se edita primero y se copia a `docs/` en el mismo PR
- [ ] Revisada mediante pull request

Cómo se verifica hoy cada punto, y qué se agrega al CI cuando haya código: ver la [Estrategia de pruebas](../calidad/estrategia-de-pruebas.md).
