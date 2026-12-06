import { ActionResponse, OrderDetail, OrderPage, type OperatorAction } from "@/shared/contract";
import { callOrchestrator } from "@/shared/orchestrator";
import { buildListQuery, type OrderFilters } from "@/features/orders/filters";

export function listOrders(token: string, filters: OrderFilters, cursor?: string, limit?: number): Promise<OrderPage> {
  return callOrchestrator(`/orders?${buildListQuery(filters, cursor, limit)}`, { token, schema: OrderPage });
}

export function getOrder(token: string, id: string): Promise<OrderDetail> {
  return callOrchestrator(`/orders/${encodeURIComponent(id)}`, { token, schema: OrderDetail });
}

export function postAction(token: string, orderId: string, action: OperatorAction, reason: string): Promise<ActionResponse> {
  return callOrchestrator(`/orders/${encodeURIComponent(orderId)}/actions`, {
    token,
    method: "POST",
    body: { action, reason },
    schema: ActionResponse,
  });
}
