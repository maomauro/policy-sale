import type { OperatorAction, OrderStatus } from "@/shared/contract";
import type { OrderRow } from "@/features/orders/row";

/** Resultado de la acción de servidor que busca órdenes. */
export type SearchResult =
  | { ok: true; rows: OrderRow[]; nextCursor: string | null; total: number }
  | { ok: false; message: string; sessionExpired?: boolean };

/**
 * Resultado de la acción de servidor que aplica una acción del operador. `outdated` indica que la
 * orden ya no estaba como la veía el operador (409): hay que volver a leerla.
 */
export type ActionResult =
  | { ok: true; status: OrderStatus; action: OperatorAction }
  | { ok: false; message: string; sessionExpired?: boolean; outdated?: boolean };
