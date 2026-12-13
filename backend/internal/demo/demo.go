// Package demo genera corridas ficticias para probar el tablero sin datos reales.
// Los nombres de jobs, aplicativos y responsables son inventados.
package demo

import (
	"fmt"
	"math/rand/v2"
	"time"

	"batch-monitor/internal/model"
)

type jobDef struct {
	name, app, owner string
	startH, startM   int
	baseMin          float64 // duración típica en minutos
	errProb          float64
	warnProb         float64
	endBy            string
	maxMin           int
	critical         bool
	slowdown         bool // se vuelve más lento en los últimos días
	abends           []string
	steps            []string
}

var jobs = []jobDef{
	{"CTDIA010", "Contabilidad", "Equipo Contable", 22, 0, 32, 0.02, 0.15, "23:30", 60, true, false, []string{"S0C7"}, []string{"NATBATCH", "SORT", "NATBATCH"}},
	{"CTDIA020", "Contabilidad", "Equipo Contable", 23, 0, 18, 0.01, 0.05, "00:30", 45, true, false, []string{"SB37"}, []string{"NATBATCH", "IEBGENER"}},
	{"CTMEN900", "Contabilidad", "Equipo Contable", 1, 0, 55, 0.03, 0.10, "03:00", 120, false, false, []string{"S322"}, []string{"NATBATCH", "SORT", "NATBATCH", "IEBGENER"}},
	{"PRSTM100", "Préstamos", "Equipo Préstamos", 23, 50, 38, 0.06, 0.05, "01:30", 75, true, false, []string{"S0C7", "NAT3145"}, []string{"IEFBR14", "NATBATCH", "NATBATCH"}},
	{"PRSTM110", "Préstamos", "Equipo Préstamos", 0, 40, 12, 0.02, 0.10, "02:00", 30, false, false, []string{"NAT3009"}, []string{"NATBATCH"}},
	{"TJCIE200", "Tarjetas", "Equipo Tarjetas", 2, 0, 46, 0.03, 0.08, "04:30", 90, true, true, []string{"S0C4", "NAT3148"}, []string{"NATBATCH", "SORT", "NATBATCH"}},
	{"TJCIE210", "Tarjetas", "Equipo Tarjetas", 3, 0, 21, 0.01, 0.05, "05:00", 45, false, false, []string{"SE37"}, []string{"NATBATCH", "IEBGENER"}},
	{"IMPRE300", "Impuestos", "Equipo Impuestos", 4, 0, 27, 0.04, 0.12, "06:00", 60, true, false, []string{"S806", "NAT0082"}, []string{"NATBATCH", "SORT"}},
	{"IMPRE310", "Impuestos", "Equipo Impuestos", 4, 40, 9, 0.01, 0.05, "06:00", 30, false, false, []string{"S913"}, []string{"IEBGENER", "NATBATCH"}},
	{"RGINF500", "Regulatorio", "Equipo Regulatorio", 5, 0, 64, 0.02, 0.10, "07:30", 120, true, false, []string{"U4038", "SB37"}, []string{"NATBATCH", "SORT", "NATBATCH", "IEBGENER"}},
	{"RGINF510", "Regulatorio", "Equipo Regulatorio", 6, 15, 14, 0.01, 0.05, "07:30", 30, false, false, []string{"S0C7"}, []string{"NATBATCH"}},
	{"BKPAD999", "Infraestructura", "Soporte", 20, 0, 75, 0.01, 0.02, "21:45", 150, false, false, []string{"SB37"}, []string{"ADARUN", "IEBGENER"}},
}

// Generate devuelve días de corridas que terminan ayer (respecto de now), y los SLA.
func Generate(now time.Time, days int) ([]model.Run, []model.SLA) {
	rng := rand.New(rand.NewPCG(2026, 12))
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	var runs []model.Run
	jobNum := 1000
	for d := days; d >= 1; d-- {
		day := today.AddDate(0, 0, -d)
		for _, j := range jobs {
			jobNum++
			start := day.Add(time.Duration(j.startH)*time.Hour + time.Duration(j.startM)*time.Minute +
				time.Duration(rng.IntN(240))*time.Second)
			mult := 0.85 + rng.Float64()*0.3
			if day.Weekday() == time.Monday {
				mult += 0.25 // los lunes procesan el fin de semana
			}
			if j.slowdown && d <= 12 {
				mult += float64(13-d) * 0.08 // crece el volumen: cada día un poco más lento
			}
			dur := time.Duration(j.baseMin*mult*60) * time.Second

			r := model.Run{Job: j.name, JobID: fmt.Sprintf("JOB%05d", jobNum%100000), Start: start, Source: "demo"}
			roll := rng.Float64()
			failAt := -1
			switch {
			case roll < j.errProb:
				failAt = rng.IntN(len(j.steps))
				code := j.abends[rng.IntN(len(j.abends))]
				if len(code) > 3 && code[:3] == "NAT" {
					r.NatErrors = []string{code}
					r.MaxRC = 8 // error de Natural sin abend del sistema: el paso termina con RC alto
				} else {
					r.Abend = code
					if j.steps[failAt] == "NATBATCH" {
						r.NatErrors = []string{"NAT0954"}
					}
				}
				dur = time.Duration(float64(dur) * (0.3 + rng.Float64()*0.5))
			case roll < j.errProb+j.warnProb:
				r.MaxRC = 4
			}
			r.End = start.Add(dur)
			for i, pgm := range j.steps {
				st := model.Step{Name: fmt.Sprintf("PASO%03d", (i+1)*10), Program: pgm}
				switch {
				case failAt >= 0 && i == failAt:
					st.Executed, st.Abend = true, r.Abend
					if r.Abend == "" {
						rc := r.MaxRC
						st.RC = &rc
					}
				case failAt >= 0 && i > failAt:
					st.Executed = false
				default:
					rc := 0
					if r.MaxRC == 4 && i == len(j.steps)-1 {
						rc = 4
					}
					st.Executed, st.RC = true, &rc
				}
				r.Steps = append(r.Steps, st)
			}
			r.Classify()
			runs = append(runs, r)
		}
	}
	var slas []model.SLA
	for _, j := range jobs {
		slas = append(slas, model.SLA{Job: j.name, App: j.app, Owner: j.owner, EndBy: j.endBy, MaxMinutes: j.maxMin, Critical: j.critical})
	}
	return runs, slas
}
