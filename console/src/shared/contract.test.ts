import { describe, expect, it } from "vitest";
import { ActionResponse, LoginResponse, OrderDetail, OrderPage } from "@/shared/contract";

const summary = {
  id: "0d0c4f0e-0000-4000-8000-000000000001",
  status: "REFUND_REQUIRED",
  amount: "1250000.00",
  currency: "COP",
  createdAt: "2026-12-06T17:00:00Z",
  updatedAt: "2026-12-06T17:05:00Z",
};

const listItem = {
  ...summary,
  plateMasked: "***123",
  vehicleType: "CAR",
  vehicleYear: 2020,
  cityCode: "11001",
  timeline: ["CREATED", "QUOTED", "PAYMENT_PENDING"],
};

const detail = {
  ...summary,
  plateMasked: "***123",
  vehicleYear: 2020,
  vehicleType: "CAR",
  cityCode: "11001",
  policyNumber: null,
  correlationId: "corr-1",
  version: 6,
  events: [
    {
      type: "STATE_CHANGE",
      fromStatus: null,
      toStatus: "CREATED",
      thirdPartyResponse: null,
      correlationId: "corr-1",
      createdAt: "2026-12-06T17:00:00Z",
    },
    {
      type: "STATE_CHANGE",
      fromStatus: "CREATED",
      toStatus: "QUOTED",
      thirdPartyResponse: { quoteId: "q-1", premium: "1200000.00" },
      correlationId: "corr-1",
      createdAt: "2026-12-06T17:00:01Z",
    },
  ],
  actions: [{ action: "retry-issue", reason: "el emisor volvió", operator: "ana", createdAt: "2026-12-06T17:06:00Z" }],
};

describe("contrato de órdenes", () => {
  it("acepta una página con cursor y con valores nulos mientras no hay cotización", () => {
    const page = OrderPage.safeParse({ items: [listItem, { ...listItem, amount: null, currency: null, timeline: [] }], nextCursor: null, total: 2 });
    expect(page.success).toBe(true);
  });

  it("rechaza una página sin total o con un total negativo", () => {
    expect(OrderPage.safeParse({ items: [], nextCursor: null }).success).toBe(false);
    expect(OrderPage.safeParse({ items: [], nextCursor: null, total: -1 }).success).toBe(false);
    expect(OrderPage.safeParse({ items: [], nextCursor: null, total: 1.5 }).success).toBe(false);
  });

  it("rechaza un estado que el contrato no define", () => {
    const page = OrderPage.safeParse({ items: [{ ...listItem, status: "PENDING" }], nextCursor: null, total: 1 });
    expect(page.success).toBe(false);
  });

  it("rechaza una fila sin los datos del vehículo o con un estado desconocido en la línea de tiempo", () => {
    const sinPlaca: Record<string, unknown> = { ...listItem };
    delete sinPlaca.plateMasked;
    expect(OrderPage.safeParse({ items: [sinPlaca], nextCursor: null, total: 1 }).success).toBe(false);
    expect(OrderPage.safeParse({ items: [{ ...listItem, timeline: ["CREATED", "PENDING"] }], nextCursor: null, total: 1 }).success).toBe(false);
  });

  it("acepta el detalle con la respuesta del tercero tal como llega", () => {
    const parsed = OrderDetail.safeParse(detail);
    expect(parsed.success).toBe(true);
    if (parsed.success) {
      expect(parsed.data.events[0]?.thirdPartyResponse).toBeNull();
      expect(parsed.data.events[1]?.thirdPartyResponse).toEqual({ quoteId: "q-1", premium: "1200000.00" });
    }
  });

  it("rechaza un detalle al que le falta la línea de tiempo", () => {
    expect(OrderDetail.safeParse({ ...detail, events: undefined }).success).toBe(false);
  });

  it("rechaza una acción de operador desconocida", () => {
    const bad = { ...detail, actions: [{ ...detail.actions[0], action: "delete-order" }] };
    expect(OrderDetail.safeParse(bad).success).toBe(false);
  });

  it("el detalle no define placa ni documento en claro", () => {
    const keys = Object.keys(OrderDetail.shape);
    expect(keys).toContain("plateMasked");
    expect(keys).not.toContain("plate");
    expect(keys).not.toContain("document");
  });

  it("valida la respuesta del login", () => {
    expect(LoginResponse.safeParse({ token: "t", expiresAt: "2026-12-06T18:00:00Z", operator: "ana" }).success).toBe(true);
    expect(LoginResponse.safeParse({ token: "t" }).success).toBe(false);
  });
});

describe("ActionResponse", () => {
  it("acepta la respuesta de una acción del operador", () => {
    const parsed = ActionResponse.safeParse({ orderId: summary.id, status: "ISSUING", action: "retry-issue" });
    expect(parsed.success).toBe(true);
  });

  it("rechaza un estado o una acción fuera del contrato", () => {
    expect(ActionResponse.safeParse({ orderId: summary.id, status: "OTRO", action: "retry-issue" }).success).toBe(false);
    expect(ActionResponse.safeParse({ orderId: summary.id, status: "ISSUING", action: "borrar" }).success).toBe(false);
  });
});
