"use client";

import { useRouter } from "next/navigation";
import { useEffect, useRef, useState } from "react";
import { parseChange, reconnectDelay } from "@/features/orders/live";
import type { OrderChanged } from "@/shared/contract";

export interface StreamHandlers {
  /** Se llama cada vez que se abre o se reabre el flujo: lo ocurrido mientras no estaba conectado no se repite. */
  onOpen: () => void;
  onChange: (change: OrderChanged) => void;
}

/**
 * Se conecta al flujo en vivo (`/api/events`, el intermediario de la consola; ver contratos 2.2).
 * El navegador reabre solo una conexión caída; si el servidor la rechaza (sesión vencida, cupo
 * lleno) la da por cerrada y aquí se reintenta con espera creciente, comprobando antes si la
 * sesión sigue vigente para llevar al operador al login en vez de reintentar sin fin.
 */
export function useOrderStream(handlers: StreamHandlers): { connected: boolean } {
  const router = useRouter();
  const latest = useRef(handlers);
  const [connected, setConnected] = useState(false);

  useEffect(() => {
    latest.current = handlers;
  });

  useEffect(() => {
    let source: EventSource | undefined;
    let timer: ReturnType<typeof setTimeout> | undefined;
    let failures = 0;
    let stopped = false;

    const connect = () => {
      const stream = new EventSource("/api/events");
      source = stream;
      stream.addEventListener("open", () => {
        failures = 0;
        setConnected(true);
        latest.current.onOpen();
      });
      stream.addEventListener("order.changed", (event) => {
        const change = parseChange((event as MessageEvent<unknown>).data);
        if (change) {
          latest.current.onChange(change);
        }
      });
      stream.addEventListener("error", () => {
        setConnected(false);
        if (stream.readyState !== EventSource.CLOSED) {
          return; // el navegador la reabre solo
        }
        stream.close();
        failures += 1;
        void sessionExpired().then((expired) => {
          if (stopped) {
            return;
          }
          if (expired) {
            router.push("/login?expired=1");
            return;
          }
          timer = setTimeout(connect, reconnectDelay(failures));
        });
      });
    };

    connect();
    return () => {
      stopped = true;
      clearTimeout(timer);
      source?.close();
    };
  }, [router]);

  return { connected };
}

/** Solo un 401 confirma que la sesión venció; cualquier otra falla no saca al operador. */
async function sessionExpired(): Promise<boolean> {
  try {
    const res = await fetch("/api/session", { cache: "no-store" });
    return res.status === 401;
  } catch {
    return false;
  }
}
