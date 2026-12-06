// Cliente del orquestador. Solo se usa desde el servidor de Next.js (páginas, acciones de servidor
// y rutas): el token de la sesión vive en una cookie httpOnly y nunca llega al navegador.
import { ProblemDetails } from "@/shared/contract";

/** Error de una llamada al orquestador, con el código del Problem Details cuando lo hay. */
export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
    readonly correlationId?: string,
    readonly retryAfter?: number,
  ) {
    super(message);
    this.name = "ApiError";
  }
}

/** Lo mínimo que se pide a un esquema (lo cumple zod): así el cliente no depende de su versión. */
export interface Parser<T> {
  safeParse(input: unknown): { success: true; data: T } | { success: false };
}

export interface CallOptions<T> {
  schema: Parser<T>;
  token?: string;
  method?: "GET" | "POST";
  body?: unknown;
  /** Solo para pruebas. */
  fetchImpl?: typeof fetch;
}

const TIMEOUT_MS = 10_000;

export function orchestratorUrl(): string {
  const url = process.env.ORCHESTRATOR_URL;
  if (!url) {
    throw new Error("Falta la variable ORCHESTRATOR_URL");
  }
  return url.replace(/\/+$/, "");
}

async function toApiError(res: Response, correlationId: string): Promise<ApiError> {
  const raw: unknown = await res.json().catch(() => undefined);
  const problem = ProblemDetails.safeParse(raw);
  const body = problem.success ? problem.data : {};
  const retry = Number(res.headers.get("Retry-After"));
  return new ApiError(
    res.status,
    body.code ?? `HTTP_${res.status}`,
    body.detail ?? `El orquestador respondió ${res.status}`,
    body.correlationId ?? correlationId,
    Number.isFinite(retry) && retry > 0 ? retry : undefined,
  );
}

/**
 * Llama al orquestador con un correlation-id nuevo, valida la respuesta contra el contrato y
 * traduce cualquier falla a ApiError. Una respuesta que no cumple el contrato es un error (502),
 * no un dato a medias.
 */
export async function callOrchestrator<T>(path: string, options: CallOptions<T>): Promise<T> {
  const correlationId = crypto.randomUUID();
  const headers: Record<string, string> = {
    Accept: "application/json",
    "X-Correlation-Id": correlationId,
  };
  if (options.token) {
    headers.Authorization = `Bearer ${options.token}`;
  }
  let body: string | undefined;
  if (options.body !== undefined) {
    headers["Content-Type"] = "application/json";
    body = JSON.stringify(options.body);
  }

  const url = `${orchestratorUrl()}${path}`; // una configuración incompleta es un error de despliegue, no de red
  let res: Response;
  try {
    res = await (options.fetchImpl ?? fetch)(url, {
      method: options.method ?? "GET",
      headers,
      body,
      cache: "no-store",
      signal: AbortSignal.timeout(TIMEOUT_MS),
    });
  } catch {
    throw new ApiError(0, "UNREACHABLE", "No se pudo contactar al orquestador", correlationId);
  }

  if (!res.ok) {
    throw await toApiError(res, correlationId);
  }
  const raw: unknown = await res.json().catch(() => undefined);
  const parsed = options.schema.safeParse(raw);
  if (!parsed.success) {
    throw new ApiError(502, "INVALID_RESPONSE", "La respuesta del orquestador no cumple el contrato", correlationId);
  }
  return parsed.data;
}
