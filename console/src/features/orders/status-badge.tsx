import { STATUS_LABELS } from "@/features/orders/row";
import type { OrderStatus } from "@/shared/contract";

/** El estado va siempre con texto: el color solo refuerza, nunca es lo único que lo distingue. */
export function StatusBadge({ status }: { status: OrderStatus }) {
  return <span className={`badge badge-${status.toLowerCase().replaceAll("_", "-")}`}>{STATUS_LABELS[status]}</span>;
}
