// Presentación de las órdenes. Todo el texto se prepara en el servidor (fechas, valores): así el
// navegador pinta exactamente lo mismo que el servidor y no hay diferencias al hidratar.
import type { OperatorAction, OrderListItem, OrderStatus } from "@/shared/contract";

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

const VEHICLE_TYPE_LABELS: Record<string, string> = {
  CAR: "Automóvil",
  MOTORCYCLE: "Moto",
  TRUCK: "Camión",
};

/** Tipo y año del vehículo; un tipo que no se conoce se muestra tal como llega. */
export function formatVehicle(type: string, year: number): string {
  return `${VEHICLE_TYPE_LABELS[type] ?? type} · ${year}`;
}

export interface OrderRow {
  id: string;
  shortId: string;
  status: OrderStatus;
  statusLabel: string;
  amountLabel: string;
  /** Valor numérico, solo para ordenar; null mientras la orden no tiene cotización. */
  amountValue: number | null;
  /** Placa enmascarada (el documento nunca llega a la consola). */
  plateMasked: string;
  vehicleLabel: string;
  cityCode: string;
  /** Estados por los que pasó la orden, en orden, con su texto. */
  timeline: { status: OrderStatus; label: string }[];
  createdAt: string;
  updatedAt: string;
  createdLabel: string;
  updatedLabel: string;
}

const dateTimeFormat = new Intl.DateTimeFormat("es-CO", {
  timeZone: "America/Bogota",
  day: "2-digit",
  month: "2-digit",
  year: "numeric",
  hour: "2-digit",
  minute: "2-digit",
  second: "2-digit",
  hourCycle: "h23",
});

/** Fecha y hora de Colombia en formato corto (07/12/2026 14:21:38). Un valor que no es fecha se muestra como raya. */
export function formatDateTime(iso: string): string {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) {
    return "—";
  }
  const part = Object.fromEntries(dateTimeFormat.formatToParts(date).map((p) => [p.type, p.value]));
  return `${part.day}/${part.month}/${part.year} ${part.hour}:${part.minute}:${part.second}`;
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

export function toRow(order: OrderListItem): OrderRow {
  return {
    id: order.id,
    shortId: order.id.slice(0, 8),
    status: order.status,
    statusLabel: STATUS_LABELS[order.status],
    amountLabel: formatMoney(order.amount, order.currency),
    amountValue: order.amount === null || !Number.isFinite(Number(order.amount)) ? null : Number(order.amount),
    plateMasked: order.plateMasked,
    vehicleLabel: formatVehicle(order.vehicleType, order.vehicleYear),
    cityCode: order.cityCode,
    timeline: order.timeline.map((status) => ({ status, label: STATUS_LABELS[status] })),
    createdAt: order.createdAt,
    updatedAt: order.updatedAt,
    createdLabel: formatDateTime(order.createdAt),
    updatedLabel: formatDateTime(order.updatedAt),
  };
}
