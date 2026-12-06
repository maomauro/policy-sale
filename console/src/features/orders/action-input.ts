import { z } from "zod";
import { OperatorAction } from "@/shared/contract";

const ORDER_ID = /^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$/;

/** Largo máximo del motivo (contrato 4: de 1 a 500 caracteres). */
export const MAX_REASON = 500;

/**
 * Lo que la consola acepta antes de llamar al orquestador. El operador no viaja aquí: lo toma el
 * orquestador de la sesión (ADR-0008), nunca de lo que envíe el navegador.
 */
export const ActionInput = z.object({
  orderId: z.string().regex(ORDER_ID),
  action: OperatorAction,
  reason: z.string().trim().min(1).max(MAX_REASON),
});
export type ActionInput = z.infer<typeof ActionInput>;
