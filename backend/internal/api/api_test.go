package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"batch-monitor/internal/demo"
	"batch-monitor/internal/stats"
	"batch-monitor/internal/store"
)

func newServer(t *testing.T, readOnly bool) http.Handler {
	t.Helper()
	st, err := store.Open("")
	if err != nil {
		t.Fatal(err)
	}
	runs, slas := demo.Generate(time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC), 30)
	for _, s := range slas {
		if err := st.PutSLA(s); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := st.Upsert(runs); err != nil {
		t.Fatal(err)
	}
	return (&Server{Store: st, ReadOnly: readOnly}).Handler("")
}

func do(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	return rec
}

func TestDashboard(t *testing.T) {
	h := newServer(t, false)
	rec := do(h, "GET", "/api/dashboard?days=30", "")
	if rec.Code != 200 {
		t.Fatalf("code %d", rec.Code)
	}
	var d stats.Dashboard
	if err := json.Unmarshal(rec.Body.Bytes(), &d); err != nil {
		t.Fatal(err)
	}
	if d.KPIs.Jobs != 12 || d.KPIs.Runs != 12*30 {
		t.Fatalf("kpis: %+v", d.KPIs)
	}
	if d.KPIs.OK+d.KPIs.Warn+d.KPIs.Errors != d.KPIs.Runs {
		t.Fatalf("los estados no suman: %+v", d.KPIs)
	}
	// TJCIE200 se vuelve lento en los últimos días
	for _, j := range d.Jobs {
		if j.Job == "TJCIE200" && (j.TrendPct == nil || *j.TrendPct < stats.SlowdownPct) {
			t.Fatalf("TJCIE200 debería mostrar tendencia a la lentitud: %+v", j.TrendPct)
		}
	}
	if len(d.Apps) == 0 {
		t.Fatal("faltan aplicativos")
	}
	rec = do(h, "GET", "/api/dashboard?days=30&app=Tarjetas", "")
	json.Unmarshal(rec.Body.Bytes(), &d)
	if d.KPIs.Jobs != 2 {
		t.Fatalf("filtro por aplicativo: %+v", d.KPIs)
	}
}

func TestIngestYDetalle(t *testing.T) {
	h := newServer(t, false)
	data, _ := os.ReadFile("../../../samples/jes-ejemplo.txt")
	rec := do(h, "POST", "/api/ingest", string(data))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"agregadas":2`) {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	// cargarlo de nuevo no duplica
	rec = do(h, "POST", "/api/ingest", string(data))
	if !strings.Contains(rec.Body.String(), `"actualizadas":2`) {
		t.Fatalf("%s", rec.Body.String())
	}
	rec = do(h, "GET", "/api/jobs/prstm100/runs?days=60", "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "JOB04790") {
		t.Fatalf("%d %s", rec.Code, rec.Body.String()[:200])
	}
	rec = do(h, "GET", "/api/runs?status=ERROR&days=60", "")
	if !strings.Contains(rec.Body.String(), "S0C7") {
		t.Fatal("la lista de errores debería tener el S0C7")
	}
}

func TestSLA(t *testing.T) {
	h := newServer(t, false)
	if rec := do(h, "PUT", "/api/slas/nuevo01", `{"fin_antes_de":"25:00"}`); rec.Code != 400 {
		t.Fatalf("hora inválida: %d", rec.Code)
	}
	if rec := do(h, "PUT", "/api/slas/nuevo01", `{"fin_antes_de":"05:30","duracion_max_min":20}`); rec.Code != 200 || !strings.Contains(rec.Body.String(), "NUEVO01") {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "DELETE", "/api/slas/NUEVO01", ""); rec.Code != 204 {
		t.Fatalf("delete: %d", rec.Code)
	}
	if rec := do(h, "DELETE", "/api/slas/NUEVO01", ""); rec.Code != 404 {
		t.Fatalf("delete 2: %d", rec.Code)
	}
}

func TestSoloLectura(t *testing.T) {
	h := newServer(t, true)
	if rec := do(h, "POST", "/api/ingest", "x"); rec.Code != 403 {
		t.Fatalf("ingest: %d", rec.Code)
	}
	if rec := do(h, "PUT", "/api/slas/X", "{}"); rec.Code != 403 {
		t.Fatalf("sla: %d", rec.Code)
	}
	if rec := do(h, "GET", "/api/dashboard", ""); rec.Code != 200 {
		t.Fatalf("dashboard: %d", rec.Code)
	}
}
