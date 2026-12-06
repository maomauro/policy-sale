// Orden de las filas de la página que se está viendo. Se hace en el navegador: vale solo para las
// filas cargadas, no para todas las órdenes (el API pagina de la más nueva a la más antigua).
import { ORDER_STATUSES } from "@/shared/contract";
import type { OrderRow } from "@/features/orders/row";

export const SORT_KEYS = ["status", "amount", "createdAt", "updatedAt"] as const;
export type SortKey = (typeof SORT_KEYS)[number];
export type SortDirection = "asc" | "desc";
export interface SortState {
  key: SortKey;
  direction: SortDirection;
}

/** Cada clic en un encabezado: ascendente, luego descendente y, por último, el orden original. */
export function nextSort(current: SortState | null, key: SortKey): SortState | null {
  if (current?.key !== key) {
    return { key, direction: "asc" };
  }
  return current.direction === "asc" ? { key, direction: "desc" } : null;
}

function valueOf(row: OrderRow, key: SortKey): number | null {
  switch (key) {
    case "status":
      return ORDER_STATUSES.indexOf(row.status); // por el avance de la orden, no por el alfabeto
    case "amount":
      return row.amountValue;
    case "createdAt":
    case "updatedAt": {
      const time = Date.parse(row[key]);
      return Number.isNaN(time) ? null : time;
    }
  }
}

/** Devuelve una copia ordenada. Lo que no tiene valor va al final en cualquier sentido; los empates conservan su orden. */
export function sortRows(rows: readonly OrderRow[], sort: SortState | null): OrderRow[] {
  if (sort === null) {
    return [...rows];
  }
  const sign = sort.direction === "asc" ? 1 : -1;
  return [...rows].sort((a, b) => {
    const left = valueOf(a, sort.key);
    const right = valueOf(b, sort.key);
    if (left === null || right === null) {
      return left === right ? 0 : left === null ? 1 : -1;
    }
    return (left - right) * sign;
  });
}
