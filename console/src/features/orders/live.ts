// Lógica del flujo en vivo que no depende del navegador, para poder probarla.
import { OrderChanged } from "@/shared/contract";

const BASE_DELAY_MS = 3_000;
const MAX_DELAY_MS = 30_000;

/** Espera antes de reabrir el flujo tras `attempt` fallos seguidos: 3, 6, 12, 24 y 30 s como tope. */
export function reconnectDelay(attempt: number): number {
  const exponent = Math.max(0, attempt - 1);
  return Math.min(MAX_DELAY_MS, BASE_DELAY_MS * 2 ** exponent);
}

/** Lee el `data` de un evento `order.changed`. Algo que no cumple el contrato se descarta. */
export function parseChange(data: unknown): OrderChanged | undefined {
  if (typeof data !== "string") {
    return undefined;
  }
  let raw: unknown;
  try {
    raw = JSON.parse(data);
  } catch {
    return undefined;
  }
  const parsed = OrderChanged.safeParse(raw);
  return parsed.success ? parsed.data : undefined;
}
