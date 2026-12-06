package postgres

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/maomauro/policy-sale/orchestrator/internal/orders/application"
	"github.com/maomauro/policy-sale/orchestrator/internal/orders/domain"
	paymentsapp "github.com/maomauro/policy-sale/orchestrator/internal/payments/application"
)

func quotedOrder(t *testing.T, repo *Repository, key string) domain.Order {
	t.Helper()
	order, _, err := repo.CreateWithKey(context.Background(), sampleOrder(), key, "hash-"+key)
	if err != nil {
		t.Fatal(err)
	}
	return advance(t, repo, order, application.Change{To: domain.StatusQuoted,
		Quote: &application.QuoteRecord{ProviderQuoteID: "q-" + key, Premium: "1200000.00", Currency: "COP",
			ValidUntil: time.Now().Add(24 * time.Hour)}})
}

func paymentPendingOrder(t *testing.T, repo *Repository, key, paymentID string) domain.Order {
	t.Helper()
	return advance(t, repo, quotedOrder(t, repo, key), application.Change{To: domain.StatusPaymentPending,
		Payment: &application.PaymentRecord{ProviderPaymentID: paymentID, Amount: "1200000.00", Currency: "COP"}})
}

// applyPending aplica los avisos pendientes y devuelve solo la orden.
func applyPending(ctx context.Context, repo *Repository, id string) (domain.Order, error) {
	res, err := repo.ApplyPendingPaymentEvents(ctx, id, "corr-wh")
	return res.Order, err
}

