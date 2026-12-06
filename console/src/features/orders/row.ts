// Presentación de las órdenes. Todo el texto se prepara en el servidor (fechas, valores): así el
// navegador pinta exactamente lo mismo que el servidor y no hay diferencias al hidratar.
import type { OperatorAction, OrderStatus, OrderSummary } from "@/shared/contract";

export const STATUS_LABELS: Record<OrderStatus, string> = {
  CREATED: "Creada",
  QUOTED: "Cotizada",
  PAYMENT_PENDING: "Pago pendiente",
  PAID: "Pagada",
  ISSUING: "Emitiendo",
  ISSUED: "Emitida",
  FAILED: "Fallida",
  REFUND_REQUIRED: "Requiere reverso",
  REFUNDED: "Reversada",
};

export const ACTION_LABELS: Record<OperatorAction, string> = {
  "retry-issue": "Reintentar emisión",
  "mark-reversal": "Marcar para reverso",
};

export const EVENT_TYPE_LABELS: Record<string, string> = {
  STATE_CHANGE: "Cambio de estado",
  RECONCILIATION_ATTEMPT: "Intento de reconciliación",
};

export interface OrderRow {
  id: string;
  shortId: string;
  status: OrderStatus;
  statusLabel: string;
  amountLabel: string;
  /** Valor numérico, solo para ordenar; null mientras la orden no tiene cotización. */
  amountValue: number | null;
  createdAt: string;
  updatedAt: string;
  createdLabel: string;
  updatedLabel: string;
}

const dateTimeFormat = new Intl.DateTimeFormat("es-CO", {
  timeZone: "America/Bogota",
  day: "2-digit",
  month: "short",
  year: "numeric",
  hour: "2-digit",
  minute: "2-digit",
  second: "2-digit",
  hourCycle: "h23",
});

/** Fecha y hora de Colombia. Un valor que no es fecha se muestra como raya. */
export function formatDateTime(iso: string): string {
  const date = new Date(iso);
  return Number.isNaN(date.getTime()) ? "—" : dateTimeFormat.format(date);
}

/** Valor con su moneda; raya mientras la orden no tiene cotización. */
export function formatMoney(amount: string | null, currency: string | null): string {
  if (amount === null || currency === null) {
    return "—";
  }
  const value = Number(amount);
  if (!Number.isFinite(value)) {
    return `${amount} ${currency}`;
  }
  try {
    return new Intl.NumberFormat("es-CO", { style: "currency", currency }).format(value);
  } catch {
    return `${amount} ${currency}`;
  }
}

const countFormat = new Intl.NumberFormat("es-CO");

/** Cantidad con separador de miles (1.234). */
export function formatCount(count: number): string {
  return countFormat.format(count);
}

export function toRow(order: OrderSummary): OrderRow {
  return {
    id: order.id,
    shortId: order.id.slice(0, 8),
    status: order.status,
    statusLabel: STATUS_LABELS[order.status],
    amountLabel: formatMoney(order.amount, order.currency),
    amountValue: order.amount === null || !Number.isFinite(Number(order.amount)) ? null : Number(order.amount),
    createdAt: order.createdAt,
    updatedAt: order.updatedAt,
    createdLabel: formatDateTime(order.createdAt),
    updatedLabel: formatDateTime(order.updatedAt),
  };
}
