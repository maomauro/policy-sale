import { OrderDetail, OrderPage } from "@/shared/contract";
import { callOrchestrator } from "@/shared/orchestrator";
import { buildListQuery, type OrderFilters } from "@/features/orders/filters";

export function listOrders(token: string, filters: OrderFilters, cursor?: string): Promise<OrderPage> {
  return callOrchestrator(`/orders?${buildListQuery(filters, cursor)}`, { token, schema: OrderPage });
}

export function getOrder(token: string, id: string): Promise<OrderDetail> {
  return callOrchestrator(`/orders/${encodeURIComponent(id)}`, { token, schema: OrderDetail });
}
