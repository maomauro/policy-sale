import { notFound } from "next/navigation";
import { getOrder } from "@/features/orders/api";
import { OrderDetailView } from "@/features/orders/order-detail";
import type { OrderDetail } from "@/shared/contract";
import { ApiError } from "@/shared/orchestrator";
import { withSession } from "@/shared/session";

const ORDER_ID = /^[0-9a-fA-F-]{36}$/;

export default async function OrderPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  if (!ORDER_ID.test(id)) {
    notFound();
  }
  let order: OrderDetail;
  try {
    order = await withSession((token) => getOrder(token, id));
  } catch (error) {
    if (error instanceof ApiError && error.status === 404) {
      notFound();
    }
    throw error;
  }
  return <OrderDetailView order={order} />;
}
