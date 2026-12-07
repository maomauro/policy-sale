# Prompts literales de las auditorías con IA

> Fuente: wiki del proyecto, páginas `Proceso/Auditorías de IA` y `Proceso/Registro de IA` (entradas 10 a 13 y 28). Sincronizado el 2026-12-07. La wiki es la fuente única; esta copia existe para que el README pueda enlazar el texto literal.

Cinco prompts escritos por Edgar. Se copian tal como los escribió, sin correcciones. Las cuatro primeras auditorías (4 dic 2026) revisan la documentación; la quinta (6 dic 2026) revisa el repositorio ya con código. Lo aceptado, cambiado y descartado en cada caso está en el Registro de IA de la wiki.

| # | Fecha | Rol | Resultado |
|---|---|---|---|
| 1 | 4 dic | Arquitecto de software senior | Vacíos V1 a V10 de la documentación |
| 2 | 4 dic | Líder técnico | Prácticas de proceso que no se sostenían |
| 3 | 4 dic | Product Owner | Decisiones de producto y recortes |
| 4 | 4 dic | Auditor independiente | 16 hallazgos de coherencia (A-01 a A-16) |
| 5 | 6 dic | Arquitecto de software senior y auditor técnico | [`docs/calidad/auditoria-tecnica-2026-12-06.md`](../calidad/auditoria-tecnica-2026-12-06.md) |

## Prompt 1: arquitecto de software senior (4 dic 2026)

````text
ROL
Actúa como arquitecto de software senior.

CONTEXTO
Proyecto de venta de pólizas vehiculares con orquestador Go, servicio de 
emisión C#/.NET, consola Next.js + TypeScript, simulador Go y PostgreSQL. 
La documentación ya está adelantada (arc42, ADRs, diagramas, OWASP, proceso).

TAREA
Audita la documentación: qué cubre y qué le falta frente a lo esperado, con 
evidencia de dónde está cada cosa. Identifica vacíos reales ordenados por 
severidad y, para los críticos, deja un esqueleto (títulos y bullets) para 
completar.

RESTRICCIONES
- No propongas otro stack ni reescribas lo existente.
- No inventes archivos, secciones ni datos: si no puedes verificar, dilo.
- Distingue vacío real de decisión razonable que debe quedarse.

FORMATO DE SALIDA
1. Tabla: área | ¿existe? | ¿completa? | evidencia | vacío.
2. Lista priorizada de vacíos (severidad + esfuerzo S/M/L).
3. Esqueletos para los vacíos críticos.
4. Cierre: "vacío real vs. decisión razonable".
````

## Prompt 2: líder técnico (4 dic 2026)

````text
ROL
Actúa como líder técnico de un equipo de ingeniería.

CONTEXTO
Equipo de 4 personas manteniendo servicios en Go, C# y dos frontends Next.js. 
La documentación de proceso y gobierno ya existe (reglas de trabajo, DoR/DoD, 
convención de commits, métricas, registro de IA, trazabilidad).

TAREA
Revisa si lo documentado se sostiene en la práctica o es letra muerta. Dime 
qué le falta para que alguien nuevo sea productivo sin explicaciones y qué 
tres cosas priorizarías en los primeros 30 días.

RESTRICCIONES
- No rediseñes arquitectura ni cambies el stack.
- No inventes métricas, fechas ni autores.
- Separa vacío real de decisión razonable.

FORMATO DE SALIDA
1. Tabla: práctica documentada | ¿se sostiene? | evidencia | riesgo.
2. Qué falta para onboarding autónomo.
3. Top 3 prioridades a 30 días.
4. Cierre: "vacío real vs. decisión razonable".
````

El contexto del prompt habla de un equipo de 4 personas con dos frontends; el proyecto lo hace una sola persona con una consola. La IA lo señaló y evaluó contra el historial real de git.

## Prompt 3: Product Owner (4 dic 2026)

````text
ROL
Actúa como Product Owner.

CONTEXTO
Plataforma de venta de pólizas vehiculares (cotización, pago, emisión) con 
terceros simulados. La documentación ya define alcance, casos de uso y una 
sección de decisiones y renuncias.

