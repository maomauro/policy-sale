"use server";

import { describeError } from "@/shared/errors";
import { ApiError } from "@/shared/orchestrator";
import { readToken } from "@/shared/session";
import { listOrders } from "@/features/orders/api";
import { SearchInput } from "@/features/orders/filters";
import { toRow } from "@/features/orders/row";
import type { SearchResult } from "@/features/orders/types";

const SESSION_EXPIRED: SearchResult = { ok: false, message: "Tu sesión venció. Inicia sesión de nuevo.", sessionExpired: true };

/**
 * Busca una página de órdenes. Es un punto de entrada público del servidor, así que valida lo que
 * llega y toma el token de la cookie, nunca de lo que envíe el navegador. Los filtros viajan en el
 * cuerpo de la solicitud y no en la URL: la placa y el documento no quedan en el historial.
 */
export async function searchOrdersAction(input: unknown): Promise<SearchResult> {
  const parsed = SearchInput.safeParse(input);
  if (!parsed.success) {
    return { ok: false, message: "Los filtros no son válidos." };
  }
  const token = await readToken();
  if (!token) {
    return SESSION_EXPIRED;
  }
  try {
    const page = await listOrders(token, parsed.data.filters, parsed.data.cursor);
    return { ok: true, rows: page.items.map(toRow), nextCursor: page.nextCursor };
  } catch (error) {
    if (error instanceof ApiError && error.status === 401) {
      return SESSION_EXPIRED;
    }
    if (error instanceof ApiError) {
      console.error("searchOrders falló", { status: error.status, code: error.code, correlationId: error.correlationId });
    }
    return { ok: false, message: describeError(error) };
  }
}
