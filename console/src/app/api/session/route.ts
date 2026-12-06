import { getSession } from "@/features/operations/api";
import { ApiError } from "@/shared/orchestrator";
import { readToken } from "@/shared/session";

export const dynamic = "force-dynamic";

/**
 * Dice si la sesión sigue vigente (204) o venció (401). Lo usa el flujo en vivo para decidir entre
 * volver al login y reintentar la conexión. Cualquier otra falla es 503: no saca al operador.
 */
export async function GET(): Promise<Response> {
  const token = await readToken();
  if (!token) {
    return new Response(null, { status: 401 });
  }
  try {
    await getSession(token);
    return new Response(null, { status: 204 });
  } catch (error) {
    const expired = error instanceof ApiError && error.status === 401;
    return new Response(null, { status: expired ? 401 : 503 });
  }
}
