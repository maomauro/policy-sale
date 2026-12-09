import { describe, expect, it } from "vitest";
import { toRow } from "@/features/orders/row";
import { nextSort, sortRows } from "@/features/orders/sort";
import type { OrderStatus } from "@/shared/contract";

function row(id: string, status: OrderStatus, amount: string | null, createdAt: string) {
  return toRow({
    id: `${id}0000000-0000-4000-8000-000000000000`,
    status,
    amount,
    currency: amount ? "COP" : null,
    createdAt,
    updatedAt: createdAt,
    plateMasked: "***123",
    vehicleType: "CAR",
    vehicleYear: 2020,
    cityCode: "11001",
    timeline: [],
  });
}

const rows = [
  row("a", "ISSUED", "300.00", "2026-12-06T10:00:00Z"),
  row("b", "PAID", "100.00", "2026-12-06T12:00:00Z"),
  row("c", "QUOTED", null, "2026-12-06T11:00:00Z"),
  row("d", "REFUND_REQUIRED", "200.00", "2026-12-06T09:00:00Z"),
];
const ids = (list: ReturnType<typeof sortRows>) => list.map((item) => item.shortId.slice(0, 1));

describe("nextSort", () => {
  it("recorre ascendente, descendente y sin orden", () => {
    const first = nextSort(null, "amount");
    expect(first).toEqual({ key: "amount", direction: "asc" });
    const second = nextSort(first, "amount");
    expect(second).toEqual({ key: "amount", direction: "desc" });
    expect(nextSort(second, "amount")).toBeNull();
  });

  it("al cambiar de columna empieza ascendente", () => {
    expect(nextSort({ key: "amount", direction: "desc" }, "status")).toEqual({ key: "status", direction: "asc" });
  });
});

describe("sortRows", () => {
  it("sin orden deja el de origen y no modifica la lista recibida", () => {
    const copy = sortRows(rows, null);
    expect(ids(copy)).toEqual(["a", "b", "c", "d"]);
    expect(copy).not.toBe(rows);
  });

  it("ordena el valor y deja al final lo que no tiene cotización, en ambos sentidos", () => {
    expect(ids(sortRows(rows, { key: "amount", direction: "asc" }))).toEqual(["b", "d", "a", "c"]);
    expect(ids(sortRows(rows, { key: "amount", direction: "desc" }))).toEqual(["a", "d", "b", "c"]);
  });

  it("ordena el estado por el avance de la orden y no por el alfabeto", () => {
    expect(ids(sortRows(rows, { key: "status", direction: "asc" }))).toEqual(["c", "b", "a", "d"]);
  });

  it("ordena por fecha", () => {
    expect(ids(sortRows(rows, { key: "createdAt", direction: "asc" }))).toEqual(["d", "a", "c", "b"]);
    expect(ids(sortRows(rows, { key: "updatedAt", direction: "desc" }))).toEqual(["b", "c", "a", "d"]);
  });

  it("conserva el orden de origen entre valores iguales", () => {
    const same = [row("x", "PAID", "100.00", "2026-12-06T10:00:00Z"), row("y", "PAID", "100.00", "2026-12-06T10:00:00Z")];
    expect(ids(sortRows(same, { key: "amount", direction: "desc" }))).toEqual(["x", "y"]);
  });
});
