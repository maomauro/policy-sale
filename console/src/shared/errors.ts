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
    case "INVALID_ORDER_STATE":
      return "La orden ya no está pendiente de reverso. Puede que otro operador ya actuó.";
    case "ORDER_CHANGED":
      return "La orden cambió mientras se procesaba la acción. Revisa su estado e inténtalo de nuevo.";
  }
  const reference = error.correlationId ? ` Referencia: ${error.correlationId}.` : "";
  return `No se pudo completar la operación (${error.status} ${error.code}).${reference}`;
}

/** La orden ya no estaba como la veía el operador (409): hay que volver a leerla. */
export function isOutdatedOrder(error: unknown): boolean {
  return error instanceof ApiError && error.status === 409;
}
