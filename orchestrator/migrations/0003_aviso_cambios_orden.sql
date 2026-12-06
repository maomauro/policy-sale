-- Avisa a la consola de cada cambio de estado de una orden (ADR-0010, SSE).
--
-- El aviso sale desde la base, en la misma transacción que cambia la orden: PostgreSQL lo
-- entrega solo si la transacción se confirma y nunca si se revierte. Así cubre todos los
-- caminos que cambian una orden (creación, webhook, emisión, reconciliación, acciones del
-- operador) en un solo punto, sin tocar el código de cada uno.
--
-- El mensaje no lleva datos personales: solo el id, el estado y la fecha.
CREATE FUNCTION notify_order_change() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    PERFORM pg_notify('order_changes', json_build_object(
        'orderId',   NEW.id,
        'status',    NEW.status,
        'updatedAt', NEW.updated_at
    )::text);
    RETURN NULL;
END;
$$;

CREATE TRIGGER orders_notify_insert
    AFTER INSERT ON orders
    FOR EACH ROW EXECUTE FUNCTION notify_order_change();

CREATE TRIGGER orders_notify_status_change
    AFTER UPDATE OF status ON orders
    FOR EACH ROW WHEN (OLD.status IS DISTINCT FROM NEW.status)
    EXECUTE FUNCTION notify_order_change();
