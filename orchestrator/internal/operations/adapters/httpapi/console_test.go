package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/maomauro/policy-sale/orchestrator/internal/operations/application"
	ordersapp "github.com/maomauro/policy-sale/orchestrator/internal/orders/application"
	ordersdomain "github.com/maomauro/policy-sale/orchestrator/internal/orders/domain"
	"github.com/maomauro/policy-sale/orchestrator/internal/platform/httpx"
)

type fakeConsole struct {
	filter    application.ListFilter
	page      application.Page
	listErr   error
	detail    application.OrderDetail
	detailErr error
	actCalls  int
	actArgs   [5]string
	actOrder  ordersdomain.Order
	actErr    error
}

func (f *fakeConsole) List(_ context.Context, flt application.ListFilter) (application.Page, error) {
	f.filter = flt
	return f.page, f.listErr
}

func (f *fakeConsole) Detail(context.Context, string) (application.OrderDetail, error) {
	return f.detail, f.detailErr
}

func (f *fakeConsole) Act(_ context.Context, orderID, operatorID, action, reason, corr string) (ordersdomain.Order, error) {
	f.actCalls++
	f.actArgs = [5]string{orderID, operatorID, action, reason, corr}
	return f.actOrder, f.actErr
}

type fakeHasher struct{}

func (fakeHasher) Hash(v string) string { return "h(" + v + ")" }

var auth = map[string]string{"Authorization": "Bearer tok-ana"}

func newConsoleMux(f *fakeConsole) http.Handler {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	session := New(&fakeAuth{}, log)
	mux := http.NewServeMux()
	NewConsole(f, fakeHasher{}, session.Require, log).Register(mux)
	return httpx.Correlation(mux)
}

func TestConsola_TodasLasRutasExigenSesion(t *testing.T) {
	for _, c := range []struct{ method, path, body string }{
		{"GET", "/orders", ""},
		{"GET", "/orders/abc", ""},
		{"POST", "/orders/abc/actions", `{"action":"retry-issue","reason":"x"}`},
	} {
		f := &fakeConsole{}
		rec := do(newConsoleMux(f), c.method, c.path, c.body, map[string]string{"X-Operator": "ana"})
		if rec.Code != http.StatusUnauthorized || f.actCalls != 0 {
			t.Fatalf("%s %s sin sesión: status=%d", c.method, c.path, rec.Code)
		}
	}
}

func TestLista_SinFiltrosUsaLaPaginaPorDefecto(t *testing.T) {
	created := time.Date(2026, 12, 6, 17, 0, 0, 0, time.UTC)
	amount, cur := "1250000.00", "COP"
	f := &fakeConsole{page: application.Page{
		Items: []application.OrderSummary{{ID: "o1", Status: "ISSUED", Amount: &amount, Currency: &cur, CreatedAt: created, UpdatedAt: created}, {ID: "o2", Status: "CREATED", CreatedAt: created, UpdatedAt: created}},
		Next:  &application.Cursor{CreatedAt: created, ID: "o2"},
		Total: 57,
	}}
	rec := do(newConsoleMux(f), "GET", "/orders", "", auth)
	if rec.Code != http.StatusOK || f.filter.Limit != 20 || f.filter.Status != "" {
		t.Fatalf("status=%d filtro=%+v", rec.Code, f.filter)
	}
	var out struct {
		Items []struct {
			ID, Status string
			Amount     *string
			Currency   *string
		}
		NextCursor *string
		Total      int
	}
	decode(t, rec, &out)
	if len(out.Items) != 2 || out.Items[0].ID != "o1" || *out.Items[0].Amount != "1250000.00" || out.Items[1].Amount != nil {
		t.Fatalf("items inesperados: %+v", out.Items)
	}
	if out.NextCursor == nil {
		t.Fatal("debe traer nextCursor")
	}
	if out.Total != 57 {
		t.Fatalf("total = %d, esperaba 57 (el de todas las páginas, no el de esta)", out.Total)
	}
	if c, err := application.DecodeCursor(*out.NextCursor); err != nil || c.ID != "o2" {
		t.Fatalf("cursor inesperado: %+v err=%v", c, err)
	}
}

