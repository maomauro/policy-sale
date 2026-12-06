-- 0001_modelo_inicial.sql
-- BORRADOR para revisión (6 dic 2026). Fuente: docs/datos/modelo-de-datos.md.
-- La tabla de control schema_migrations la crea el aplicador de migraciones, no este archivo.
-- Cada archivo se aplica dentro de una transacción.
--
-- PROVISIONAL, por definir con el contrato del cotizador (al escribir el simulador, P-11):
--   * orders.vehicle_type: texto libre, sin CHECK.
--   * currency: texto libre, sin CHECK.
--   * precisión de NUMERIC en premium y amount: NUMERIC(14,2) como punto de partida.
--
-- Datos personales (CU-10, solo diseño): las columnas de placa y documento admiten NULL
-- para poder borrarlas sin eliminar la orden transaccional.

CREATE TABLE operators (
    id              uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    username        text        NOT NULL UNIQUE,
    credential_hash text        NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE orders (
    id                 uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    status             text        NOT NULL DEFAULT 'CREATED'
        CHECK (status IN ('CREATED', 'QUOTED', 'PAYMENT_PENDING', 'PAID', 'ISSUING',
                          'ISSUED', 'FAILED', 'REFUND_REQUIRED', 'REFUNDED')),
    plate_encrypted    bytea,
    plate_hash         text,
    plate_masked       text,
    document_encrypted bytea,
    document_hash      text,
    vehicle_year       integer     NOT NULL,
    vehicle_type       text        NOT NULL,
    city_code          text        NOT NULL,
    policy_number      text,
    version            integer     NOT NULL DEFAULT 0 CHECK (version >= 0),
    correlation_id     text        NOT NULL,
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT orders_issued_requires_policy_number
        CHECK (status <> 'ISSUED' OR policy_number IS NOT NULL)
);

CREATE INDEX orders_status_updated_at_idx ON orders (status, updated_at);
CREATE INDEX orders_plate_hash_idx        ON orders (plate_hash);
CREATE INDEX orders_document_hash_idx     ON orders (document_hash);

CREATE TABLE idempotency_keys (
    key          text        PRIMARY KEY,
    request_hash text        NOT NULL,
    order_id     uuid        NOT NULL UNIQUE REFERENCES orders (id),
    created_at   timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE quotes (
    id                uuid          PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id          uuid          NOT NULL REFERENCES orders (id),
    provider_quote_id text          NOT NULL,
    premium           numeric(14,2) NOT NULL,
    currency          text          NOT NULL,
    valid_until       timestamptz   NOT NULL,
    created_at        timestamptz   NOT NULL DEFAULT now()
);

CREATE INDEX quotes_order_id_idx ON quotes (order_id);

CREATE TABLE payments (
    id                  uuid          PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id            uuid          NOT NULL REFERENCES orders (id),
    provider_payment_id text          NOT NULL UNIQUE,
    status              text          NOT NULL DEFAULT 'PENDING'
        CHECK (status IN ('PENDING', 'APPROVED', 'REJECTED')),
    amount              numeric(14,2) NOT NULL,
    currency            text          NOT NULL,
    created_at          timestamptz   NOT NULL DEFAULT now(),
    updated_at          timestamptz   NOT NULL DEFAULT now()
);

CREATE INDEX payments_order_id_idx ON payments (order_id);

CREATE TABLE webhook_events (
    id                  uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id            uuid        NOT NULL REFERENCES orders (id),
    provider_payment_id text        NOT NULL,
    provider_event_id   text        NOT NULL UNIQUE,
    payment_id          uuid        REFERENCES payments (id),
    status              text        NOT NULL
        CHECK (status IN ('APPROVED', 'REJECTED')),   -- Contratos de API §3
    occurred_at         timestamptz NOT NULL,
    received_at         timestamptz NOT NULL DEFAULT now(),
    outcome             text        NOT NULL
        CHECK (outcome IN ('APPLIED', 'PENDING', 'IGNORED'))
);

-- Avisos que esperan a que la orden llegue a PAYMENT_PENDING.
CREATE INDEX webhook_events_pending_idx ON webhook_events (order_id) WHERE outcome = 'PENDING';

CREATE TABLE order_events (
    id                   uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id             uuid        NOT NULL REFERENCES orders (id),
    type                 text        NOT NULL
        CHECK (type IN ('STATE_CHANGE', 'RECONCILIATION_ATTEMPT')),
    from_status          text,
    to_status            text,
    third_party_response jsonb,
    correlation_id       text        NOT NULL,
    created_at           timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX order_events_order_type_created_idx ON order_events (order_id, type, created_at);

CREATE TABLE outbox_messages (
    id              uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id        uuid        NOT NULL REFERENCES orders (id),
    type            text        NOT NULL,
    payload         jsonb       NOT NULL,
    status          text        NOT NULL DEFAULT 'PENDING'
        CHECK (status IN ('PENDING', 'IN_FLIGHT', 'DONE', 'DEAD')),
    attempts        integer     NOT NULL DEFAULT 0,
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    locked_until    timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX outbox_messages_status_next_attempt_idx ON outbox_messages (status, next_attempt_at);

-- Una orden no puede tener dos mensajes activos del mismo tipo.
CREATE UNIQUE INDEX outbox_messages_active_unique_idx
    ON outbox_messages (order_id, type)
    WHERE status IN ('PENDING', 'IN_FLIGHT');

CREATE TABLE dead_letters (
    id        uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    outbox_id uuid        NOT NULL UNIQUE REFERENCES outbox_messages (id),
    reason    text        NOT NULL,
    failed_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE ops_actions (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id    uuid        NOT NULL REFERENCES orders (id),
    operator_id uuid        NOT NULL REFERENCES operators (id),
    action      text        NOT NULL
        CHECK (action IN ('retry-issue', 'mark-reversal')),
    reason      text        NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX ops_actions_order_id_idx ON ops_actions (order_id);

-- Solo diseño (CU-10): se crea para que el modelo coincida con el diagrama.
-- document_hash sin llave foránea, para poder reaplicar el borrado tras restaurar un respaldo.
CREATE TABLE deletion_requests (
    id            uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    document_hash text        NOT NULL,
    received_at   timestamptz NOT NULL DEFAULT now(),
    due_at        timestamptz NOT NULL,
    status        text        NOT NULL DEFAULT 'RECEIVED'
        CHECK (status IN ('RECEIVED', 'EXECUTED', 'REJECTED')),
    executed_at   timestamptz,
    reason        text
);
