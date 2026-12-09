"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useRef, useState, useTransition, type FormEvent } from "react";
import { searchOrdersAction } from "@/features/orders/actions";
import { DEFAULT_PAGE_SIZE, PAGE_SIZES, filtersFromForm, type OrderFilters } from "@/features/orders/filters";
import { LiveStatus } from "@/features/orders/live-status";
import { STATUS_LABELS, formatCount, type OrderRow } from "@/features/orders/row";
import { nextSort, sortRows, type SortKey, type SortState } from "@/features/orders/sort";
import { StatusBadge } from "@/features/orders/status-badge";
import { useOrderStream } from "@/features/orders/use-order-stream";
import { ORDER_STATUSES } from "@/shared/contract";

interface Props {
  initialRows: OrderRow[];
  initialCursor: string | null;
  initialTotal: number;
}

/** Junta ráfagas de avisos (varias órdenes cambian casi a la vez) en una sola lectura. */
const LIVE_DEBOUNCE_MS = 500;

/** Cursor con el que se leyó cada página visitada; la primera no lleva. Su largo es el número de página. */
type Trail = (string | undefined)[];
const FIRST_PAGE: Trail = [undefined];

export function OrdersList({ initialRows, initialCursor, initialTotal }: Props) {
  const router = useRouter();
  const formRef = useRef<HTMLFormElement>(null);
  const [rows, setRows] = useState(initialRows);
  const [cursor, setCursor] = useState(initialCursor);
  const [total, setTotal] = useState(initialTotal);
  const [trail, setTrail] = useState<Trail>(FIRST_PAGE);
  const [pageSize, setPageSize] = useState<number>(DEFAULT_PAGE_SIZE);
  const [applied, setApplied] = useState<OrderFilters>({});
  const [sort, setSort] = useState<SortState | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [pending, startTransition] = useTransition();

  // Cada lectura lleva un número; si llega una más nueva, la anterior se descarta.
  const latestRequest = useRef(0);
  const view = useRef({ applied, trail, pageSize });
  const liveTimer = useRef<ReturnType<typeof setTimeout>>(undefined);

  useEffect(() => {
    view.current = { applied, trail, pageSize };
  });

  const load = useCallback(
    async (filters: OrderFilters, after: string | undefined, limit: number, nextTrail: Trail) => {
      const request = ++latestRequest.current;
      const result = await searchOrdersAction({ filters, cursor: after, limit });
      if (request !== latestRequest.current) {
        return;
      }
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
      setPageSize(limit);
      setTrail(nextTrail);
      setRows(result.rows);
      setCursor(result.nextCursor);
      setTotal(result.total);
    },
    [router],
  );

  function go(filters: OrderFilters, after: string | undefined, limit: number, nextTrail: Trail) {
    startTransition(async () => {
      await load(filters, after, limit, nextTrail);
    });
  }

  // Un aviso del flujo en vivo: se vuelve a leer la página que el operador está viendo, con su mismo
  // cursor. El cursor marca una posición fija, así que las filas no se corren; las órdenes nuevas
  // entran por la primera página, y el total (que viene en la misma lectura) se mantiene al día.
  function onLiveSignal() {
    clearTimeout(liveTimer.current);
    liveTimer.current = setTimeout(() => {
      const current = view.current;
      void load(current.applied, current.trail[current.trail.length - 1], current.pageSize, current.trail);
    }, LIVE_DEBOUNCE_MS);
  }

  const { connected } = useOrderStream({ onOpen: onLiveSignal, onChange: onLiveSignal });

  useEffect(() => () => clearTimeout(liveTimer.current), []);

  function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    go(filtersFromForm(new FormData(event.currentTarget)), undefined, pageSize, FIRST_PAGE);
  }

  function onClear() {
    formRef.current?.reset();
    setSort(null);
    go({}, undefined, pageSize, FIRST_PAGE);
  }

  function onNext() {
    if (cursor) {
      go(applied, cursor, pageSize, [...trail, cursor]);
    }
  }

  function onPrevious() {
    if (trail.length > 1) {
      go(applied, trail[trail.length - 2], pageSize, trail.slice(0, -1));
    }
  }

  function onSort(key: SortKey) {
    setSort((current) => nextSort(current, key));
  }

  const page = trail.length;
  const firstNumber = (page - 1) * pageSize + 1;
  const pages = Math.max(page, Math.ceil(total / pageSize));
  const shown = sortRows(rows, sort);

  return (
    <section className="wide" aria-labelledby="orders-title">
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

      <div className="summary-row">
        <div aria-live="polite" className="muted summary">
          {error ? (
            <span role="alert" className="error">
              {error}
            </span>
          ) : pending ? (
            "Buscando…"
          ) : rows.length === 0 ? (
            total === 0 ? "0 órdenes" : `${formatCount(total)} órdenes · esta página quedó vacía`
          ) : (
            `${formatCount(total)} ${total === 1 ? "orden" : "órdenes"}${hasFilters(applied) ? " con los filtros aplicados" : ""} · filas ${formatCount(firstNumber)} a ${formatCount(firstNumber + rows.length - 1)}${sort ? " · ordenadas solo dentro de esta página" : ""}`
          )}
        </div>
        <LiveStatus connected={connected} />
      </div>

      {rows.length === 0 && !pending ? (
        <p className="card muted">No hay órdenes que coincidan.</p>
      ) : (
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th scope="col" className="num">
                  #
                </th>
                <th scope="col">Orden</th>
                <th scope="col">Placa</th>
                <th scope="col">Vehículo</th>
                <th scope="col">Ciudad</th>
                <SortHeader label="Estado" sortKey="status" sort={sort} onSort={onSort} />
                <th scope="col">Línea de tiempo</th>
                <SortHeader label="Valor" sortKey="amount" sort={sort} onSort={onSort} />
                <SortHeader label="Creada" sortKey="createdAt" sort={sort} onSort={onSort} />
                <SortHeader label="Actualizada" sortKey="updatedAt" sort={sort} onSort={onSort} />
              </tr>
            </thead>
            <tbody>
              {shown.map((row, index) => (
                <tr key={row.id}>
                  <td className="num">{firstNumber + index}</td>
                  <td>
                    <Link href={`/orders/${row.id}`} title={row.id}>
                      {row.shortId}
                    </Link>
                  </td>
                  <td>{row.plateMasked}</td>
                  <td>{row.vehicleLabel}</td>
                  <td>{row.cityCode}</td>
                  <td>
                    <StatusBadge status={row.status} />
                  </td>
                  <td className="state-flow-cell">
                    <ol className="state-flow" aria-label="Línea de tiempo de estados">
                      {row.timeline.map((step, position) => (
                        <li key={`${position}-${step.status}`}>
                          <StatusBadge status={step.status} />
                        </li>
                      ))}
                    </ol>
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

      <nav className="pager" aria-label="Paginación">
        <button type="button" className="secondary" onClick={onPrevious} disabled={pending || page === 1}>
          ← Anterior
        </button>
        <span aria-current="page">
          Página {formatCount(page)} de {formatCount(pages)}
        </span>
        <button type="button" className="secondary" onClick={onNext} disabled={pending || !cursor}>
          Siguiente →
        </button>
        <span className="pager-size">
          <label htmlFor="page-size">Filas por página</label>
          <select
            id="page-size"
            value={pageSize}
            disabled={pending}
            onChange={(event) => go(applied, undefined, Number(event.target.value), FIRST_PAGE)}
          >
            {PAGE_SIZES.map((size) => (
              <option key={size} value={size}>
                {size}
              </option>
            ))}
          </select>
        </span>
      </nav>
    </section>
  );
}

interface SortHeaderProps {
  label: string;
  sortKey: SortKey;
  sort: SortState | null;
  onSort: (key: SortKey) => void;
}

/** Encabezado que se puede pulsar para ordenar; lo dice con texto accesible, no solo con la flecha. */
function SortHeader({ label, sortKey, sort, onSort }: SortHeaderProps) {
  const direction = sort?.key === sortKey ? sort.direction : undefined;
  const ariaSort = direction === "asc" ? "ascending" : direction === "desc" ? "descending" : "none";
  return (
    <th scope="col" aria-sort={ariaSort}>
      <button type="button" className="sort" onClick={() => onSort(sortKey)}>
        {label}
        <span aria-hidden="true">{direction === "asc" ? " ▲" : direction === "desc" ? " ▼" : ""}</span>
      </button>
    </th>
  );
}

function hasFilters(filters: OrderFilters): boolean {
  return Object.values(filters).some((value) => value !== undefined && value !== "");
}
