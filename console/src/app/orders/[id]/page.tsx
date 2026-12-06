import { notFound } from "next/navigation";
import { getSession } from "@/features/operations/api";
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
  let operator: string;
  try {
    ({ order, operator } = await withSession(async (token) => {
      const [found, session] = await Promise.all([getOrder(token, id), getSession(token)]);
      return { order: found, operator: session.operator };
    }));
  } catch (error) {
    if (error instanceof ApiError && error.status === 404) {
      notFound();
    }
    throw error;
  }
  return <OrderDetailView order={order} operator={operator} />;
}