func TestLista_CadaFilaTraeElClienteElVehiculoYLaLineaDeTiempo(t *testing.T) {
	created := time.Date(2026, 12, 6, 17, 0, 0, 0, time.UTC)
	f := &fakeConsole{page: application.Page{Items: []application.OrderSummary{
		{ID: "o1", Status: "PAYMENT_PENDING", CreatedAt: created, UpdatedAt: created, PlateMasked: "***123",
			VehicleType: "CAR", VehicleYear: 2020, CityCode: "11001",
			Timeline: []string{"CREATED", "QUOTED", "PAYMENT_PENDING"}},
		{ID: "o2", Status: "CREATED", CreatedAt: created, UpdatedAt: created},
	}}}
	rec := do(newConsoleMux(f), "GET", "/orders", "", auth)
	var out struct {
		Items []struct {
			PlateMasked, VehicleType, CityCode string
			VehicleYear                        int
			Timeline                           []string
		}
	}
	decode(t, rec, &out)
	got := out.Items[0]
	if got.PlateMasked != "***123" || got.VehicleType != "CAR" || got.VehicleYear != 2020 || got.CityCode != "11001" {
		t.Fatalf("faltan los datos del cliente o del vehículo: %+v", got)
	}
	if strings.Join(got.Timeline, ">") != "CREATED>QUOTED>PAYMENT_PENDING" {
		t.Fatalf("línea de tiempo inesperada: %v", got.Timeline)
	}
	if !strings.Contains(rec.Body.String(), `"timeline":[]`) {
		t.Fatalf("una orden sin eventos debe traer timeline como arreglo vacío: %s", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "document") {
		t.Fatalf("el documento no debe salir nunca: %s", rec.Body.String())
	}
}

func TestLista_UltimaPaginaNoTraeCursorYLaListaVaciaEsUnArreglo(t *testing.T) {
	rec := do(newConsoleMux(&fakeConsole{}), "GET", "/orders", "", auth)
	body := rec.Body.String()
	if !strings.Contains(body, `"items":[]`) || !strings.Contains(body, `"nextCursor":null`) || !strings.Contains(body, `"total":0`) {
		t.Fatalf("cuerpo inesperado: %s", body)
	}
}

func TestLista_LosFiltrosLlegaranNormalizadosYComoHuella(t *testing.T) {
	f := &fakeConsole{}
	from, to := "2026-12-01T00:00:00-05:00", "2026-12-07T00:00:00Z"
	url := "/orders?status=REFUND_REQUIRED&plate=abc-123&document=1.020.304&createdFrom=" + strings.ReplaceAll(from, "+", "%2B") + "&createdTo=" + to + "&limit=50"
	rec := do(newConsoleMux(f), "GET", url, "", auth)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d: %s", rec.Code, rec.Body)
	}
	got := f.filter
	if got.Status != "REFUND_REQUIRED" || got.PlateHash != "h(ABC123)" || got.DocumentHash != "h(1020304)" || got.Limit != 50 {
		t.Fatalf("filtro inesperado: %+v", got)
	}
	if got.CreatedFrom == nil || !got.CreatedFrom.Equal(time.Date(2026, 12, 1, 5, 0, 0, 0, time.UTC)) || got.CreatedTo == nil {
		t.Fatalf("fechas inesperadas: %v %v", got.CreatedFrom, got.CreatedTo)
	}
}

func TestLista_ParametrosInvalidosDan400SinRepetirLoRecibido(t *testing.T) {
	for name, q := range map[string]string{
		"estado desconocido":  "status=PERDIDA",
		"placa con símbolo":   "plate=AB%23123",
		"placa muy larga":     "plate=ABCDEFGHIJK",
		"documento muy corto": "document=123",
		"fecha inválida":      "createdFrom=ayer",
		"rango invertido":     "createdFrom=2026-12-07T00:00:00Z&createdTo=2026-12-01T00:00:00Z",
		"límite cero":         "limit=0",
		"límite excesivo":     "limit=101",
		"límite no numérico":  "limit=mucho",
		"cursor inválido":     "cursor=***",
	} {
		t.Run(name, func(t *testing.T) {
			rec := do(newConsoleMux(&fakeConsole{}), "GET", "/orders?"+q, "", auth)
			var p problem
			decode(t, rec, &p)
			if rec.Code != http.StatusBadRequest || p.Code != "INVALID_REQUEST" {
				t.Fatalf("status=%d code=%s", rec.Code, p.Code)
			}
			for _, leak := range []string{"PERDIDA", "AB%23123", "ABCDEFGHIJK", "ayer"} {
				if strings.Contains(rec.Body.String(), leak) {
					t.Fatalf("la respuesta repite lo recibido: %s", rec.Body)
				}
			}
		})
	}
}

