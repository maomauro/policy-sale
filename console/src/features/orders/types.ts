import type { OrderRow } from "@/features/orders/row";

/** Resultado de la acción de servidor que busca órdenes. */
export type SearchResult =
  | { ok: true; rows: OrderRow[]; nextCursor: string | null }
  | { ok: false; message: string; sessionExpired?: boolean };
