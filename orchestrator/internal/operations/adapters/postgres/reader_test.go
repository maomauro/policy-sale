package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/maomauro/policy-sale/orchestrator/internal/operations/application"
	ordersapp "github.com/maomauro/policy-sale/orchestrator/internal/orders/application"

	"github.com/maomauro/policy-sale/orchestrator/internal/platform/testdb"
)

type seeded struct{ id, plateHash, documentHash string }

// seedOrder inserta una orden con fechas fijas para probar el orden y el cursor.
func seedOrder(t *testing.T, pool *pgxpool.Pool, n int, status string, at time.Time) seeded {
	t.Helper()
	s := seeded{id: fmt.Sprintf("00000000-0000-0000-0000-%012d", n), plateHash: fmt.Sprintf("ph%d", n), documentHash: fmt.Sprintf("dh%d", n)}
	var policy *string
	if status == "ISSUED" {
		p := fmt.Sprintf("POL-%d", n)
		policy = &p
	}
	_, err := pool.Exec(context.Background(),
		`INSERT INTO orders (id, status, plate_masked, plate_hash, document_hash, vehicle_year, vehicle_type, city_code,
			correlation_id, policy_number, created_at) VALUES ($1, $2, '***123', $3, $4, 2020, 'CAR', '11001', $5, $6, $7)`,
		s.id, status, s.plateHash, s.documentHash, fmt.Sprintf("corr-%d", n), policy, at)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func ids(page application.Page) []string {
	out := make([]string, 0, len(page.Items))
	for _, it := range page.Items {
		out = append(out, it.ID)
	}
	return out
}

func TestReader_ListaDeLaMasNuevaALaMasAntiguaYPaginaPorCursorSinRepetirNiSaltar(t *testing.T) {
	pool := testdb.Pool(t)
	r := NewReader(pool)
	ctx := context.Background()
	base := time.Date(2026, 12, 6, 10, 0, 0, 123456000, time.UTC)
	// Tres órdenes con la misma fecha de creación: el desempate es el id.
	o1 := seedOrder(t, pool, 1, "CREATED", base)
	o2 := seedOrder(t, pool, 2, "CREATED", base.Add(time.Hour))
	o3 := seedOrder(t, pool, 3, "CREATED", base.Add(time.Hour))
	o4 := seedOrder(t, pool, 4, "CREATED", base.Add(2*time.Hour))

	first, err := r.List(ctx, application.ListFilter{Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := ids(first), []string{o4.id, o3.id}; fmt.Sprint(got) != fmt.Sprint(want) || first.Next == nil {
		t.Fatalf("primera página %v, esperaba %v (next=%v)", got, want, first.Next)
	}
	if first.Total != 4 {
		t.Fatalf("total de la primera página = %d, esperaba 4", first.Total)
	}
	second, err := r.List(ctx, application.ListFilter{Limit: 2, After: first.Next})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := ids(second), []string{o2.id, o1.id}; fmt.Sprint(got) != fmt.Sprint(want) || second.Next != nil {
		t.Fatalf("segunda página %v, esperaba %v (next=%v)", got, want, second.Next)
	}
	if second.Total != 4 {
		t.Fatalf("el total no debe depender del cursor: %d, esperaba 4", second.Total)
	}

	// Una orden que entra mientras se navega no desplaza la página siguiente.
	seedOrder(t, pool, 5, "CREATED", base.Add(3*time.Hour))
	again, err := r.List(ctx, application.ListFilter{Limit: 2, After: first.Next})
	if err != nil || fmt.Sprint(ids(again)) != fmt.Sprint(ids(second)) {
		t.Fatalf("la página siguiente cambió: %v err=%v", ids(again), err)
	}
	if again.Total != 5 {
		t.Fatalf("el total debe incluir la orden nueva: %d, esperaba 5", again.Total)
	}
}

func TestReader_FiltraPorEstadoPlacaDocumentoYFechas(t *testing.T) {
	pool := testdb.Pool(t)
	r := NewReader(pool)
	ctx := context.Background()
	base := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	a := seedOrder(t, pool, 1, "ISSUED", base)
	b := seedOrder(t, pool, 2, "REFUND_REQUIRED", base.Add(time.Hour))
	seedOrder(t, pool, 3, "REFUND_REQUIRED", base.Add(2*time.Hour))

	for name, c := range map[string]struct {
		filter application.ListFilter
		want   []string
	}{
		"estado":    {application.ListFilter{Status: "ISSUED"}, []string{a.id}},
		"placa":     {application.ListFilter{PlateHash: b.plateHash}, []string{b.id}},
		"documento": {application.ListFilter{DocumentHash: a.documentHash}, []string{a.id}},
		"desde":     {application.ListFilter{CreatedFrom: ptr(base.Add(time.Hour))}, []string{"00000000-0000-0000-0000-000000000003", b.id}},
		"hasta":     {application.ListFilter{CreatedTo: ptr(base.Add(time.Hour))}, []string{a.id}},
		"combinado": {application.ListFilter{Status: "REFUND_REQUIRED", CreatedTo: ptr(base.Add(90 * time.Minute))}, []string{b.id}},
		"sin datos": {application.ListFilter{Status: "PAID"}, []string{}},
	} {
		c.filter.Limit = 10
		page, err := r.List(ctx, c.filter)
		if err != nil || fmt.Sprint(ids(page)) != fmt.Sprint(c.want) {
			t.Fatalf("%s: obtuvo %v (err=%v), esperaba %v", name, ids(page), err, c.want)
		}
		if page.Total != len(c.want) {
			t.Fatalf("%s: total = %d, esperaba %d (el total respeta los filtros)", name, page.Total, len(c.want))
		}
	}
}

func ptr[T any](v T) *T { return &v }

func TestReader_ElValorSaleDelPagoYSiNoDeLaCotizacion(t *testing.T) {
	pool := testdb.Pool(t)
	r := NewReader(pool)
	ctx := context.Background()
	base := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	withPayment := seedOrder(t, pool, 1, "ISSUED", base)
	withQuote := seedOrder(t, pool, 2, "QUOTED", base.Add(time.Hour))
	bare := seedOrder(t, pool, 3, "CREATED", base.Add(2*time.Hour))
	for _, q := range []struct{ id, price string }{{withPayment.id, "1100000.00"}, {withQuote.id, "900000.50"}} {
		if _, err := pool.Exec(ctx, `INSERT INTO quotes (order_id, provider_quote_id, premium, currency, valid_until)
			VALUES ($1, 'q', $2::numeric, 'COP', now())`, q.id, q.price); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, `INSERT INTO payments (order_id, provider_payment_id, amount, currency)
		VALUES ($1, 'p', 1200000.50, 'COP')`, withPayment.id); err != nil {
		t.Fatal(err)
	}

	page, err := r.List(ctx, application.ListFilter{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]application.OrderSummary{}
	for _, it := range page.Items {
		got[it.ID] = it
	}
	if a := got[withPayment.id].Amount; a == nil || *a != "1200000.50" {
		t.Fatalf("con pago debe valer el pago: %v", a)
	}
	if a := got[withQuote.id].Amount; a == nil || *a != "900000.50" || *got[withQuote.id].Currency != "COP" {
		t.Fatalf("sin pago debe valer la cotización: %v", a)
	}
	if got[bare.id].Amount != nil || got[bare.id].Currency != nil {
		t.Fatalf("sin cotización no hay valor: %+v", got[bare.id])
	}
}

func TestReader_ListaTraeElClienteElVehiculoYLaLineaDeTiempo(t *testing.T) {
	pool := testdb.Pool(t)
	r := NewReader(pool)
	ctx := context.Background()
	at := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	withEvents := seedOrder(t, pool, 1, "PAYMENT_PENDING", at)
	noEvents := seedOrder(t, pool, 2, "CREATED", at.Add(time.Minute))

	steps := []struct{ typ, from, to string }{
		{"STATE_CHANGE", "", "CREATED"},
		{"STATE_CHANGE", "CREATED", "QUOTED"},
		{"RECONCILIATION_ATTEMPT", "", ""}, // no es un cambio de estado: no debe salir en la línea de tiempo
		{"STATE_CHANGE", "QUOTED", "PAYMENT_PENDING"},
	}
	for i, e := range steps {
		var from, to any
		if e.from != "" {
			from = e.from
		}
		if e.to != "" {
			to = e.to
		}
		if _, err := pool.Exec(ctx, `INSERT INTO order_events (order_id, type, from_status, to_status, correlation_id, created_at)
			VALUES ($1, $2, $3, $4, 'corr-1', $5)`, withEvents.id, e.typ, from, to, at.Add(time.Duration(i)*time.Second)); err != nil {
			t.Fatal(err)
		}
	}

	page, err := r.List(ctx, application.ListFilter{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]application.OrderSummary{}
	for _, it := range page.Items {
		got[it.ID] = it
	}
	row := got[withEvents.id]
	if row.PlateMasked != "***123" || row.VehicleType != "CAR" || row.VehicleYear != 2020 || row.CityCode != "11001" {
		t.Fatalf("faltan los datos del cliente o del vehículo: %+v", row)
	}
	if strings.Join(row.Timeline, ">") != "CREATED>QUOTED>PAYMENT_PENDING" {
		t.Fatalf("línea de tiempo inesperada: %v", row.Timeline)
	}
	if len(got[noEvents.id].Timeline) != 0 {
		t.Fatalf("una orden sin eventos no tiene línea de tiempo: %v", got[noEvents.id].Timeline)
	}
}

func TestReader_DetalleTraeLineaDeTiempoYAccionesEnOrden(t *testing.T) {
	pool := testdb.Pool(t)
	r := NewReader(pool)
	ctx := context.Background()
	o := seedOrder(t, pool, 1, "ISSUED", time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC))

	var operatorID string
	if err := pool.QueryRow(ctx, `INSERT INTO operators (username, credential_hash) VALUES ('ana', 'h') RETURNING id::text`).Scan(&operatorID); err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	for i, e := range []struct{ from, to string }{{"", "CREATED"}, {"CREATED", "QUOTED"}} {
		var from any
		if e.from != "" {
			from = e.from
		}
		var response any // solo la cotización trae respuesta del tercero
		if e.to == "QUOTED" {
			response = json.RawMessage(`{"quoteId":"q-1","premium":"1200000.00"}`)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO order_events (order_id, type, from_status, to_status, third_party_response, correlation_id, created_at)
			VALUES ($1, 'STATE_CHANGE', $2, $3, $4::jsonb, 'corr-1', $5)`, o.id, from, e.to, response, at.Add(time.Duration(i)*time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, `INSERT INTO ops_actions (order_id, operator_id, action, reason) VALUES ($1, $2, 'retry-issue', 'el emisor volvió')`, o.id, operatorID); err != nil {
		t.Fatal(err)
	}

	d, err := r.Detail(ctx, o.id)
	if err != nil {
		t.Fatal(err)
	}
	if d.ID != o.id || d.Status != "ISSUED" || d.PlateMasked != "***123" || d.PolicyNumber == nil || *d.PolicyNumber != "POL-1" ||
		d.VehicleYear != 2020 || d.CorrelationID != "corr-1" {
		t.Fatalf("detalle inesperado: %+v", d)
	}
	if len(d.Events) != 2 || d.Events[0].FromStatus != nil || *d.Events[0].ToStatus != "CREATED" || *d.Events[1].ToStatus != "QUOTED" {
		t.Fatalf("eventos inesperados: %+v", d.Events)
	}
	if d.Events[0].ThirdPartyResponse != nil {
		t.Fatalf("un evento sin respuesta del tercero debe traerla en nil: %s", d.Events[0].ThirdPartyResponse)
	}
	var quote struct{ QuoteID, Premium string }
	if err := json.Unmarshal(d.Events[1].ThirdPartyResponse, &quote); err != nil || quote.QuoteID != "q-1" || quote.Premium != "1200000.00" {
		t.Fatalf("respuesta del tercero inesperada: %s (%v)", d.Events[1].ThirdPartyResponse, err)
	}
	if len(d.Actions) != 1 || d.Actions[0].Operator != "ana" || d.Actions[0].Action != "retry-issue" || d.Actions[0].Reason != "el emisor volvió" {
		t.Fatalf("acciones inesperadas: %+v", d.Actions)
	}
}

func TestReader_DetalleDeUnaOrdenInexistenteOMalFormadaEsNotFound(t *testing.T) {
	r := NewReader(testdb.Pool(t))
	for _, id := range []string{"00000000-0000-0000-0000-0000000000ff", "no-es-un-uuid"} {
		if _, err := r.Detail(context.Background(), id); !errors.Is(err, ordersapp.ErrNotFound) {
			t.Fatalf("%q: %v", id, err)
		}
	}
}
