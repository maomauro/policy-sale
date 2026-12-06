// Filtros de la lista de órdenes y su traducción a la consulta de GET /orders (contratos 2.1).
import { z } from "zod";
import { OrderStatus } from "@/shared/contract";

/** Tamaños de página que ofrece la consola; el orquestador acepta de 1 a 100. */
export const PAGE_SIZES = [10, 20, 50, 100] as const;
export const DEFAULT_PAGE_SIZE = PAGE_SIZES[0];

/** Los días de los filtros son fechas de Colombia (UTC-5, sin horario de verano). */
const BOGOTA_OFFSET = "-05:00";
const DAY_MS = 86_400_000;
const DAY_PATTERN = /^\d{4}-\d{2}-\d{2}$/;

export const OrderFilters = z.object({
  status: OrderStatus.optional(),
  plate: z.string().max(40).optional(),
  document: z.string().max(40).optional(),
  /** Día en formato AAAA-MM-DD, inclusivo. */
  createdFrom: z.string().max(10).optional(),
  /** Día en formato AAAA-MM-DD, inclusivo. */
  createdTo: z.string().max(10).optional(),
});
export type OrderFilters = z.infer<typeof OrderFilters>;

/** Lo que recibe la acción de servidor que busca órdenes. Se valida porque llega del navegador. */
export const SearchInput = z.object({
  filters: OrderFilters,
  cursor: z.string().max(512).optional(),
  limit: z.number().int().min(1).max(100).optional(),
});
export type SearchInput = z.infer<typeof SearchInput>;

/** Inicio del día (hora de Colombia) como instante UTC en RFC 3339. */
export function bogotaDayStart(day: string): string | undefined {
  if (!DAY_PATTERN.test(day)) {
    return undefined;
  }
  const start = new Date(`${day}T00:00:00${BOGOTA_OFFSET}`);
  return Number.isNaN(start.getTime()) ? undefined : start.toISOString();
}

/** Inicio del día siguiente: el orquestador toma createdTo como límite exclusivo. */
export function bogotaNextDayStart(day: string): string | undefined {
  const start = bogotaDayStart(day);
  return start === undefined ? undefined : new Date(new Date(start).getTime() + DAY_MS).toISOString();
}

/** Arma la cadena de consulta de GET /orders; omite lo vacío. */
export function buildListQuery(filters: OrderFilters, cursor?: string, limit: number = DEFAULT_PAGE_SIZE): string {
  const params = new URLSearchParams();
  const put = (key: string, value: string | undefined) => {
    const clean = value?.trim();
    if (clean) {
      params.set(key, clean);
    }
  };
  put("status", filters.status);
  put("plate", filters.plate);
  put("document", filters.document);
  put("createdFrom", filters.createdFrom ? bogotaDayStart(filters.createdFrom.trim()) : undefined);
  put("createdTo", filters.createdTo ? bogotaNextDayStart(filters.createdTo.trim()) : undefined);
  put("cursor", cursor);
  params.set("limit", String(limit));
  return params.toString();
}

function text(form: FormData, name: string): string | undefined {
  const value = form.get(name);
  if (typeof value !== "string") {
    return undefined;
  }
  const clean = value.trim();
  return clean === "" ? undefined : clean;
}

/** Lee los filtros del formulario; un estado que no existe se ignora. */
export function filtersFromForm(form: FormData): OrderFilters {
  const status = OrderStatus.safeParse(text(form, "status"));
  return {
    status: status.success ? status.data : undefined,
    plate: text(form, "plate"),
    document: text(form, "document"),
    createdFrom: text(form, "createdFrom"),
    createdTo: text(form, "createdTo"),
  };
}
