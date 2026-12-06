import { describe, expect, it } from "vitest";
import { describeError, isOutdatedOrder } from "@/shared/errors";
import { ApiError } from "@/shared/orchestrator";

describe("errores de las acciones del operador", () => {
  it("explica el conflicto de estado sin mostrar el detalle interno", () => {
    const text = describeError(new ApiError(409, "INVALID_ORDER_STATE", "detalle interno"));
    expect(text).toContain("ya no está pendiente de reverso");
    expect(text).not.toContain("detalle interno");
  });

  it("explica que la orden cambió mientras se procesaba", () => {
    expect(describeError(new ApiError(409, "ORDER_CHANGED", "x"))).toContain("cambió");
  });

  it("marca como desactualizada la orden ante cualquier 409 y solo ante eso", () => {
    expect(isOutdatedOrder(new ApiError(409, "INVALID_ORDER_STATE", "x"))).toBe(true);
    expect(isOutdatedOrder(new ApiError(409, "ORDER_CHANGED", "x"))).toBe(true);
    expect(isOutdatedOrder(new ApiError(400, "INVALID_REQUEST", "x"))).toBe(false);
    expect(isOutdatedOrder(new Error("x"))).toBe(false);
  });
});
