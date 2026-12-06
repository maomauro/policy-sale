"use server";

import { describeError, isOutdatedOrder } from "@/shared/errors";
import { ApiError } from "@/shared/orchestrator";
import { readToken } from "@/shared/session";
import { listOrders, postAction } from "@/features/orders/api";
import { ActionInput } from "@/features/orders/action-input";
import { SearchInput } from "@/features/orders/filters";
import { toRow } from "@/features/orders/row";
import type { ActionResult, SearchResult } from "@/features/orders/types";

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
    const page = await listOrders(token, parsed.data.filters, parsed.data.cursor, parsed.data.limit);
    return { ok: true, rows: page.items.map(toRow), nextCursor: page.nextCursor, total: page.total };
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

/**
 * Aplica una acción del operador (reintentar emisión o marcar para reverso). Igual que la
 * búsqueda: valida lo que llega y toma el token de la cookie. El motivo es texto libre, así que
 * no se escribe en los logs.
 */
export async function applyActionAction(input: unknown): Promise<ActionResult> {
  const parsed = ActionInput.safeParse(input);
  if (!parsed.success) {
    return { ok: false, message: "Revisa la acción y el motivo (de 1 a 500 caracteres)." };
  }
  const token = await readToken();
  if (!token) {
    return { ok: false, message: "Tu sesión venció. Inicia sesión de nuevo.", sessionExpired: true };
  }
  try {
    const done = await postAction(token, parsed.data.orderId, parsed.data.action, parsed.data.reason);
    return { ok: true, status: done.status, action: done.action };
  } catch (error) {
    if (error instanceof ApiError && error.status === 401) {
      return { ok: false, message: "Tu sesión venció. Inicia sesión de nuevo.", sessionExpired: true };
    }
    if (error instanceof ApiError) {
      console.error("applyAction falló", { status: error.status, code: error.code, correlationId: error.correlationId });
    }
    return { ok: false, message: describeError(error), outdated: isOutdatedOrder(error) };
  }
}
