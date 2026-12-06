import { listOrders } from "@/features/orders/api";
import { OrdersList } from "@/features/orders/orders-list";
import { toRow } from "@/features/orders/row";
import { withSession } from "@/shared/session";

export default async function OrdersPage() {
  const page = await withSession((token) => listOrders(token, {}));
  return <OrdersList initialRows={page.items.map(toRow)} initialCursor={page.nextCursor} initialTotal={page.total} />;
}
