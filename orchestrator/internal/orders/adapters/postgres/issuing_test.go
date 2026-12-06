package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	issuingapp "github.com/maomauro/policy-sale/orchestrator/internal/issuing/application"
	"github.com/maomauro/policy-sale/orchestrator/internal/orders/application"
	"github.com/maomauro/policy-sale/orchestrator/internal/orders/domain"
	"github.com/maomauro/policy-sale/orchestrator/internal/platform/outbox/outboxpg"
)

// paidOrder deja una orden en PAID con su mensaje ISSUE_POLICY, como la deja el webhook.
func paidOrder(t *testing.T, repo *Repository, key string) domain.Order {
	t.Helper()
	order := paymentPendingOrder(t, repo, key, "pay-"+key)
	register(t, repo, event(order.ID, "evt-"+key, "pay-"+key, "APPROVED"))
	if s := statusOf(t, repo, order.ID); s != domain.StatusPaid {
		t.Fatalf("la orden debía quedar en PAID y está en %s", s)
	}
	return order
}

// claim reclama el mensaje de emisión de la orden, como lo hace el relay.
func claim(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	msgs, err := outboxpg.New(pool).Claim(context.Background(), time.Now().UTC().Add(time.Minute), 30*time.Second, 10)
	if err != nil || len(msgs) != 1 {
		t.Fatalf("se esperaba reclamar 1 mensaje: n=%d err=%v", len(msgs), err)
	}
	return msgs[0].ID
}

