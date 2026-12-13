// Package stats calcula el tablero: resumen por job, abends, SLA y tendencias de duración.
package stats

import (
	"sort"
	"strings"
	"time"

	"batch-monitor/internal/model"
)

// RunView es una corrida con su evaluación de SLA.
type RunView struct {
	model.Run
	SLABreach bool   `json:"sla_incumplido"`
	SLAReason string `json:"sla_motivo,omitempty"`
}

// JobSummary resume un job en la ventana pedida.
type JobSummary struct {
	Job         string     `json:"job"`
	App         string     `json:"aplicativo,omitempty"`
	Critical    bool       `json:"critico,omitempty"`
	Runs        int        `json:"corridas"`
	OK          int        `json:"ok"`
	Warn        int        `json:"advertencias"`
	Errors      int        `json:"errores"`
	SLABreaches int        `json:"sla_incumplidos"`
	AvgSec      int        `json:"duracion_prom_seg"`
	P90Sec      int        `json:"duracion_p90_seg"`
	TrendPct    *float64   `json:"tendencia_pct,omitempty"` // últimas 3 corridas vs. el resto
	Last        *RunView   `json:"ultima,omitempty"`
	SLA         *model.SLA `json:"sla,omitempty"`
}

// AbendCount cuenta un código de error en la ventana.
type AbendCount struct {
	Code        string    `json:"codigo"`
	Kind        string    `json:"tipo"` // sistema | usuario | natural
	Description string    `json:"descripcion,omitempty"`
	Count       int       `json:"veces"`
	Jobs        []string  `json:"jobs"`
	Last        time.Time `json:"ultima"`
}

// KPIs son los totales de la ventana.
type KPIs struct {
	Runs        int `json:"corridas"`
	OK          int `json:"ok"`
	Warn        int `json:"advertencias"`
	Errors      int `json:"errores"`
	SLABreaches int `json:"sla_incumplidos"`
	Jobs        int `json:"jobs"`
}

// Dashboard es todo lo que muestra la pantalla principal.
type Dashboard struct {
	AsOf   time.Time    `json:"al"`
	From   time.Time    `json:"desde"`
	Days   int          `json:"dias"`
	KPIs   KPIs         `json:"kpis"`
	Jobs   []JobSummary `json:"jobs"`
	Abends []AbendCount `json:"abends"`
	Apps   []string     `json:"aplicativos"`
}

// SlowdownPct: a partir de cuánto se marca que un job "se está volviendo lento".
const SlowdownPct = 20.0

// AsOf es la fecha de referencia: la última corrida cargada (no "ahora"), para que el
// tablero tenga sentido aunque los datos sean de días anteriores.
func AsOf(runs []model.Run) time.Time {
	var t time.Time
	for _, r := range runs {
		if r.Start.After(t) {
			t = r.Start
		}
	}
	if t.IsZero() {
		t = time.Now().UTC()
	}
	return t
}

func slaIndex(slas []model.SLA) map[string]model.SLA {
	m := make(map[string]model.SLA, len(slas))
	for _, s := range slas {
		m[s.Job] = s
	}
	return m
}

// View evalúa el SLA de una corrida.
func View(r model.Run, sla map[string]model.SLA) RunView {
	v := RunView{Run: r}
	if s, ok := sla[r.Job]; ok {
		v.SLABreach, v.SLAReason = s.Breach(r)
	}
	return v
}

// Window filtra las corridas de los últimos days días (respecto de AsOf), y opcionalmente por aplicativo.
func Window(runs []model.Run, slas []model.SLA, days int, app string) (from, asOf time.Time, out []model.Run) {
	asOf = AsOf(runs)
	from = asOf.Truncate(24*time.Hour).AddDate(0, 0, -(days - 1))
	idx := slaIndex(slas)
	for _, r := range runs {
		if r.Start.Before(from) {
			continue
		}
		if app != "" && !strings.EqualFold(idx[r.Job].App, app) {
			continue
		}
		out = append(out, r)
	}
	return from, asOf, out
}

