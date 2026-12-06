// Intermediario del flujo en vivo. EventSource no permite cabeceras y el token vive en una cookie
// httpOnly, así que el navegador abre el flujo en la consola y esta lo reenvía al orquestador con
// `Authorization: Bearer`. El token no va en ninguna URL (contratos 2.2, ADR-0008, ADR-0010).
import { orchestratorUrl } from "@/shared/orchestrator";

const STREAM_HEADERS = {
  "Content-Type": "text/event-stream",
  "Cache-Control": "no-cache, no-transform",
  "X-Accel-Buffering": "no", // que un nginx por delante no retenga los avisos
};

/**
 * Abre `GET /events` y devuelve su flujo tal cual. Cuando el navegador se va, `signal` cierra la
 * conexión con el orquestador. Si el orquestador no abre el flujo, devuelve su código (401 sesión
 * vencida, 503 cupo lleno con su `Retry-After`) sin cuerpo; si no responde, 502.
 */
export async function proxyEvents(token: string, signal: AbortSignal, fetchImpl: typeof fetch = fetch): Promise<Response> {
  const url = `${orchestratorUrl()}/events`; // una configuración incompleta es un error de despliegue, no de red
  let upstream: Response;
  try {
    upstream = await fetchImpl(url, {
      headers: {
        Accept: "text/event-stream",
        Authorization: `Bearer ${token}`,
        "X-Correlation-Id": crypto.randomUUID(),
      },
      cache: "no-store",
      signal,
    });
  } catch {
    return new Response(null, { status: 502 });
  }

  if (!upstream.ok || !upstream.body) {
    const retryAfter = upstream.headers.get("Retry-After");
    return new Response(null, {
      status: upstream.ok ? 502 : upstream.status,
      headers: retryAfter ? { "Retry-After": retryAfter } : undefined,
    });
  }
  return new Response(upstream.body, { status: 200, headers: STREAM_HEADERS });
}