TAREA
Revisa si el alcance, los casos de uso y lo declarado como "fuera" cuentan 
una historia de producto coherente. Marca huecos de producto, qué recortarías 
para entregar a tiempo y por qué, y qué decisiones debería dejar documentadas.

RESTRICCIONES
- No agregues features ni cambies el stack.
- No asumas información que no esté en la documentación.
- Distingue hueco real de decisión razonable.

FORMATO DE SALIDA
1. Tabla: elemento de alcance | ¿coherente? | evidencia | hueco.
2. Recortes propuestos con justificación.
3. Decisiones de producto a documentar.
4. Cierre: "hueco real vs. decisión razonable".
````

## Prompt 4: auditor independiente (4 dic 2026)

````text
ROL
Actúa como auditor independiente de documentación técnica.

CONTEXTO
Proyecto con múltiples artefactos: decisiones de arquitectura, diagramas, 
alcance, checklist de seguridad, proceso de trabajo y registro de uso de IA.

TAREA
Busca incoherencias entre artefactos y afirmaciones no verificables. Para 
cada hallazgo da evidencia, impacto y corrección mínima. Cierra con lo que 
un evaluador notaría primero.

RESTRICCIONES
- No propongas cambios de diseño ni decisiones nuevas.
- Marca explícitamente lo que requiera verificación en código o repo.
- Si un par de artefactos es consistente, dilo en una línea.

FORMATO DE SALIDA
1. Tabla: ID | tipo | severidad | artefactos | evidencia | impacto | corrección.
2. Resumen priorizado.
3. "Requiere verificación en código" (lista aparte).
4. Cierre: lo que un evaluador notaría primero.
````

## Prompt 5: arquitecto de software senior y auditor técnico (6 dic 2026)

El texto termina en el paso 5 como se envió.

````text
Ya terminé la fase de codificación de mi proyecto y necesito que actúes como un Arquitecto de Software Senior y Auditor Técnico. Quiero que revises todo el repositorio que tengo en este workspace.
El objetivo es que me ayudes a detectar 'basura' (archivos sobrantes o basura en el código), que valides mi arquitectura, revises si la documentación está bien, y me entregues un informe estructurado en Markdown que yo pueda guardar directamente en mi carpeta `/docs`.
Revisa el código, los archivos de configuración (como el `docker-compose.yml`) y la carpeta `/docs` o `/wiki` si la tengo. Para hacerlo, sigue estos 5 pasos:
1. Limpieza y archivos basura:
Busca archivos temporales, logs, `.DS_Store`, o carpetas como `node_modules` o `bin` que se me hayan colado y no estén en el `.gitignore`. También revisa si hay código comentado, funciones que no se usan (código muerto), o configuraciones duplicadas (como varios `.env`). Dime qué debería borrar o meter al `.gitignore` de una vez.
2. Validación de la Arquitectura:
Fíjate si la estructura de carpetas respeta el patrón que definí (sea Hexagonal, Screaming Architecture, etc.). Revisa la separación de responsabilidades: ¿metí lógica de negocio mezclada con controladores HTTP en Go/C#? ¿Tengo lógica de datos metida en los componentes de UI en Next.js? También dime si los servicios se comunican bien y si hay mucho acoplamiento entre ellos.
3. Consistencia de Documentación y Diagramas:
Verifica que el `README.md` principal tenga las instrucciones reales para levantar todo con docker-compose. Mira si los diagramas (C4, estados, ER) realmente reflejan el código (por ejemplo, si el diagrama dice que uso PostgreSQL y un servicio C#, que existan en el `docker-compose.yml`). Y valida que los ADRs coincidan con lo que terminé programando.
4. Deuda Técnica y Calidad:
Señálame los `// TODO` o `// FIXME` que dejé pendientes. Identifica malas prácticas (secretos hardcodeados, falta de manejo de errores, que no haya tests en el flujo crítico, o si usé `any` en TypeScript). Si tengo GitHub Actions, revisa si está corriendo lint y tests correctamente.
5. El Informe (Formato de salida):
Genera el informe en Markdown y ubicalo en la carpeta de calidad
````
