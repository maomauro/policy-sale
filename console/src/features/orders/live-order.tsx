"use client";

import { useRouter } from "next/navigation";
import { useEffect, useRef } from "react";
import { LiveStatus } from "@/features/orders/live-status";
import { useOrderStream } from "@/features/orders/use-order-stream";

const DEBOUNCE_MS = 400;

/** Vuelve a leer el detalle cuando cambia esta orden, y al reabrir el flujo. */
export function LiveOrder({ orderId }: { orderId: string }) {
  const router = useRouter();
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined);

  const refresh = () => {
    clearTimeout(timer.current);
    timer.current = setTimeout(() => router.refresh(), DEBOUNCE_MS);
  };

  const { connected } = useOrderStream({
    onOpen: refresh,
    onChange: (change) => {
      if (change.orderId === orderId) {
        refresh();
      }
    },
  });

  useEffect(() => () => clearTimeout(timer.current), []);

  return <LiveStatus connected={connected} />;
}
