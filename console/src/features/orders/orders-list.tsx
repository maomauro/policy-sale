"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useRef, useState, useTransition, type FormEvent } from "react";
import { searchOrdersAction } from "@/features/orders/actions";
import { filtersFromForm, type OrderFilters } from "@/features/orders/filters";
import { STATUS_LABELS, type OrderRow } from "@/features/orders/row";
import { StatusBadge } from "@/features/orders/status-badge";
import { ORDER_STATUSES } from "@/shared/contract";

interface Props {
  initialRows: OrderRow[];
  initialCursor: string | null;
}

export function OrdersList({ initialRows, initialCursor }: Props) {
  const router = useRouter();
  const formRef = useRef<HTMLFormElement>(null);
  const [rows, setRows] = useState(initialRows);
  const [cursor, setCursor] = useState(initialCursor);
  const [applied, setApplied] = useState<OrderFilters>({});
  const [error, setError] = useState<string | null>(null);
  const [pending, startTransition] = useTransition();

  function search(filters: OrderFilters, after: string | undefined) {
    startTransition(async () => {
      const result = await searchOrdersAction({ filters, cursor: after });
      if (!result.ok) {
        if (result.sessionExpired) {
          router.push("/login?expired=1");
          return;
        }
        setError(result.message);
        return;
      }
      setError(null);
      setApplied(filters);
      setRows((current) => (after === undefined ? result.rows : [...current, ...result.rows]));
      setCursor(result.nextCursor);
    });
  }

  function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    search(filtersFromForm(new FormData(event.currentTarget)), undefined);
  }

  function onClear() {
    formRef.current?.reset();
    search({}, undefined);
  }

  return (
    <section aria-labelledby="orders-title">
      <h1 id="orders-title">Órdenes</h1>

      <form ref={formRef} onSubmit={onSubmit} className="card filters">
        <div className="field">
          <label htmlFor="status">Estado</label>
          <select id="status" name="status" defaultValue="">
            <option value="">Todos</option>
            {ORDER_STATUSES.map((status) => (
              <option key={status} value={status}>
                {STATUS_LABELS[status]}
              </option>
            ))}
          </select>
        </div>
        <div className="field">
          <label htmlFor="plate">Placa (exacta)</label>
          <input id="plate" name="plate" type="text" maxLength={40} autoComplete="off" />
        </div>
        <div className="field">
          <label htmlFor="document">Documento (exacto)</label>
          <input id="document" name="document" type="text" maxLength={40} autoComplete="off" />
        </div>
        <div className="field">
          <label htmlFor="createdFrom">Creada desde</label>
          <input id="createdFrom" name="createdFrom" type="date" />
        </div>
        <div className="field">
          <label htmlFor="createdTo">Creada hasta</label>
          <input id="createdTo" name="createdTo" type="date" />
        </div>
        <div className="actions">
          <button type="submit" disabled={pending}>
            Buscar
          </button>
          <button type="button" className="secondary" onClick={onClear} disabled={pending}>
            Limpiar
          </button>
        </div>
      </form>

      <div aria-live="polite" className="muted summary">
        {error ? (
          <span role="alert" className="error">
            {error}
          </span>
        ) : pending ? (
          "Buscando…"
        ) : (
          `${rows.length} ${rows.length === 1 ? "orden" : "órdenes"}${cursor ? " (hay más)" : ""}${hasFilters(applied) ? " con los filtros aplicados" : ""}`
        )}
      </div>

      {rows.length === 0 && !pending ? (
        <p className="card muted">No hay órdenes que coincidan.</p>
      ) : (
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th scope="col">Orden</th>
                <th scope="col">Estado</th>
                <th scope="col">Valor</th>
                <th scope="col">Creada</th>
                <th scope="col">Actualizada</th>
              </tr>
            </thead>
            <tbody>
              {rows.map((row) => (
                <tr key={row.id}>
                  <td>
                    <Link href={`/orders/${row.id}`} title={row.id}>
                      {row.shortId}
                    </Link>
                  </td>
                  <td>
                    <StatusBadge status={row.status} />
                  </td>
                  <td>{row.amountLabel}</td>
                  <td>{row.createdLabel}</td>
                  <td>{row.updatedLabel}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      {cursor ? (
        <div className="more">
          <button type="button" className="secondary" onClick={() => search(applied, cursor)} disabled={pending}>
            Cargar más
          </button>
        </div>
      ) : null}
    </section>
  );
}

function hasFilters(filters: OrderFilters): boolean {
  return Object.values(filters).some((value) => value !== undefined && value !== "");
}
