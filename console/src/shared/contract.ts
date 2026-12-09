// Contrato del orquestador (docs/api/contratos.md, secciones 2.1, 4 y 4.1).
// Los tipos de TypeScript salen de estos esquemas (z.infer): lo que la consola cree que recibe
// y lo que valida en tiempo de ejecución es lo mismo, sin tipos escritos a mano que se desfasen.
import { z } from "zod";

export const ORDER_STATUSES = [
  "CREATED",
  "QUOTED",
  "PAYMENT_PENDING",
  "PAID",
  "ISSUING",
  "ISSUED",
  "FAILED",
  "REFUND_REQUIRED",
  "REFUNDED",
] as const;

export const OrderStatus = z.enum(ORDER_STATUSES);
export type OrderStatus = z.infer<typeof OrderStatus>;

export const OPERATOR_ACTIONS = ["retry-issue", "mark-reversal"] as const;
export const OperatorAction = z.enum(OPERATOR_ACTIONS);
export type OperatorAction = z.infer<typeof OperatorAction>;

/** Un elemento de GET /orders. El valor es el del pago o, si no, el de la cotización. */
export const OrderSummary = z.object({
  id: z.string(),
  status: OrderStatus,
  amount: z.string().nullable(),
  currency: z.string().nullable(),
  createdAt: z.string(),
  updatedAt: z.string(),
});
export type OrderSummary = z.infer<typeof OrderSummary>;

/**
 * Un elemento de GET /orders: el resumen más los datos del cliente y del vehículo (la placa viene
 * enmascarada y el documento nunca viene) y la línea de tiempo, los estados por los que pasó, en orden.
 */
export const OrderListItem = OrderSummary.extend({
  plateMasked: z.string(),
  vehicleType: z.string(),
  vehicleYear: z.number().int(),
  cityCode: z.string(),
  timeline: z.array(OrderStatus),
});
export type OrderListItem = z.infer<typeof OrderListItem>;

/** Respuesta de GET /orders: de la más nueva a la más antigua, con cursor opaco y el total que cumple los filtros. */
export const OrderPage = z.object({
  items: z.array(OrderListItem),
  nextCursor: z.string().nullable(),
  total: z.number().int().nonnegative(),
});
export type OrderPage = z.infer<typeof OrderPage>;

/** Entrada de la línea de tiempo (ORDER_EVENTS), con lo que respondió el tercero en ese paso. */
export const OrderEvent = z.object({
  type: z.string(),
  fromStatus: OrderStatus.nullable(),
  toStatus: OrderStatus.nullable(),
  thirdPartyResponse: z.unknown(),
  correlationId: z.string(),
  createdAt: z.string(),
});
export type OrderEvent = z.infer<typeof OrderEvent>;

/** Acción del operador ya aplicada (OPS_ACTIONS). */
export const OrderActionEntry = z.object({
  action: OperatorAction,
  reason: z.string(),
  operator: z.string(),
  createdAt: z.string(),
});
export type OrderActionEntry = z.infer<typeof OrderActionEntry>;

/** Respuesta de GET /orders/{id}. La placa viene enmascarada y el documento nunca viene. */
export const OrderDetail = OrderSummary.extend({
  plateMasked: z.string(),
  vehicleYear: z.number().int(),
  vehicleType: z.string(),
  cityCode: z.string(),
  policyNumber: z.string().nullable(),
  correlationId: z.string(),
  version: z.number().int(),
  events: z.array(OrderEvent),
  actions: z.array(OrderActionEntry),
});
export type OrderDetail = z.infer<typeof OrderDetail>;

/** Respuesta de POST /orders/{id}/actions. */
export const ActionResponse = z.object({
  orderId: z.string(),
  status: OrderStatus,
  action: OperatorAction,
});
export type ActionResponse = z.infer<typeof ActionResponse>;

/** Aviso del flujo en vivo (GET /events, evento `order.changed`). No lleva datos personales. */
export const OrderChanged = z.object({
  orderId: z.string(),
  status: OrderStatus,
  updatedAt: z.string(),
});
export type OrderChanged = z.infer<typeof OrderChanged>;

/** Respuesta de POST /auth/login. */
export const LoginResponse = z.object({
  token: z.string(),
  expiresAt: z.string(),
  operator: z.string(),
});
export type LoginResponse = z.infer<typeof LoginResponse>;

/** Respuesta de GET /auth/session. */
export const SessionResponse = z.object({
  operator: z.string(),
  expiresAt: z.string(),
});
export type SessionResponse = z.infer<typeof SessionResponse>;

/** Cuerpo de error (Problem Details, RFC 9457); se lee con tolerancia. */
export const ProblemDetails = z.object({
  code: z.string().optional(),
  detail: z.string().optional(),
  correlationId: z.string().optional(),
});
export type ProblemDetails = z.infer<typeof ProblemDetails>;