func TestLista_UnFalloInternoDa500SinFiltrarElError(t *testing.T) {
	rec := do(newConsoleMux(&fakeConsole{listErr: errors.New("postgres://u:secreto@db")}), "GET", "/orders", "", auth)
	if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "secreto") {
		t.Fatalf("status=%d cuerpo=%s", rec.Code, rec.Body)
	}
}

func TestDetalle_DevuelveLaLineaDeTiempoYSoloDatosEnmascarados(t *testing.T) {
	at := time.Date(2026, 12, 6, 17, 0, 0, 0, time.UTC)
	from, to, policy := "PAID", "ISSUING", "POL-1"
	f := &fakeConsole{detail: application.OrderDetail{
		OrderSummary: application.OrderSummary{ID: "o1", Status: "ISSUED", CreatedAt: at, UpdatedAt: at},
		PlateMasked:  "***123", VehicleYear: 2020, VehicleType: "CAR", CityCode: "11001", PolicyNumber: &policy,
		CorrelationID: "corr-1", Version: 6,
		Events: []application.Event{
			{Type: "STATE_CHANGE", FromStatus: &from, ToStatus: &to, ThirdPartyResponse: json.RawMessage(`{"quoteId":"q-1","premium":"1200000.00"}`), CorrelationID: "corr-1", CreatedAt: at},
			{Type: "STATE_CHANGE", FromStatus: &to, ToStatus: &from, CorrelationID: "corr-1", CreatedAt: at},
		},
		Actions: []application.ActionEntry{{Action: "retry-issue", Reason: "ok", Operator: "ana", CreatedAt: at}},
	}}
	rec := do(newConsoleMux(f), "GET", "/orders/o1", "", auth)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d: %s", rec.Code, rec.Body)
	}
	var out map[string]any
	decode(t, rec, &out)
	if out["plateMasked"] != "***123" || out["policyNumber"] != "POL-1" || out["version"] != float64(6) {
		t.Fatalf("detalle inesperado: %v", out)
	}
	events := out["events"].([]any)
	if len(events) != 2 || len(out["actions"].([]any)) != 1 {
		t.Fatalf("faltan eventos o acciones: %v", out)
	}
	// La respuesta del tercero sale tal como se guardó; un evento sin respuesta lleva null.
	withResponse, without := events[0].(map[string]any), events[1].(map[string]any)
	if got, _ := withResponse["thirdPartyResponse"].(map[string]any); got["quoteId"] != "q-1" || got["premium"] != "1200000.00" {
		t.Fatalf("thirdPartyResponse inesperada: %v", withResponse["thirdPartyResponse"])
	}
	if v, present := without["thirdPartyResponse"]; !present || v != nil {
		t.Fatalf("un evento sin respuesta debe llevar thirdPartyResponse en null: %v", without)
	}
	for _, forbidden := range []string{"plate\"", "document", "Hash", "Encrypted"} {
		if strings.Contains(rec.Body.String(), forbidden) {
			t.Fatalf("la respuesta no debe incluir %q: %s", forbidden, rec.Body)
		}
	}
}

func TestDetalle_OrdenInexistenteDa404(t *testing.T) {
	rec := do(newConsoleMux(&fakeConsole{detailErr: ordersapp.ErrNotFound}), "GET", "/orders/nada", "", auth)
	var p problem
	decode(t, rec, &p)
	if rec.Code != http.StatusNotFound || p.Code != "ORDER_NOT_FOUND" {
		t.Fatalf("status=%d code=%s", rec.Code, p.Code)
	}
}

