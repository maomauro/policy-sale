-- 0002_indice_listado_ordenes.sql
-- Soporta GET /orders: la lista va de la más nueva a la más antigua y pagina por cursor
-- sobre (created_at, id).
CREATE INDEX orders_created_at_id_idx ON orders (created_at DESC, id DESC);
