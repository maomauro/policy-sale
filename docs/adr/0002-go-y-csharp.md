# ADR-0002: Regla de asignación de lenguaje, Go y C#

> Fuente: wiki del proyecto, página `/Decisiones/ADR-0002-Go-y-CSharp`. Sincronizado el 2026-12-03. La wiki es la fuente única: se edita allí y se copia aquí.

Estado: propuesta.

## Contexto
El sistema combina orquestación con mucha concurrencia y la integración con un emisor legado.

## Decisión
- Go para orquestación y servicios de alta concurrencia.
- C# / .NET para integración con el legado (capa anticorrupción con resultados tipados: Emitida, ErrorDeNegocio, ErrorTécnico, ResultadoDesconocido).

## Alternativas
Un solo lenguaje para todo: menos variedad, pero peor ajuste para cada caso.

## Consecuencias
Dos cadenas de build y de pruebas; contratos explícitos entre servicios.