func paymentStatus(t *testing.T, pool *pgxpool.Pool, providerPaymentID string) string {
	t.Helper()
	var status string
	if err := pool.QueryRow(context.Background(),
		`SELECT status FROM payments WHERE provider_payment_id = $1`, providerPaymentID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	return status
}

func event(orderID, eventID, paymentID, status string) paymentsapp.Event {
	return paymentsapp.Event{EventID: eventID, PaymentID: paymentID, OrderID: orderID, Status: status, OccurredAt: time.Now()}
}

func register(t *testing.T, repo *Repository, ev paymentsapp.Event) paymentsapp.EventResult {
	t.Helper()
	got, err := repo.RegisterPaymentEvent(context.Background(), ev, "corr-wh")
	if err != nil {
		t.Fatalf("RegisterPaymentEvent(%s): %v", ev.EventID, err)
	}
	return got
}

func statusOf(t *testing.T, repo *Repository, id string) domain.Status {
	t.Helper()
	order, err := repo.Get(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return order.Status
}

func outboxCount(t *testing.T, pool *pgxpool.Pool, orderID string) int {
	t.Helper()
	return count(t, pool, `SELECT count(*) FROM outbox_messages WHERE order_id = $1 AND type = 'ISSUE_POLICY'`, orderID)
}

func outcomeOf(t *testing.T, pool *pgxpool.Pool, eventID string) string {
	t.Helper()
	var outcome string
	if err := pool.QueryRow(context.Background(),
		`SELECT outcome FROM webhook_events WHERE provider_event_id = $1`, eventID).Scan(&outcome); err != nil {
		t.Fatal(err)
	}
	return outcome
}

func TestRC17_UnPagoAprobadoPasaLaOrdenAPaidYEncolaLaEmision(t *testing.T) {
	repo, pool, _ := newTestRepo(t)
	order := paymentPendingOrder(t, repo, "k1", "pay-1")

	if got := register(t, repo, event(order.ID, "evt-1", "pay-1", "APPROVED")); got != paymentsapp.EventApplied {
		t.Fatalf("resultado = %s", got)
	}
	if s := statusOf(t, repo, order.ID); s != domain.StatusPaid {
		t.Fatalf("estado = %s", s)
	}
	if n := outboxCount(t, pool, order.ID); n != 1 {
		t.Fatalf("mensajes de emisión = %d", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM webhook_events WHERE provider_event_id = 'evt-1'
		AND outcome = 'APPLIED' AND payment_id IS NOT NULL AND order_id = $1`, order.ID); n != 1 {
		t.Fatalf("aviso registrado = %d", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM order_events WHERE order_id = $1 AND type = 'STATE_CHANGE'
		AND from_status = 'PAYMENT_PENDING' AND to_status = 'PAID' AND correlation_id = 'corr-wh'
		AND third_party_response->>'eventId' = 'evt-1'`, order.ID); n != 1 {
		t.Fatalf("evento de estado = %d", n)
	}
}

func TestRC17_UnPagoRechazadoPasaLaOrdenAFailedSinEmision(t *testing.T) {
	repo, pool, _ := newTestRepo(t)
	order := paymentPendingOrder(t, repo, "k1", "pay-1")

	if got := register(t, repo, event(order.ID, "evt-1", "pay-1", "REJECTED")); got != paymentsapp.EventApplied {
		t.Fatalf("resultado = %s", got)
	}
	if s := statusOf(t, repo, order.ID); s != domain.StatusFailed || outboxCount(t, pool, order.ID) != 0 {
		t.Fatalf("estado = %s, emisiones = %d", s, outboxCount(t, pool, order.ID))
	}
}

func TestRC02_UnAvisoDuplicadoNoCambiaNada(t *testing.T) {
	repo, pool, _ := newTestRepo(t)
	order := paymentPendingOrder(t, repo, "k1", "pay-1")
	ev := event(order.ID, "evt-1", "pay-1", "APPROVED")
	register(t, repo, ev)
	paid, _ := repo.Get(context.Background(), order.ID)

	if got := register(t, repo, ev); got != paymentsapp.EventDuplicate {
		t.Fatalf("resultado = %s", got)
	}
	again, _ := repo.Get(context.Background(), order.ID)
	if again.Version != paid.Version || again.Status != domain.StatusPaid || outboxCount(t, pool, order.ID) != 1 {
		t.Fatalf("la orden cambió: %+v, emisiones = %d", again, outboxCount(t, pool, order.ID))
	}
	if n := count(t, pool, `SELECT count(*) FROM webhook_events WHERE order_id = $1`, order.ID); n != 1 {
		t.Fatalf("avisos registrados = %d", n)
	}
}

func TestRC02_AvisosDuplicadosSimultaneosAplicanUnoSolo(t *testing.T) {
	repo, pool, _ := newTestRepo(t)
	order := paymentPendingOrder(t, repo, "k1", "pay-1")
	ev := event(order.ID, "evt-1", "pay-1", "APPROVED")

	const n = 8
	results := make(chan paymentsapp.EventResult, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, err := repo.RegisterPaymentEvent(context.Background(), ev, "corr-wh")
			if err != nil {
				t.Error(err)
				return
			}
			results <- got
		}()
	}
	wg.Wait()
	close(results)

	counts := map[paymentsapp.EventResult]int{}
	for r := range results {
		counts[r]++
	}
	if counts[paymentsapp.EventApplied] != 1 || counts[paymentsapp.EventDuplicate] != n-1 {
		t.Fatalf("resultados = %v", counts)
	}
	if outboxCount(t, pool, order.ID) != 1 || statusOf(t, repo, order.ID) != domain.StatusPaid {
		t.Fatalf("emisiones = %d, estado = %s", outboxCount(t, pool, order.ID), statusOf(t, repo, order.ID))
	}
}

func TestRC14_OtroAvisoDelMismoPagoSobreUnaOrdenPagadaSoloSeRegistra(t *testing.T) {
	repo, pool, _ := newTestRepo(t)
	order := paymentPendingOrder(t, repo, "k1", "pay-1")
	register(t, repo, event(order.ID, "evt-1", "pay-1", "APPROVED"))
	paid, _ := repo.Get(context.Background(), order.ID)

	// Otro eventId con el mismo estado sobre el mismo pago: no repite efectos.
	if got := register(t, repo, event(order.ID, "evt-2", "pay-1", "APPROVED")); got != paymentsapp.EventIgnored {
		t.Fatalf("resultado = %s", got)
	}
	// Un rechazo tardío tampoco mueve una orden ya pagada.
	if got := register(t, repo, event(order.ID, "evt-3", "pay-1", "REJECTED")); got != paymentsapp.EventIgnored {
		t.Fatalf("resultado = %s", got)
	}
	again, _ := repo.Get(context.Background(), order.ID)
	if again.Version != paid.Version || again.Status != domain.StatusPaid || outboxCount(t, pool, order.ID) != 1 {
		t.Fatalf("la orden cambió: %+v", again)
	}
	if outcomeOf(t, pool, "evt-2") != "IGNORED" || outcomeOf(t, pool, "evt-3") != "IGNORED" {
		t.Fatal("los avisos ignorados deben quedar registrados como IGNORED")
	}
}

func TestRC14_UnAvisoSobreUnaOrdenEmitidaNoCambiaNada(t *testing.T) {
	repo, _, _ := newTestRepo(t)
	order := paymentPendingOrder(t, repo, "k1", "pay-1")
	issued := advance(t, repo, order,
		application.Change{To: domain.StatusPaid}, application.Change{To: domain.StatusIssuing},
		application.Change{To: domain.StatusIssued, PolicyNumber: "POL-1"})

	if got := register(t, repo, event(order.ID, "evt-1", "pay-1", "APPROVED")); got != paymentsapp.EventIgnored {
		t.Fatalf("resultado = %s", got)
	}
	after, _ := repo.Get(context.Background(), order.ID)
	if after.Status != domain.StatusIssued || after.Version != issued.Version {
		t.Fatalf("la orden cambió: %+v", after)
	}
}

func TestRC14_UnPagoAprobadoSobreUnaOrdenFailedPideDevolucion(t *testing.T) {
	repo, pool, _ := newTestRepo(t)
	order := quotedOrder(t, repo, "k1")
	advance(t, repo, order, application.Change{To: domain.StatusFailed})

	if got := register(t, repo, event(order.ID, "evt-1", "pay-1", "APPROVED")); got != paymentsapp.EventApplied {
		t.Fatalf("resultado = %s", got)
	}
	if s := statusOf(t, repo, order.ID); s != domain.StatusRefundRequired || outboxCount(t, pool, order.ID) != 0 {
		t.Fatalf("estado = %s, emisiones = %d", s, outboxCount(t, pool, order.ID))
	}
}

func TestRC14_UnPagoRechazadoSobreUnaOrdenFailedNoCambiaNada(t *testing.T) {
	repo, _, _ := newTestRepo(t)
	order := quotedOrder(t, repo, "k1")
	advance(t, repo, order, application.Change{To: domain.StatusFailed})

	if got := register(t, repo, event(order.ID, "evt-1", "pay-1", "REJECTED")); got != paymentsapp.EventIgnored {
		t.Fatalf("resultado = %s", got)
	}
	if s := statusOf(t, repo, order.ID); s != domain.StatusFailed {
		t.Fatalf("estado = %s", s)
	}
}

func TestRC03_UnAvisoAdelantadoQuedaPendienteYSeAplicaAlLlegarAPaymentPending(t *testing.T) {
	repo, pool, _ := newTestRepo(t)
	ctx := context.Background()
	quoted := quotedOrder(t, repo, "k1")

	// La pasarela avisa antes de que el orquestador guarde el pago.
	if got := register(t, repo, event(quoted.ID, "evt-1", "pay-1", "APPROVED")); got != paymentsapp.EventPending {
		t.Fatalf("resultado = %s", got)
	}
	if s := statusOf(t, repo, quoted.ID); s != domain.StatusQuoted || outcomeOf(t, pool, "evt-1") != "PENDING" {
		t.Fatalf("estado = %s, aviso = %s", s, outcomeOf(t, pool, "evt-1"))
	}
	if n := count(t, pool, `SELECT count(*) FROM webhook_events WHERE provider_event_id = 'evt-1' AND payment_id IS NULL`); n != 1 {
		t.Fatalf("el aviso pendiente aún no tiene pago, avisos sin pago = %d", n)
	}

	// Mientras la orden siga en QUOTED, aplicar los pendientes no hace nada.
	if got, err := applyPending(ctx, repo, quoted.ID); err != nil || got.Status != domain.StatusQuoted {
		t.Fatalf("orden = %+v, err = %v", got, err)
	}

	pending := advance(t, repo, quoted, application.Change{To: domain.StatusPaymentPending,
		Payment: &application.PaymentRecord{ProviderPaymentID: "pay-1", Amount: "1200000.00", Currency: "COP"}})
	got, err := applyPending(ctx, repo, pending.ID)
	if err != nil || got.Status != domain.StatusPaid {
		t.Fatalf("orden = %+v, err = %v", got, err)
	}
	if outcomeOf(t, pool, "evt-1") != "APPLIED" || outboxCount(t, pool, quoted.ID) != 1 {
		t.Fatalf("aviso = %s, emisiones = %d", outcomeOf(t, pool, "evt-1"), outboxCount(t, pool, quoted.ID))
	}
	if n := count(t, pool, `SELECT count(*) FROM webhook_events WHERE provider_event_id = 'evt-1' AND payment_id IS NOT NULL`); n != 1 {
		t.Fatal("al aplicarse, el aviso queda ligado a su pago")
	}

	// Aplicarlos otra vez no repite nada.
	again, err := applyPending(ctx, repo, pending.ID)
	if err != nil || again.Version != got.Version || outboxCount(t, pool, quoted.ID) != 1 {
		t.Fatalf("orden = %+v, err = %v, emisiones = %d", again, err, outboxCount(t, pool, quoted.ID))
	}
}

func TestRC03_VariosAvisosAdelantadosSiElPrimeroApruebaElRechazoPosteriorSeIgnora(t *testing.T) {
	repo, pool, _ := newTestRepo(t)
	ctx := context.Background()
	quoted := quotedOrder(t, repo, "k1")
	register(t, repo, event(quoted.ID, "evt-1", "pay-1", "APPROVED"))
	register(t, repo, event(quoted.ID, "evt-2", "pay-1", "REJECTED"))

	pending := advance(t, repo, quoted, application.Change{To: domain.StatusPaymentPending,
		Payment: &application.PaymentRecord{ProviderPaymentID: "pay-1", Amount: "1200000.00", Currency: "COP"}})
	got, err := applyPending(ctx, repo, pending.ID)
	if err != nil || got.Status != domain.StatusPaid {
		t.Fatalf("orden = %+v, err = %v", got, err)
	}
	if outcomeOf(t, pool, "evt-1") != "APPLIED" || outcomeOf(t, pool, "evt-2") != "IGNORED" || outboxCount(t, pool, quoted.ID) != 1 {
		t.Fatalf("avisos = %s y %s, emisiones = %d", outcomeOf(t, pool, "evt-1"), outcomeOf(t, pool, "evt-2"), outboxCount(t, pool, quoted.ID))
	}
}

func TestRC03_ApplyPendingConUnPagoPendienteSinAvisosNoCambiaLaOrden(t *testing.T) {
	repo, _, _ := newTestRepo(t)
	order := paymentPendingOrder(t, repo, "k1", "pay-1")
	got, err := applyPending(context.Background(), repo, order.ID)
	if err != nil || got.Status != domain.StatusPaymentPending || got.Version != order.Version {
		t.Fatalf("orden = %+v, err = %v", got, err)
	}
}

func TestApplyPendingPaymentEvents_OrdenInexistente(t *testing.T) {
	repo, _, _ := newTestRepo(t)
	_, err := repo.ApplyPendingPaymentEvents(context.Background(), "00000000-0000-0000-0000-000000000000", "corr")
	if !errors.Is(err, application.ErrNotFound) {
		t.Fatalf("se esperaba ErrNotFound, llegó %v", err)
	}
}

func TestRC17_UnOrderIdInexistenteNoGuardaNadaYNoFalla(t *testing.T) {
	repo, pool, _ := newTestRepo(t)
	for _, id := range []string{"00000000-0000-0000-0000-000000000000", "no-es-un-uuid"} {
		if got := register(t, repo, event(id, "evt-"+id[:4], "pay-1", "APPROVED")); got != paymentsapp.EventUnknownOrder {
			t.Fatalf("%s: resultado = %s", id, got)
		}
	}
	if n := count(t, pool, `SELECT count(*) FROM webhook_events`); n != 0 {
		t.Fatalf("avisos registrados = %d", n)
	}
}

func TestRC03_RC14_VariosAvisosAdelantadosUnAprobadoPosteriorAUnRechazoPideDevolucion(t *testing.T) {
	repo, pool, _ := newTestRepo(t)
	quoted := quotedOrder(t, repo, "k1")
	register(t, repo, event(quoted.ID, "evt-1", "pay-1", "REJECTED"))
	register(t, repo, event(quoted.ID, "evt-2", "pay-1", "APPROVED"))

	pending := advance(t, repo, quoted, application.Change{To: domain.StatusPaymentPending,
		Payment: &application.PaymentRecord{ProviderPaymentID: "pay-1", Amount: "1200000.00", Currency: "COP"}})
	got, err := applyPending(context.Background(), repo, pending.ID)
	// El primero decide la orden (FAILED); como después hubo un cobro, hay que devolverlo.
	if err != nil || got.Status != domain.StatusRefundRequired {
		t.Fatalf("orden = %+v, err = %v", got, err)
	}
	if outcomeOf(t, pool, "evt-1") != "APPLIED" || outcomeOf(t, pool, "evt-2") != "APPLIED" || outboxCount(t, pool, quoted.ID) != 0 {
		t.Fatalf("avisos = %s y %s, emisiones = %d", outcomeOf(t, pool, "evt-1"), outcomeOf(t, pool, "evt-2"), outboxCount(t, pool, quoted.ID))
	}
	if s := paymentStatus(t, pool, "pay-1"); s != "APPROVED" {
		t.Fatalf("el pago quedó %s", s)
	}
}

func TestRC14_UnPagoAprobadoAdelantadoNoSePierdeSiLaOrdenFalla(t *testing.T) {
	repo, pool, _ := newTestRepo(t)
	quoted := quotedOrder(t, repo, "k1")
	if got := register(t, repo, event(quoted.ID, "evt-1", "pay-1", "APPROVED")); got != paymentsapp.EventPending {
		t.Fatalf("resultado = %s", got)
	}
	// La cotización vence (o la pasarela falla) antes de que la orden llegue a PAYMENT_PENDING.
	failed := advance(t, repo, quoted, application.Change{To: domain.StatusFailed})

	got, err := applyPending(context.Background(), repo, failed.ID)
	if err != nil || got.Status != domain.StatusRefundRequired {
		t.Fatalf("orden = %+v, err = %v", got, err)
	}
	if outcomeOf(t, pool, "evt-1") != "APPLIED" || outboxCount(t, pool, quoted.ID) != 0 {
		t.Fatalf("aviso = %s, emisiones = %d", outcomeOf(t, pool, "evt-1"), outboxCount(t, pool, quoted.ID))
	}
}

func TestRC14_UnPagoRechazadoAdelantadoSobreUnaOrdenFailedNoCambiaNada(t *testing.T) {
	repo, pool, _ := newTestRepo(t)
	quoted := quotedOrder(t, repo, "k1")
	register(t, repo, event(quoted.ID, "evt-1", "pay-1", "REJECTED"))
	failed := advance(t, repo, quoted, application.Change{To: domain.StatusFailed})

	got, err := applyPending(context.Background(), repo, failed.ID)
	if err != nil || got.Status != domain.StatusFailed || got.Version != failed.Version {
		t.Fatalf("orden = %+v, err = %v", got, err)
	}
	if outcomeOf(t, pool, "evt-1") != "IGNORED" {
		t.Fatalf("aviso = %s", outcomeOf(t, pool, "evt-1"))
	}
}

func TestRC17_ElAvisoQueCambiaLaOrdenTambienCambiaElEstadoDelPago(t *testing.T) {
	repo, pool, _ := newTestRepo(t)
	approved := paymentPendingOrder(t, repo, "k1", "pay-1")
	rejected := paymentPendingOrder(t, repo, "k2", "pay-2")
	if s := paymentStatus(t, pool, "pay-1"); s != "PENDING" {
		t.Fatalf("el pago nace %s", s)
	}

	register(t, repo, event(approved.ID, "evt-1", "pay-1", "APPROVED"))
	register(t, repo, event(rejected.ID, "evt-2", "pay-2", "REJECTED"))
	if a, r := paymentStatus(t, pool, "pay-1"), paymentStatus(t, pool, "pay-2"); a != "APPROVED" || r != "REJECTED" {
		t.Fatalf("pagos = %s y %s", a, r)
	}

	// Un aviso que se ignora no toca el pago.
	register(t, repo, event(approved.ID, "evt-3", "pay-1", "REJECTED"))
	if a := paymentStatus(t, pool, "pay-1"); a != "APPROVED" {
		t.Fatalf("el pago cambió a %s", a)
	}
	if n := count(t, pool, `SELECT count(*) FROM payments WHERE provider_payment_id = 'pay-1' AND updated_at > created_at`); n != 1 {
		t.Fatal("updated_at debe avanzar al cambiar el estado del pago")
	}
}

func TestRC17_ElAvisoAdelantadoAplicadoTambienCambiaElEstadoDelPago(t *testing.T) {
	repo, pool, _ := newTestRepo(t)
	quoted := quotedOrder(t, repo, "k1")
	register(t, repo, event(quoted.ID, "evt-1", "pay-1", "APPROVED"))
	pending := advance(t, repo, quoted, application.Change{To: domain.StatusPaymentPending,
		Payment: &application.PaymentRecord{ProviderPaymentID: "pay-1", Amount: "1200000.00", Currency: "COP"}})
	if _, err := applyPending(context.Background(), repo, pending.ID); err != nil {
		t.Fatal(err)
	}
	if s := paymentStatus(t, pool, "pay-1"); s != "APPROVED" {
		t.Fatalf("el pago quedó %s", s)
	}
}

func TestRC17_UnAvisoConOtroPaymentIdSeRegistraSinCambiarLaOrden(t *testing.T) {
	repo, pool, _ := newTestRepo(t)
	order := paymentPendingOrder(t, repo, "k1", "pay-1")

	if got := register(t, repo, event(order.ID, "evt-1", "pay-OTRO", "APPROVED")); got != paymentsapp.EventPaymentMismatch {
		t.Fatalf("resultado = %s", got)
	}
	after, _ := repo.Get(context.Background(), order.ID)
	if after.Status != domain.StatusPaymentPending || after.Version != order.Version || outboxCount(t, pool, order.ID) != 0 {
		t.Fatalf("la orden cambió: %+v", after)
	}
	if outcomeOf(t, pool, "evt-1") != "IGNORED" || paymentStatus(t, pool, "pay-1") != "PENDING" {
		t.Fatalf("aviso = %s, pago = %s", outcomeOf(t, pool, "evt-1"), paymentStatus(t, pool, "pay-1"))
	}
	// El aviso correcto sí aplica después.
	if got := register(t, repo, event(order.ID, "evt-2", "pay-1", "APPROVED")); got != paymentsapp.EventApplied {
		t.Fatalf("resultado = %s", got)
	}
}

func TestRC17_UnAvisoAdelantadoDeOtroPagoSeDescartaAlGuardarElPago(t *testing.T) {
	repo, pool, _ := newTestRepo(t)
	quoted := quotedOrder(t, repo, "k1")
	register(t, repo, event(quoted.ID, "evt-1", "pay-OTRO", "APPROVED"))
	pending := advance(t, repo, quoted, application.Change{To: domain.StatusPaymentPending,
		Payment: &application.PaymentRecord{ProviderPaymentID: "pay-1", Amount: "1200000.00", Currency: "COP"}})

	res, err := repo.ApplyPendingPaymentEvents(context.Background(), pending.ID, "corr-wh")
	if err != nil || res.Order.Status != domain.StatusPaymentPending || len(res.Mismatched) != 1 || res.Mismatched[0] != "evt-1" {
		t.Fatalf("resultado = %+v, err = %v", res, err)
	}
	if outcomeOf(t, pool, "evt-1") != "IGNORED" || outboxCount(t, pool, quoted.ID) != 0 {
		t.Fatalf("aviso = %s, emisiones = %d", outcomeOf(t, pool, "evt-1"), outboxCount(t, pool, quoted.ID))
	}
}
