import { describe, expect, it } from "vitest";
import { ActionInput, MAX_REASON } from "@/features/orders/action-input";

const orderId = "0996c757-4176-4865-af8f-9d8386d0ac6b";

describe("ActionInput", () => {
  it("acepta una acción válida y recorta los espacios del motivo", () => {
    const parsed = ActionInput.safeParse({ orderId, action: "retry-issue", reason: "  el emisor ya respondió  " });
    expect(parsed.success && parsed.data.reason).toBe("el emisor ya respondió");
  });

  it("acepta el motivo en su largo máximo y rechaza uno más largo", () => {
    expect(ActionInput.safeParse({ orderId, action: "mark-reversal", reason: "a".repeat(MAX_REASON) }).success).toBe(true);
    expect(ActionInput.safeParse({ orderId, action: "mark-reversal", reason: "a".repeat(MAX_REASON + 1) }).success).toBe(false);
  });

  it("rechaza un motivo vacío o solo de espacios", () => {
    expect(ActionInput.safeParse({ orderId, action: "retry-issue", reason: "" }).success).toBe(false);
    expect(ActionInput.safeParse({ orderId, action: "retry-issue", reason: "   " }).success).toBe(false);
  });

  it("rechaza una acción desconocida y una orden que no es un identificador", () => {
    expect(ActionInput.safeParse({ orderId, action: "borrar", reason: "x" }).success).toBe(false);
    expect(ActionInput.safeParse({ orderId: "../otra", action: "retry-issue", reason: "x" }).success).toBe(false);
  });

  it("no deja pasar al operador: lo decide el orquestador por la sesión", () => {
    const parsed = ActionInput.safeParse({ orderId, action: "retry-issue", reason: "x", operator: "otro" });
    expect(parsed.success && "operator" in parsed.data).toBe(false);
  });
});
