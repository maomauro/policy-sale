import Link from "next/link";
import { LiveOrder } from "@/features/orders/live-order";
import { OrderActions } from "@/features/orders/order-actions";
import { ACTION_LABELS, EVENT_TYPE_LABELS, STATUS_LABELS, formatDateTime, formatMoney } from "@/features/orders/row";
import { StatusBadge } from "@/features/orders/status-badge";
import type { OrderDetail, OrderEvent } from "@/shared/contract";

const MAX_JSON_CHARS = 4000;

/** La respuesta del tercero se muestra como texto (React la escapa); se recorta si es enorme. */
function prettyJson(value: unknown): string {
  const text = JSON.stringify(value, null, 2) ?? "";
  return text.length > MAX_JSON_CHARS ? `${text.slice(0, MAX_JSON_CHARS)}\n… (recortado)` : text;
}

function transition(event: OrderEvent): string {
  const from = event.fromStatus ? STATUS_LABELS[event.fromStatus] : "—";
  const to = event.toStatus ? STATUS_LABELS[event.toStatus] : "—";
  return event.fromStatus === event.toStatus ? to : `${from} → ${to}`;
}

export function OrderDetailView({ order, operator }: { order: OrderDetail; operator: string }) {
  const hasResponse = (event: OrderEvent) => event.thirdPartyResponse !== null && event.thirdPartyResponse !== undefined;

  return (
    <article aria-labelledby="order-title">
      <p className="topline">
        <Link href="/orders" className="button-link secondary">← Volver a las órdenes</Link>
        <LiveOrder orderId={order.id} />
      </p>
      <h1 id="order-title">
        Orden <span className="mono">{order.id}</span>
      </h1>

      <section className="card" aria-labelledby="summary-title">
        <h2 id="summary-title">Resumen</h2>
        <dl className="facts">
          <dt>Estado</dt>
          <dd>
            <StatusBadge status={order.status} />
          </dd>
          <dt>Valor</dt>
          <dd>{formatMoney(order.amount, order.currency)}</dd>
          <dt>Placa</dt>
          <dd className="mono">{order.plateMasked}</dd>
          <dt>Año del vehículo</dt>
          <dd>{order.vehicleYear}</dd>
          <dt>Tipo de vehículo</dt>
          <dd>{order.vehicleType}</dd>
          <dt>Ciudad</dt>
          <dd>{order.cityCode}</dd>
          <dt>Póliza</dt>
          <dd className="mono">{order.policyNumber ?? "—"}</dd>
          <dt>Creada</dt>
          <dd>{formatDateTime(order.createdAt)}</dd>
          <dt>Actualizada</dt>
          <dd>{formatDateTime(order.updatedAt)}</dd>
          <dt>Correlation-id</dt>
          <dd className="mono">{order.correlationId}</dd>
        </dl>
      </section>

      <section className="card" aria-labelledby="timeline-title">
        <h2 id="timeline-title">Línea de tiempo</h2>
        {order.events.length === 0 ? (
          <p className="muted">Todavía no hay eventos.</p>
        ) : (
          <ol className="timeline">
            {order.events.map((event, index) => (
              <li key={`${event.createdAt}-${index}`}>
                <div className="when">{formatDateTime(event.createdAt)}</div>
                <div>
                  <strong>{EVENT_TYPE_LABELS[event.type] ?? event.type}</strong>: {transition(event)}
                  <div className="muted small">
                    correlation-id <span className="mono">{event.correlationId}</span>
                  </div>
                  {hasResponse(event) ? (
                    <details>
                      <summary>Respuesta del tercero</summary>
                      <pre>{prettyJson(event.thirdPartyResponse)}</pre>
                    </details>
                  ) : null}
                </div>
              </li>
            ))}
          </ol>
        )}
      </section>

      <section className="card" aria-labelledby="actions-title">
        <h2 id="actions-title">Acciones del operador</h2>
        <OrderActions orderId={order.id} shortId={order.id.slice(0, 8)} status={order.status} operator={operator} />
        <h3>Historial</h3>
        {order.actions.length === 0 ? (
          <p className="muted">Ningún operador ha actuado sobre esta orden.</p>
        ) : (
          <div className="table-wrap">
            <table>
              <thead>
                <tr>
                  <th scope="col">Cuándo</th>
                  <th scope="col">Operador</th>
                  <th scope="col">Acción</th>
                  <th scope="col">Motivo</th>
                </tr>
              </thead>
              <tbody>
                {order.actions.map((entry, index) => (
                  <tr key={`${entry.createdAt}-${index}`}>
                    <td>{formatDateTime(entry.createdAt)}</td>
                    <td>{entry.operator}</td>
                    <td>{ACTION_LABELS[entry.action]}</td>
                    <td>{entry.reason}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>
    </article>
  );
}