func TestRC11_AccionesAplicaConElOperadorDeLaSesionYNoDeLaCabecera(t *testing.T) {
	f := &fakeConsole{actOrder: ordersdomain.Order{ID: "o1", Status: ordersdomain.StatusIssuing}}
	headers := map[string]string{"Authorization": "Bearer tok-ana", "X-Operator": "intruso", "X-Correlation-Id": "corr-9"}
	rec := do(newConsoleMux(f), "POST", "/orders/o1/actions", `{"action":"retry-issue","reason":"  el emisor volvió  "}`, headers)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d: %s", rec.Code, rec.Body)
	}
	if f.actArgs != [5]string{"o1", "id-ana", "retry-issue", "el emisor volvió", "corr-9"} {
		t.Fatalf("argumentos inesperados: %v", f.actArgs)
	}
	var out map[string]string
	decode(t, rec, &out)
	if out["orderId"] != "o1" || out["status"] != "ISSUING" || out["action"] != "retry-issue" {
		t.Fatalf("respuesta inesperada: %v", out)
	}
}

func TestAcciones_CuerpoInvalidoDa400SinLlamarAlServicio(t *testing.T) {
	for name, body := range map[string]string{
		"vacío":                  ``,
		"no es JSON":             `{{`,
		"acción desconocida":     `{"action":"borrar","reason":"x"}`,
		"sin acción":             `{"reason":"x"}`,
		"sin motivo":             `{"action":"retry-issue"}`,
		"motivo en blanco":       `{"action":"retry-issue","reason":"   "}`,
		"motivo muy largo":       `{"action":"retry-issue","reason":"` + strings.Repeat("a", 501) + `"}`,
		"campo desconocido":      `{"action":"retry-issue","reason":"x","operator":"otro"}`,
		"bytes que no son UTF-8": "{\"action\":\"retry-issue\",\"reason\":\"devoluci\xf3n\"}",
	} {
		t.Run(name, func(t *testing.T) {
			f := &fakeConsole{}
			rec := do(newConsoleMux(f), "POST", "/orders/o1/actions", body, auth)
			var p problem
			decode(t, rec, &p)
			if rec.Code != http.StatusBadRequest || p.Code != "INVALID_REQUEST" || f.actCalls != 0 {
				t.Fatalf("status=%d code=%s llamadas=%d", rec.Code, p.Code, f.actCalls)
			}
		})
	}
}

func TestAcciones_MotivoDeQuinientosCaracteresAcentuadosEsValido(t *testing.T) {
	f := &fakeConsole{actOrder: ordersdomain.Order{ID: "o1", Status: ordersdomain.StatusRefunded}}
	body, _ := json.Marshal(actionRequest{Action: "mark-reversal", Reason: strings.Repeat("ñ", 500)})
	rec := do(newConsoleMux(f), "POST", "/orders/o1/actions", string(body), auth)
	if rec.Code != http.StatusOK {
		t.Fatalf("el límite cuenta caracteres, no bytes: status=%d", rec.Code)
	}
}

func TestAcciones_ErroresDelServicioSeTraducen(t *testing.T) {
	for name, c := range map[string]struct {
		err    error
		status int
		code   string
	}{
		"estado no válido": {&application.InvalidStateError{Status: ordersdomain.StatusIssued}, http.StatusConflict, "INVALID_ORDER_STATE"},
		"orden cambió":     {ordersapp.ErrConflict, http.StatusConflict, "ORDER_CHANGED"},
		"no existe":        {ordersapp.ErrNotFound, http.StatusNotFound, "ORDER_NOT_FOUND"},
		"fallo interno":    {errors.New("postgres://u:secreto@db"), http.StatusInternalServerError, "INTERNAL_ERROR"},
	} {
		t.Run(name, func(t *testing.T) {
			rec := do(newConsoleMux(&fakeConsole{actErr: c.err}), "POST", "/orders/o1/actions", `{"action":"mark-reversal","reason":"x"}`, auth)
			var p problem
			decode(t, rec, &p)
			if rec.Code != c.status || p.Code != c.code || strings.Contains(rec.Body.String(), "secreto") {
				t.Fatalf("status=%d code=%s cuerpo=%s", rec.Code, p.Code, rec.Body)
			}
		})
	}
}
