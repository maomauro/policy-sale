import { describe, expect, it } from "vitest";
import { parseChange, reconnectDelay } from "@/features/orders/live";

describe("reconnectDelay", () => {
  it("duplica la espera en cada fallo seguido y se detiene en 30 s", () => {
    expect([1, 2, 3, 4, 5, 6, 20].map(reconnectDelay)).toEqual([3_000, 6_000, 12_000, 24_000, 30_000, 30_000, 30_000]);
  });

  it("trata un número inválido como el primer intento", () => {
    expect(reconnectDelay(0)).toBe(3_000);
    expect(reconnectDelay(-4)).toBe(3_000);
  });
});

describe("parseChange", () => {
  const valid = { orderId: "0996c757-4176-4865-af8f-9d8386d0ac6b", status: "ISSUED", updatedAt: "2026-12-06T18:00:00Z" };

  it("lee un aviso que cumple el contrato", () => {
    expect(parseChange(JSON.stringify(valid))).toEqual(valid);
  });

  it("descarta lo que no es texto, no es JSON o no cumple el contrato", () => {
    expect(parseChange(undefined)).toBeUndefined();
    expect(parseChange(42)).toBeUndefined();
    expect(parseChange("no es json")).toBeUndefined();
    expect(parseChange(JSON.stringify({ ...valid, status: "INVENTADO" }))).toBeUndefined();
    expect(parseChange(JSON.stringify({ orderId: valid.orderId }))).toBeUndefined();
    expect(parseChange("null")).toBeUndefined();
  });
});
