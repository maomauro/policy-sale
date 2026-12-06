"use client";

import { useRouter } from "next/navigation";
import { useEffect, useRef, useState, useTransition, type FormEvent } from "react";
import { applyActionAction } from "@/features/orders/actions";
import { MAX_REASON } from "@/features/orders/action-input";
import { ACTION_LABELS, STATUS_LABELS } from "@/features/orders/row";
import { OPERATOR_ACTIONS, type OperatorAction, type OrderStatus } from "@/shared/contract";

interface Props {
  orderId: string;
  shortId: string;
  status: OrderStatus;
  operator: string;
}

interface Notice {
  kind: "ok" | "warning";
  text: string;
}

/** Qué hará cada acción, dicho antes de pedir la confirmación. */
const EFFECTS: Record<OperatorAction, string> = {
  "retry-issue": "Se vuelve a intentar la emisión de la póliza. La orden pasará a «Emitiendo».",
  "mark-reversal":
    "Se registra que el reverso se hizo de forma manual. La orden pasará a «Reversada». El sistema no devuelve dinero por sí solo.",
};

/**
 * Acciones del operador. Solo se ofrecen cuando la orden requiere reverso (es el único estado en
 * que el orquestador las acepta) y siempre piden confirmación y un motivo. El operador que queda
 * registrado lo decide el orquestador por la sesión; aquí solo se muestra.
 */
export function OrderActions({ orderId, shortId, status, operator }: Props) {
  const router = useRouter();
  const dialogRef = useRef<HTMLDialogElement>(null);
  const [action, setAction] = useState<OperatorAction | null>(null);
  const [reason, setReason] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<Notice | null>(null);
  const [pending, startTransition] = useTransition();
  const available = status === "REFUND_REQUIRED";

  // Si la orden cambia mientras el diálogo está abierto (otro operador, la reconciliación), se cierra.
  useEffect(() => {
    if (!available) {
      dialogRef.current?.close();
    }
  }, [available]);

  function open(next: OperatorAction) {
    setNotice(null);
    setError(null);
    setReason("");
    setAction(next);
    dialogRef.current?.showModal();
  }

  function reset() {
    setAction(null);
    setReason("");
    setError(null);
  }

  function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!action) {
      return;
    }
    if (reason.trim() === "") {
      setError("Escribe el motivo.");
      return;
    }
    startTransition(async () => {
      const result = await applyActionAction({ orderId, action, reason });
      if (result.ok) {
        dialogRef.current?.close();
        setNotice({
          kind: "ok",
          text: `${ACTION_LABELS[result.action]}: registrada. Estado actual: ${STATUS_LABELS[result.status]}.`,
        });
        router.refresh();
        return;
      }
      if (result.sessionExpired) {
        router.push("/login?expired=1");
        return;
      }
      if (result.outdated) {
        dialogRef.current?.close();
        setNotice({ kind: "warning", text: result.message });
        router.refresh();
        return;
      }
      setError(result.message);
    });
  }

  return (
    <div>
      {available ? (
        <>
          <p className="muted">Esta orden requiere reverso. Elige qué hacer; se te pedirá confirmar y explicar el motivo.</p>
          <div className="actions">
            {OPERATOR_ACTIONS.map((candidate) => (
              <button key={candidate} type="button" className="secondary" onClick={() => open(candidate)}>
                {ACTION_LABELS[candidate]}
              </button>
            ))}
          </div>
        </>
      ) : (
        <p className="muted">Las acciones solo están disponibles cuando la orden requiere reverso.</p>
      )}

      {notice ? (
        <p role="status" className={notice.kind === "ok" ? "success" : "notice"}>
          {notice.text}
        </p>
      ) : null}

      <dialog
        ref={dialogRef}
        aria-labelledby="action-title"
        onClose={reset}
        onCancel={(event) => {
          if (pending) {
            event.preventDefault(); // no se cierra con Esc mientras se envía
          }
        }}
      >
        {action ? (
          <form onSubmit={onSubmit} className="dialog-body">
            <h2 id="action-title">{ACTION_LABELS[action]}</h2>
            <p>
              Orden <span className="mono">{shortId}</span>. La ejecutas como <strong>{operator}</strong> y queda registrada con tu
              nombre.
            </p>
            <p className="muted">{EFFECTS[action]}</p>
            <div className="field">
              <label htmlFor="reason">Motivo (obligatorio)</label>
              <textarea
                id="reason"
                name="reason"
                required
                rows={4}
                maxLength={MAX_REASON}
                value={reason}
                onChange={(event) => setReason(event.target.value)}
                disabled={pending}
              />
              <span className="muted small">
                {reason.length} de {MAX_REASON}
              </span>
            </div>
            {error ? (
              <p role="alert" className="error">
                {error}
              </p>
            ) : null}
            <div className="actions">
              <button type="submit" disabled={pending}>
                {pending ? "Enviando…" : "Confirmar"}
              </button>
              <button type="button" className="secondary" onClick={() => dialogRef.current?.close()} disabled={pending}>
                Cancelar
              </button>
            </div>
          </form>
        ) : null}
      </dialog>
    </div>
  );
}
