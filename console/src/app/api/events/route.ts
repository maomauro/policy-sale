import { proxyEvents } from "@/shared/events-proxy";
import { readToken } from "@/shared/session";

// El flujo no se guarda ni se calcula por adelantado: cada consola abre el suyo.
export const dynamic = "force-dynamic";

export async function GET(request: Request): Promise<Response> {
  const token = await readToken();
  if (!token) {
    return new Response(null, { status: 401 });
  }
  return proxyEvents(token, request.signal);
}