func messageStatus(t *testing.T, pool *pgxpool.Pool, orderID string) string {
	t.Helper()
	var status string
	if err := pool.QueryRow(context.Background(),
		`SELECT status FROM outbox_messages WHERE order_id = $1 AND type = 'ISSUE_POLICY'`, orderID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	return status
}

func policyOf(t *testing.T, pool *pgxpool.Pool, orderID string) string {
	t.Helper()
	var policy *string
	if err := pool.QueryRow(context.Background(), `SELECT policy_number FROM orders WHERE id = $1`, orderID).Scan(&policy); err != nil {
		t.Fatal(err)
	}
	if policy == nil {
		return ""
	}
	return *policy
}

func TestRC05_PrepareIssue_UnaOrdenPagadaPasaAIssuingYSeEntregaConSusDatosDescifrados(t *testing.T) {
	repo, pool, _ := newTestRepo(t)
	order := paidOrder(t, repo, "k1")

	got, err := repo.PrepareIssue(context.Background(), order.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := issuingapp.Request{
		ExternalRef: order.ID, Plate: "ABC123", Document: "1020304050",
		VehicleYear: 2020, VehicleType: "CAR", CityCode: "11001",
		Premium: "1200000.00", Currency: "COP", CorrelationID: "corr-1",
	}
	if got.Action != issuingapp.ActionIssue || got.Request != want {
		t.Fatalf("se esperaba emitir con %+v y llegó %+v", want, got)
	}
	if s := statusOf(t, repo, order.ID); s != domain.StatusIssuing {
		t.Fatalf("estado = %s", s)
	}
	if n := count(t, pool, `SELECT count(*) FROM order_events WHERE order_id = $1 AND type = 'STATE_CHANGE'
		AND from_status = 'PAID' AND to_status = 'ISSUING' AND correlation_id = 'corr-1'`, order.ID); n != 1 {
		t.Fatalf("eventos PAID -> ISSUING = %d", n)
	}
}

func TestRC05_PrepareIssue_RepetirloConLaOrdenEnIssuingNoAgregaEventos(t *testing.T) {
	repo, pool, _ := newTestRepo(t)
	order := paidOrder(t, repo, "k1")

	for i := 0; i < 3; i++ {
		got, err := repo.PrepareIssue(context.Background(), order.ID)
		if err != nil || got.Action != issuingapp.ActionIssue || got.Request.Plate != "ABC123" {
			t.Fatalf("llamada %d: %+v err=%v", i+1, got, err)
		}
	}
	if n := count(t, pool, `SELECT count(*) FROM order_events WHERE order_id = $1 AND to_status = 'ISSUING'`, order.ID); n != 1 {
		t.Fatalf("la orden pasa a ISSUING una sola vez, hay %d eventos", n)
	}
}

func TestPrepareIssue_UnaOrdenYaEmitidaNoSeVuelveAEmitir(t *testing.T) {
	repo, pool, _ := newTestRepo(t)
	order := paidOrder(t, repo, "k1")
	if _, err := repo.PrepareIssue(context.Background(), order.ID); err != nil {
		t.Fatal(err)
	}
	if err := repo.CompleteIssue(context.Background(), issuingapp.Completion{OrderID: order.ID, PolicyNumber: "POL-7", MessageID: claim(t, pool)}); err != nil {
		t.Fatal(err)
	}

	got, err := repo.PrepareIssue(context.Background(), order.ID)
	if err != nil || got.Action != issuingapp.ActionAlreadyIssued || got.PolicyNumber != "POL-7" {
		t.Fatalf("%+v err=%v", got, err)
	}
}

func TestPrepareIssue_UnaOrdenQueNoSePuedeEmitirSeSaltaConSuMotivo(t *testing.T) {
	repo, _, _ := newTestRepo(t)
	ctx := context.Background()

	failed := quotedOrder(t, repo, "k-failed")
	if _, err := repo.Transition(ctx, failed, application.Change{To: domain.StatusFailed, CorrelationID: "corr-1"}); err != nil {
		t.Fatal(err)
	}
	got, err := repo.PrepareIssue(ctx, failed.ID)
	if err != nil || got.Action != issuingapp.ActionSkip || got.Reason == "" {
		t.Fatalf("una orden FAILED no se emite: %+v err=%v", got, err)
	}
}

func TestRC07_PrepareIssue_UnaOrdenPagadaSinDatosPersonalesPideLaDevolucion(t *testing.T) {
	repo, pool, _ := newTestRepo(t)
	ctx := context.Background()
	erased := paidOrder(t, repo, "k-erased")
	msgID := claim(t, pool)
	if _, err := pool.Exec(ctx, `UPDATE orders SET plate_encrypted = NULL, document_encrypted = NULL WHERE id = $1`, erased.ID); err != nil {
		t.Fatal(err)
	}
	got, err := repo.PrepareIssue(ctx, erased.ID)
	if err != nil || got.Action != issuingapp.ActionUnprocessable || got.Reason == "" {
		t.Fatalf("sin placa ni documento (habeas data) no se puede emitir ni reintentar: %+v err=%v", got, err)
	}
	if s := statusOf(t, repo, erased.ID); s != domain.StatusIssuing {
		t.Fatalf("la orden pasa a ISSUING para poder pedir la devolución: %s", s)
	}
	if err := repo.BuryIssue(ctx, issuingapp.Burial{MessageID: msgID, Attempts: 1, OrderID: erased.ID, Reason: got.Reason}); err != nil {
		t.Fatal(err)
	}
	if s := statusOf(t, repo, erased.ID); s != domain.StatusRefundRequired || messageStatus(t, pool, erased.ID) != "DEAD" {
		t.Fatalf("orden=%s mensaje=%s", s, messageStatus(t, pool, erased.ID))
	}
}

func TestRC05_CompleteIssue_LaOrdenPasaAIssuedConSuPolizaYElMensajeAFinalizado(t *testing.T) {
	repo, pool, _ := newTestRepo(t)
	order := paidOrder(t, repo, "k1")
	msgID := claim(t, pool)
	if _, err := repo.PrepareIssue(context.Background(), order.ID); err != nil {
		t.Fatal(err)
	}

	c := issuingapp.Completion{MessageID: msgID, OrderID: order.ID, PolicyNumber: "POL-1",
		Response: []byte(`{"result":"ISSUED","policyNumber":"POL-1"}`)}
	if err := repo.CompleteIssue(context.Background(), c); err != nil {
		t.Fatal(err)
	}

	if s := statusOf(t, repo, order.ID); s != domain.StatusIssued || policyOf(t, pool, order.ID) != "POL-1" {
		t.Fatalf("estado = %s, póliza = %q", s, policyOf(t, pool, order.ID))
	}
	if messageStatus(t, pool, order.ID) != "DONE" {
		t.Fatalf("el mensaje debe quedar DONE: %s", messageStatus(t, pool, order.ID))
	}
	if n := count(t, pool, `SELECT count(*) FROM order_events WHERE order_id = $1 AND from_status = 'ISSUING'
		AND to_status = 'ISSUED' AND third_party_response->>'policyNumber' = 'POL-1'`, order.ID); n != 1 {
		t.Fatalf("evento de emisión = %d", n)
	}

	// Repetirlo (un relay que se cayó y reintenta) no falla ni duplica nada.
	if err := repo.CompleteIssue(context.Background(), c); err != nil {
		t.Fatalf("repetir el cierre no debe fallar: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM order_events WHERE order_id = $1 AND to_status = 'ISSUED'`, order.ID); n != 1 {
		t.Fatalf("eventos ISSUED = %d", n)
	}
}

func TestCompleteIssue_UnaOrdenQueNoEstaEmitiendoSeRechaza(t *testing.T) {
	repo, pool, _ := newTestRepo(t)
	order := paidOrder(t, repo, "k1") // sigue en PAID: nadie pidió la emisión
	msgID := claim(t, pool)

	err := repo.CompleteIssue(context.Background(), issuingapp.Completion{MessageID: msgID, OrderID: order.ID, PolicyNumber: "POL-1"})
	if err == nil {
		t.Fatal("una orden en PAID no puede pasar directo a ISSUED")
	}
	if s := statusOf(t, repo, order.ID); s != domain.StatusPaid || messageStatus(t, pool, order.ID) != "IN_FLIGHT" {
		t.Fatalf("nada debe cambiar: estado=%s mensaje=%s", s, messageStatus(t, pool, order.ID))
	}
}

func TestRC07_BuryIssue_LaOrdenPasaARefundRequiredYElMensajeALaDLQ(t *testing.T) {
	repo, pool, _ := newTestRepo(t)
	order := paidOrder(t, repo, "k1")
	msgID := claim(t, pool)
	if _, err := repo.PrepareIssue(context.Background(), order.ID); err != nil {
		t.Fatal(err)
	}

	b := issuingapp.Burial{MessageID: msgID, Attempts: 1, OrderID: order.ID, Reason: "se agotaron los 6 intentos",
		Response: []byte(`{"result":"TECHNICAL_ERROR","reason":"attempts exhausted"}`)}
	if err := repo.BuryIssue(context.Background(), b); err != nil {
		t.Fatal(err)
	}

	if s := statusOf(t, repo, order.ID); s != domain.StatusRefundRequired {
		t.Fatalf("estado = %s", s)
	}
	if messageStatus(t, pool, order.ID) != "DEAD" {
		t.Fatalf("el mensaje debe quedar DEAD: %s", messageStatus(t, pool, order.ID))
	}
	if n := count(t, pool, `SELECT count(*) FROM dead_letters WHERE outbox_id = $1 AND reason = 'se agotaron los 6 intentos'`, msgID); n != 1 {
		t.Fatalf("filas en la DLQ = %d", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM order_events WHERE order_id = $1 AND from_status = 'ISSUING'
		AND to_status = 'REFUND_REQUIRED' AND third_party_response->>'reason' = 'attempts exhausted'`, order.ID); n != 1 {
		t.Fatalf("evento a REFUND_REQUIRED = %d", n)
	}

	// Repetirlo no duplica nada.
	if err := repo.BuryIssue(context.Background(), b); err != nil {
		t.Fatalf("repetir el cierre no debe fallar: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM dead_letters WHERE outbox_id = $1`, msgID); n != 1 {
		t.Fatalf("filas en la DLQ = %d", n)
	}
}

func TestBuryIssue_SiElMensajeYaNoEstaEnCursoNoCambiaNada(t *testing.T) {
	repo, pool, _ := newTestRepo(t)
	order := paidOrder(t, repo, "k1")
	msgID := claim(t, pool)
	if _, err := repo.PrepareIssue(context.Background(), order.ID); err != nil {
		t.Fatal(err)
	}
	// Otro relay ya lo resolvió.
	if _, err := pool.Exec(context.Background(), `UPDATE outbox_messages SET status = 'DONE' WHERE id = $1`, msgID); err != nil {
		t.Fatal(err)
	}

	if err := repo.BuryIssue(context.Background(), issuingapp.Burial{MessageID: msgID, Attempts: 1, OrderID: order.ID, Reason: "x"}); err != nil {
		t.Fatal(err)
	}
	if s := statusOf(t, repo, order.ID); s != domain.StatusIssuing {
		t.Fatalf("la orden no debe cambiar: %s", s)
	}
	if n := count(t, pool, `SELECT count(*) FROM dead_letters`); n != 0 {
		t.Fatalf("filas en la DLQ = %d", n)
	}
}

func TestBuryIssue_UnaOrdenQueNoEstabaEmitiendoSoloDejaElMensajeEnLaDLQ(t *testing.T) {
	repo, pool, _ := newTestRepo(t)
	order := paidOrder(t, repo, "k1") // PAID: el relay no llegó a pedir la emisión
	msgID := claim(t, pool)

	if err := repo.BuryIssue(context.Background(), issuingapp.Burial{MessageID: msgID, Attempts: 1, OrderID: order.ID, Reason: "estado inesperado"}); err != nil {
		t.Fatal(err)
	}
	if s := statusOf(t, repo, order.ID); s != domain.StatusPaid {
		t.Fatalf("la orden se deja como está: %s", s)
	}
	if messageStatus(t, pool, order.ID) != "DEAD" || count(t, pool, `SELECT count(*) FROM dead_letters WHERE outbox_id = $1`, msgID) != 1 {
		t.Fatal("el mensaje debe quedar en la DLQ para que se vea")
	}
}

func TestRC12_BuryIssue_UnRelayRezagadoNoEntierraUnMensajeReclamadoDeNuevo(t *testing.T) {
	repo, pool, _ := newTestRepo(t)
	order := paidOrder(t, repo, "k1")
	msgID := claim(t, pool) // intento 1
	if _, err := repo.PrepareIssue(context.Background(), order.ID); err != nil {
		t.Fatal(err)
	}
	// Otro relay reclamó el mensaje de nuevo: ahora va en el intento 2.
	if _, err := pool.Exec(context.Background(), `UPDATE outbox_messages SET attempts = 2 WHERE id = $1`, msgID); err != nil {
		t.Fatal(err)
	}

	b := issuingapp.Burial{MessageID: msgID, Attempts: 1, OrderID: order.ID, Reason: "tarde"}
	if err := repo.BuryIssue(context.Background(), b); err != nil {
		t.Fatal(err)
	}
	if s := statusOf(t, repo, order.ID); s != domain.StatusIssuing || messageStatus(t, pool, order.ID) != "IN_FLIGHT" {
		t.Fatalf("el reclamo del otro relay debe seguir intacto: orden=%s mensaje=%s", s, messageStatus(t, pool, order.ID))
	}
	if n := count(t, pool, `SELECT count(*) FROM dead_letters`); n != 0 {
		t.Fatalf("filas en la DLQ = %d", n)
	}
}

func TestRC07_PrepareIssue_UnDatoQueNoSeDescifraNoSeReintentaYPideLaDevolucion(t *testing.T) {
	repo, pool, _ := newTestRepo(t)
	order := paidOrder(t, repo, "k1")
	msgID := claim(t, pool)
	if _, err := pool.Exec(context.Background(),
		`UPDATE orders SET plate_encrypted = decode('deadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeef', 'hex') WHERE id = $1`, order.ID); err != nil {
		t.Fatal(err)
	}

	prep, err := repo.PrepareIssue(context.Background(), order.ID)
	if err != nil {
		t.Fatalf("un dato que no se descifra no es un error pasajero: %v", err)
	}
	if prep.Action != issuingapp.ActionUnprocessable || prep.Request.Plate != "" || prep.Request.Document != "" {
		t.Fatalf("%+v", prep)
	}
	if s := statusOf(t, repo, order.ID); s != domain.StatusIssuing {
		t.Fatalf("la orden pasa a ISSUING para poder pedir la devolución: %s", s)
	}

	if err := repo.BuryIssue(context.Background(), issuingapp.Burial{MessageID: msgID, Attempts: 1, OrderID: order.ID, Reason: prep.Reason}); err != nil {
		t.Fatal(err)
	}
	if s := statusOf(t, repo, order.ID); s != domain.StatusRefundRequired || messageStatus(t, pool, order.ID) != "DEAD" {
		t.Fatalf("orden=%s mensaje=%s", s, messageStatus(t, pool, order.ID))
	}
}
