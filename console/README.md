# Consola de operaciones

Consola web de policy-sale para el equipo de operaciones: ver las órdenes, filtrarlas, revisar su línea de tiempo (con lo que respondió cada tercero) y, en la siguiente entrega, actuar sobre las que quedaron en `REFUND_REQUIRED` y verlas cambiar en vivo.

Stack: Next.js (App Router), React y TypeScript en modo estricto. Los tipos salen del contrato con zod (`src/shared/contract.ts`), y toda respuesta del orquestador se valida contra él.

## Cómo corre

```bash
docker compose up --build console   # desde la raíz; abre http://localhost:3000
```

Entra con el operador sembrado (`SEED_OPERATOR_USERNAME` y `SEED_OPERATOR_PASSWORD` de `.env`).

Variables de entorno de la consola:

| Variable | Para qué | Por defecto |
|---|---|---|
| `ORCHESTRATOR_URL` | Dirección del orquestador (la consola habla solo con él). | La fija `docker-compose.yml`. |
| `COOKIE_SECURE` | `true` marca la cookie de sesión como `Secure`; actívala detrás de HTTPS. | `false` (local, `http://localhost`). |

## Desarrollo

```bash
npm install
npm run dev        # http://localhost:3000, con ORCHESTRATOR_URL=http://localhost:8080
npm run lint       # eslint
npm run typecheck  # tsc --noEmit (estricto)
npm test           # vitest
npm run build
```

## Estructura (por dominio, no por tipo de archivo)

```
src/
  app/                  rutas de Next.js: /login, /orders y /orders/[id]
  features/
    operations/         sesión del operador: login, logout y su formulario
    orders/             filtros, lista, detalle y línea de tiempo
  shared/
    contract.ts         el contrato del orquestador (zod); los tipos salen de aquí
    orchestrator.ts     cliente del orquestador (solo servidor)
    session.ts          cookie de sesión httpOnly
```

## Decisiones

- **El token nunca llega al navegador.** Se guarda en una cookie `httpOnly` y solo el servidor de Next.js lo usa para hablar con el orquestador (ADR-0008). El navegador habla con la consola, no con el orquestador.
- **Placa y documento no van en la URL.** La búsqueda por placa o documento viaja en el cuerpo de una acción de servidor, así no quedan en el historial del navegador ni en los registros de acceso. La placa se ve enmascarada y el documento no se muestra nunca (ADR-0007).
- **El texto se prepara en el servidor.** Fechas (hora de Colombia) y valores salen ya formateados, así el navegador pinta lo mismo que el servidor.
- **Una respuesta que no cumple el contrato es un error**, no un dato a medias.
- **Sesión vencida:** si el orquestador responde `401`, la consola lleva al login. El token no se puede revocar antes de vencer; salir solo borra la cookie.
