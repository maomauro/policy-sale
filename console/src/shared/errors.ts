import { ApiError } from "@/shared/orchestrator";

/** Texto para el operador. No repite lo que escribió ni el detalle interno del orquestador. */
export function describeError(error: unknown): string {
  if (!(error instanceof ApiError)) {
    return "Ocurrió un error inesperado.";
  }
  switch (error.code) {
    case "UNREACHABLE":
      return "No se pudo contactar al orquestador. Reintenta en unos segundos.";
    case "INVALID_RESPONSE":
      return "El orquestador respondió algo inesperado.";
    case "INVALID_REQUEST":
      return "El orquestador rechazó la consulta; revisa los datos.";
    case "INVALID_CREDENTIALS":
      return "Usuario o contraseña incorrectos.";
    case "TOO_MANY_ATTEMPTS":
      return `Demasiados intentos fallidos. Espera ${error.retryAfter ?? 60} s e inténtalo de nuevo.`;
    case "ORDER_NOT_FOUND":
      return "La orden no existe.";
  }
  const reference = error.correlationId ? ` Referencia: ${error.correlationId}.` : "";
  return `No se pudo completar la operación (${error.status} ${error.code}).${reference}`;
}
