// Package api expone el tablero por HTTP y sirve el front compilado.
package api

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"batch-monitor/internal/jes"
	"batch-monitor/internal/model"
	"batch-monitor/internal/stats"
	"batch-monitor/internal/store"
)

// MaxUpload es el tamaño máximo de un listado a cargar.
const MaxUpload = 20 << 20

// Server agrupa las dependencias de los handlers.
type Server struct {
	Store    *store.Store
	ReadOnly bool // demo pública: no se puede cargar ni editar
}

// Handler arma las rutas. staticDir vacío: solo API.
func (s *Server) Handler(staticDir string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok")) })
	mux.HandleFunc("GET /api/config", s.config)
	mux.HandleFunc("GET /api/dashboard", s.dashboard)
	mux.HandleFunc("GET /api/runs", s.runs)
	mux.HandleFunc("GET /api/jobs/{job}/runs", s.jobRuns)
	mux.HandleFunc("GET /api/slas", s.slas)
	mux.HandleFunc("PUT /api/slas/{job}", s.writable(s.putSLA))
	mux.HandleFunc("DELETE /api/slas/{job}", s.writable(s.deleteSLA))
	mux.HandleFunc("POST /api/ingest", s.writable(s.ingest))
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) { fail(w, http.StatusNotFound, "ruta inexistente") })
	if staticDir != "" {
		mux.Handle("/", spa(staticDir))
	}
	return secure(mux)
}

func (s *Server) writable(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.ReadOnly {
			fail(w, http.StatusForbidden, "esta instancia es de solo lectura (demo)")
			return
		}
		h(w, r)
	}
}

func (s *Server) config(w http.ResponseWriter, _ *http.Request) {
	reply(w, map[string]any{"solo_lectura": s.ReadOnly, "umbral_lentitud_pct": stats.SlowdownPct})
}

func days(r *http.Request, def int) int {
	n, err := strconv.Atoi(r.URL.Query().Get("days"))
	if err != nil || n < 1 {
		return def
	}
	return min(n, 366)
}

func (s *Server) dashboard(w http.ResponseWriter, r *http.Request) {
	reply(w, stats.Build(s.Store.Runs(), s.Store.SLAs(), days(r, 30), r.URL.Query().Get("app")))
}

func (s *Server) jobRuns(w http.ResponseWriter, r *http.Request) {
	job := strings.ToUpper(r.PathValue("job"))
	all, slas := s.Store.Runs(), s.Store.SLAs()
	list := stats.JobRuns(all, slas, job, days(r, 60))
	var sla *model.SLA
	for _, x := range slas {
		if x.Job == job {
			x := x
			sla = &x
		}
	}
	reply(w, map[string]any{"job": job, "sla": sla, "corridas": list})
}

// runs lista corridas con filtros: days, status (OK|WARN|ERROR|SLA), job (prefijo), app.
func (s *Server) runs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	slas := s.Store.SLAs()
	_, _, runs := stats.Window(s.Store.Runs(), slas, days(r, 7), q.Get("app"))
	idx := map[string]model.SLA{}
	for _, x := range slas {
		idx[x.Job] = x
	}
	status, prefix := strings.ToUpper(q.Get("status")), strings.ToUpper(q.Get("job"))
	out := []stats.RunView{}
	for i := len(runs) - 1; i >= 0 && len(out) < 1000; i-- {
		v := stats.View(runs[i], idx)
		if prefix != "" && !strings.HasPrefix(v.Job, prefix) {
			continue
		}
		if status == "SLA" && !v.SLABreach || status != "" && status != "SLA" && v.Status != status {
			continue
		}
		out = append(out, v)
	}
	reply(w, out)
}

func (s *Server) slas(w http.ResponseWriter, _ *http.Request) { reply(w, s.Store.SLAs()) }

func (s *Server) putSLA(w http.ResponseWriter, r *http.Request) {
	var sla model.SLA
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&sla); err != nil {
		fail(w, http.StatusBadRequest, "JSON inválido")
		return
	}
	sla.Job = r.PathValue("job")
	if sla.EndBy != "" && !validHHMM(sla.EndBy) {
		fail(w, http.StatusBadRequest, "fin_antes_de debe tener el formato HH:MM")
		return
	}
	if sla.MaxMinutes < 0 {
		fail(w, http.StatusBadRequest, "la duración máxima no puede ser negativa")
		return
	}
	if err := s.Store.PutSLA(sla); err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	reply(w, s.Store.SLAs())
}

func (s *Server) deleteSLA(w http.ResponseWriter, r *http.Request) {
	ok, err := s.Store.DeleteSLA(r.PathValue("job"))
	if err != nil {
		fail(w, http.StatusInternalServerError, "no se pudo guardar")
		return
	}
	if !ok {
		fail(w, http.StatusNotFound, "ese job no tiene SLA")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ingest recibe un listado JES o un CSV, como texto plano o como archivo (multipart, campo "archivo").
func (s *Server) ingest(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, MaxUpload)
	var text []byte
	var err error
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		f, _, ferr := r.FormFile("archivo")
		if ferr != nil {
			fail(w, http.StatusBadRequest, "falta el archivo (campo 'archivo')")
			return
		}
		defer f.Close()
		text, err = io.ReadAll(f)
	} else {
		text, err = io.ReadAll(r.Body)
	}
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			fail(w, http.StatusRequestEntityTooLarge, "el archivo supera los 20 MB: partilo en varios")
			return
		}
		fail(w, http.StatusBadRequest, "no se pudo leer el contenido")
		return
	}
	res := jes.Parse(string(text))
	added, updated, err := s.Store.Upsert(res.Runs)
	if err != nil {
		slog.Error("no se pudo guardar", "err", err)
		fail(w, http.StatusInternalServerError, "no se pudo guardar")
		return
	}
	if res.Errors == nil {
		res.Errors = []string{}
	}
	jobs := []string{}
	for _, r := range res.Runs {
		jobs = append(jobs, r.Job+" "+r.JobID+" ("+r.Status+")")
	}
	reply(w, map[string]any{"agregadas": added, "actualizadas": updated, "corridas": jobs, "errores": res.Errors})
}

func validHHMM(s string) bool {
	if len(s) != 5 || s[2] != ':' {
		return false
	}
	h, e1 := strconv.Atoi(s[:2])
	m, e2 := strconv.Atoi(s[3:])
	return e1 == nil && e2 == nil && h >= 0 && h < 24 && m >= 0 && m < 60
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Error("respuesta", "err", err)
	}
}

func fail(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func secure(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:")
		h.ServeHTTP(w, r)
	})
}

// spa sirve los archivos del front y, para cualquier otra ruta, index.html.
func spa(dir string) http.Handler {
	fs := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := filepath.Join(dir, filepath.Clean("/"+r.URL.Path))
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			fs.ServeHTTP(w, r)
			return
		}
		http.ServeFile(w, r, filepath.Join(dir, "index.html"))
	})
}