// Build arma el tablero.
func Build(all []model.Run, slas []model.SLA, days int, app string) Dashboard {
	from, asOf, runs := Window(all, slas, days, app)
	idx := slaIndex(slas)
	d := Dashboard{AsOf: asOf, From: from, Days: days, Jobs: []JobSummary{}, Abends: []AbendCount{}}

	apps := map[string]bool{}
	for _, s := range slas {
		if s.App != "" {
			apps[s.App] = true
		}
	}
	for a := range apps {
		d.Apps = append(d.Apps, a)
	}
	sort.Strings(d.Apps)

	byJob := map[string][]model.Run{}
	abends := map[string]*AbendCount{}
	count := func(code, job string, at time.Time) {
		a, ok := abends[code]
		if !ok {
			a = &AbendCount{Code: code, Kind: Kind(code), Description: Describe(code)}
			abends[code] = a
		}
		a.Count++
		if !contains(a.Jobs, job) {
			a.Jobs = append(a.Jobs, job)
		}
		if at.After(a.Last) {
			a.Last = at
		}
	}
	for _, r := range runs {
		byJob[r.Job] = append(byJob[r.Job], r)
		v := View(r, idx)
		d.KPIs.Runs++
		switch r.Status {
		case model.StatusOK:
			d.KPIs.OK++
		case model.StatusWarn:
			d.KPIs.Warn++
		default:
			d.KPIs.Errors++
		}
		if v.SLABreach {
			d.KPIs.SLABreaches++
		}
		if r.Abend != "" {
			count(r.Abend, r.Job, r.Start)
		}
		if r.JCLError {
			count("JCL ERROR", r.Job, r.Start)
		}
		for _, n := range r.NatErrors {
			count(n, r.Job, r.Start)
		}
	}
	d.KPIs.Jobs = len(byJob)

	for job, list := range byJob {
		d.Jobs = append(d.Jobs, Summarize(job, list, idx))
	}
	sort.Slice(d.Jobs, func(i, j int) bool {
		a, b := d.Jobs[i], d.Jobs[j]
		if sa, sb := severity(a), severity(b); sa != sb {
			return sa > sb
		}
		return a.Job < b.Job
	})
	for _, a := range abends {
		sort.Strings(a.Jobs)
		d.Abends = append(d.Abends, *a)
	}
	sort.Slice(d.Abends, func(i, j int) bool {
		a, b := d.Abends[i], d.Abends[j]
		return a.Count > b.Count || (a.Count == b.Count && a.Code < b.Code)
	})
	return d
}

// severity ordena el tablero: primero lo que hay que mirar.
func severity(j JobSummary) int {
	s := 0
	if j.Last != nil {
		switch j.Last.Status {
		case model.StatusError:
			s += 100
		case model.StatusWarn:
			s += 10
		}
		if j.Last.SLABreach {
			s += 50
		}
	}
	if j.TrendPct != nil && *j.TrendPct >= SlowdownPct {
		s += 5
	}
	return s
}

// Summarize resume las corridas de un job (ordenadas por inicio).
func Summarize(job string, runs []model.Run, sla map[string]model.SLA) JobSummary {
	js := JobSummary{Job: job, Runs: len(runs)}
	if s, ok := sla[job]; ok {
		s := s
		js.SLA, js.App, js.Critical = &s, s.App, s.Critical
	}
	var durs []int
	for _, r := range runs {
		switch r.Status {
		case model.StatusOK:
			js.OK++
		case model.StatusWarn:
			js.Warn++
		default:
			js.Errors++
		}
		if v := View(r, sla); v.SLABreach {
			js.SLABreaches++
		}
		durs = append(durs, r.DurationSec)
	}
	if len(runs) > 0 {
		last := View(runs[len(runs)-1], sla)
		js.Last = &last
		js.AvgSec = avg(durs)
		sorted := append([]int(nil), durs...)
		sort.Ints(sorted)
		js.P90Sec = sorted[min(len(sorted)-1, (len(sorted)*9)/10)]
	}
	// Tendencia: promedio de las últimas 3 corridas contra el promedio de las anteriores.
	if len(durs) >= 6 {
		recent, before := avg(durs[len(durs)-3:]), avg(durs[:len(durs)-3])
		if before > 0 {
			pct := float64(recent-before) * 100 / float64(before)
			pct = float64(int(pct*10)) / 10
			js.TrendPct = &pct
		}
	}
	return js
}

// JobRuns devuelve las corridas de un job en la ventana, la más reciente primero.
func JobRuns(all []model.Run, slas []model.SLA, job string, days int) []RunView {
	_, _, runs := Window(all, slas, days, "")
	idx := slaIndex(slas)
	out := []RunView{}
	for i := len(runs) - 1; i >= 0; i-- {
		if strings.EqualFold(runs[i].Job, job) {
			out = append(out, View(runs[i], idx))
		}
	}
	return out
}

func avg(v []int) int {
	if len(v) == 0 {
		return 0
	}
	t := 0
	for _, x := range v {
		t += x
	}
	return t / len(v)
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}
