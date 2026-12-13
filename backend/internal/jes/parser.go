// Package jes extrae las corridas de los listados de salida de JES2 (JESMSGLG, JESJCL,
// JESYSMSG y SYSOUT) o de un CSV exportado del planificador (Control-M, TWS, etc.).
//
// Las horas se guardan como "hora de pared" del mainframe, en UTC, sin convertir zona horaria:
// el tablero las muestra igual que en el listado.
package jes

import (
	"encoding/csv"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"batch-monitor/internal/model"
)

// Result es lo que se pudo extraer de un texto, más los problemas por job.
type Result struct {
	Runs   []model.Run `json:"corridas"`
	Errors []string    `json:"errores"`
}

var (
	prefixRe  = regexp.MustCompile(`^\s*(\d{2})\.(\d{2})\.(\d{2})\s+((?:JOB|J|STC|TSU)\d{5,7})\s+(.*)$`)
	dateRe    = regexp.MustCompile(`-{4}\s+[A-Z]+,\s+(\d{1,2})\s+([A-Z]{3})\s+(\d{4})\s+-{4}`)
	startRe   = regexp.MustCompile(`\$HASP373\s+(\S+)\s+STARTED`)
	endRe     = regexp.MustCompile(`\$HASP395\s+(\S+)\s+ENDED(?:\s+-\s+(?:RC=(\d+)|ABEND=(\S+)))?`)
	jclErrRe  = regexp.MustCompile(`IEFC452I|JOB NOT RUN - JCL ERROR|\$HASP396\s+\S+\s+TERMINATED`)
	abend450  = regexp.MustCompile(`IEF450I\s+\S+\s+(\S+)(?:\s+\S+)?\s+-\s+ABEND=(S\w{3})\s+(U\d{4})`)
	stepRC    = regexp.MustCompile(`IEF142I\s+\S+\s+(\S+)(?:\s+\S+)?\s+-\s+STEP WAS EXECUTED\s+-\s+COND CODE\s+(\d{4})`)
	stepAbend = regexp.MustCompile(`IEF472I\s+\S+\s+(\S+)(?:\s+\S+)?\s+-\s+COMPLETION CODE\s+-\s+SYSTEM=(\w{3})\s+USER=(\d{4})`)
	stepFlush = regexp.MustCompile(`IEF272I\s+\S+\s+(\S+)(?:\s+\S+)?\s+-\s+STEP WAS NOT EXECUTED`)
	execRe    = regexp.MustCompile(`^\s*\d+\s+//(\S+)\s+EXEC\s+PGM=([A-Z0-9#@$]+)`)
	natRe     = regexp.MustCompile(`\bNAT(\d{4})\b`)
)

var months = map[string]time.Month{
	"JAN": 1, "FEB": 2, "MAR": 3, "APR": 4, "MAY": 5, "JUN": 6,
	"JUL": 7, "AUG": 8, "SEP": 9, "OCT": 10, "NOV": 11, "DEC": 12,
}

// Parse detecta el formato (CSV o listado JES) y extrae las corridas.
func Parse(text string) Result {
	first := strings.TrimSpace(strings.SplitN(strings.TrimLeft(text, "\ufeff \r\n\t"), "\n", 2)[0])
	if strings.HasPrefix(strings.ToLower(first), "job,") || strings.HasPrefix(strings.ToLower(first), "job;") {
		return parseCSV(text)
	}
	return parseJES(text)
}

type builder struct {
	run      model.Run
	date     time.Time // fecha del encabezado "---- FRIDAY, 11 DEC 2026 ----"
	hasDate  bool
	dayShift int // cuántas veces cruzó la medianoche
	lastTOD  time.Duration
	seenTOD  bool
	first    time.Time
	last     time.Time
	started  bool
	ended    bool
	steps    []model.Step
	nat      map[string]bool
	execIdx  map[string]int // orden de los pasos en el JCL
}

func (b *builder) step(name string) *model.Step {
	for i := range b.steps {
		if b.steps[i].Name == name {
			return &b.steps[i]
		}
	}
	b.steps = append(b.steps, model.Step{Name: name})
	return &b.steps[len(b.steps)-1]
}

// at convierte la hora del renglón en fecha y hora, detectando el paso de la medianoche.
func (b *builder) at(h, m, s string) time.Time {
	hh, _ := strconv.Atoi(h)
	mm, _ := strconv.Atoi(m)
	ss, _ := strconv.Atoi(s)
	tod := time.Duration(hh)*time.Hour + time.Duration(mm)*time.Minute + time.Duration(ss)*time.Second
	if b.seenTOD && tod < b.lastTOD {
		b.dayShift++
	}
	b.lastTOD, b.seenTOD = tod, true
	return b.date.AddDate(0, 0, b.dayShift).Add(tod)
}

func parseJES(text string) Result {
	var res Result
	var cur *builder

	flush := func() {
		if cur == nil {
			return
		}
		run, err := cur.finish()
		if err != nil {
			res.Errors = append(res.Errors, err.Error())
		} else {
			res.Runs = append(res.Runs, run)
		}
		cur = nil
	}

	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if m := prefixRe.FindStringSubmatch(line); m != nil {
			jobid, msg := m[4], m[5]
			if cur == nil || cur.run.JobID != jobid {
				flush()
				cur = &builder{run: model.Run{JobID: jobid, Source: "jes"}, nat: map[string]bool{}, execIdx: map[string]int{}}
			}
			if d := dateRe.FindStringSubmatch(msg); d != nil {
				day, _ := strconv.Atoi(d[1])
				year, _ := strconv.Atoi(d[3])
				if mon, ok := months[d[2]]; ok {
					cur.date = time.Date(year, mon, day, 0, 0, 0, 0, time.UTC)
					cur.hasDate = true
				}
			}
			if !cur.hasDate {
				continue
			}
			t := cur.at(m[1], m[2], m[3])
			if cur.first.IsZero() {
				cur.first = t
			}
			cur.last = t
			if s := startRe.FindStringSubmatch(msg); s != nil {
				cur.run.Job, cur.run.Start, cur.started = s[1], t, true
			}
			if e := endRe.FindStringSubmatch(msg); e != nil {
				cur.run.Job, cur.run.End, cur.ended = e[1], t, true
				if e[2] != "" {
					rc, _ := strconv.Atoi(e[2])
					cur.run.MaxRC = max(cur.run.MaxRC, rc)
				}
				if e[3] != "" {
					cur.run.Abend = e[3]
				}
			}
			if a := abend450.FindStringSubmatch(msg); a != nil {
				st := cur.step(a[1])
				st.Executed, st.Abend = true, abendCode(strings.TrimPrefix(a[2], "S"), strings.TrimPrefix(a[3], "U"))
			}
			cur.common(msg)
			continue
		}
		if cur == nil {
			continue
		}
		// Renglones sin prefijo: JESJCL, JESYSMSG y SYSOUT del job actual.
		if m := execRe.FindStringSubmatch(line); m != nil {
			cur.step(m[1]).Program = m[2]
			if _, ok := cur.execIdx[m[1]]; !ok {
				cur.execIdx[m[1]] = len(cur.execIdx)
			}
		}
		if m := stepRC.FindStringSubmatch(line); m != nil {
			rc, _ := strconv.Atoi(m[2])
			st := cur.step(m[1])
			st.RC, st.Executed = &rc, true
		}
		if m := stepAbend.FindStringSubmatch(line); m != nil {
			st := cur.step(m[1])
			st.Executed, st.Abend = true, abendCode(m[2], m[3])
		}
		if m := stepFlush.FindStringSubmatch(line); m != nil {
			cur.step(m[1]).Executed = false
		}
		cur.common(line)
	}
	flush()
	return res
}

// common busca lo que puede aparecer en cualquier parte del listado.
func (b *builder) common(line string) {
	if jclErrRe.MatchString(line) {
		b.run.JCLError = true
	}
	for _, m := range natRe.FindAllStringSubmatch(line, -1) {
		b.nat["NAT"+m[1]] = true
	}
}

func abendCode(system, user string) string {
	if system != "000" {
		return "S" + system
	}
	return "U" + user
}

func (b *builder) finish() (model.Run, error) {
	r := b.run
	name := r.Job
	if name == "" {
		name = "?"
	}
	if !b.hasDate {
		return r, fmt.Errorf("%s (%s): falta el renglón con la fecha (---- DIA, dd MMM aaaa ----); incluí el JESMSGLG completo", name, r.JobID)
	}
	if r.Job == "" {
		return r, fmt.Errorf("%s: no se encontró el nombre del job ($HASP373 / $HASP395)", r.JobID)
	}
	if !b.ended && !r.JCLError {
		return r, fmt.Errorf("%s (%s): no terminó (falta $HASP395); ¿sigue en ejecución?", r.Job, r.JobID)
	}
	if !b.started {
		r.Start = b.first
	}
	if r.End.IsZero() {
		r.End = b.last
	}
	for _, st := range b.steps {
		if st.RC != nil {
			r.MaxRC = max(r.MaxRC, *st.RC)
		}
		if st.Abend != "" && r.Abend == "" {
			r.Abend = st.Abend
		}
	}
	// Los mensajes de abend pueden aparecer antes que el JCL: se ordena como en el JCL.
	sort.SliceStable(b.steps, func(i, j int) bool { return b.order(b.steps[i].Name) < b.order(b.steps[j].Name) })
	r.Steps = b.steps
	for code := range b.nat {
		r.NatErrors = append(r.NatErrors, code)
	}
	sort.Strings(r.NatErrors)
	r.Classify()
	return r, nil
}

// --- CSV del planificador ---

var timeLayouts = []string{"2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02T15:04:05", "2006-01-02T15:04", time.RFC3339}

func parseTime(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	for _, l := range timeLayouts {
		if t, err := time.Parse(l, s); err == nil {
			// hora de pared: se descarta la zona
			return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), 0, time.UTC), nil
		}
	}
	return time.Time{}, fmt.Errorf("fecha/hora %q inválida (usar aaaa-mm-dd hh:mm:ss)", s)
}

// parseCSV lee: job,jobid,inicio,fin,rc[,abend]. Acepta coma o punto y coma.
func parseCSV(text string) Result {
	var res Result
	cr := csv.NewReader(strings.NewReader(strings.TrimLeft(text, "\ufeff")))
	if strings.Contains(strings.SplitN(text, "\n", 2)[0], ";") {
		cr.Comma = ';'
	}
	cr.FieldsPerRecord = -1
	cr.TrimLeadingSpace = true
	rows, err := cr.ReadAll()
	if err != nil {
		res.Errors = append(res.Errors, "CSV inválido: "+err.Error())
		return res
	}
	col := map[string]int{}
	for i, h := range rows[0] {
		col[strings.ToLower(strings.TrimSpace(h))] = i
	}
	for _, need := range []string{"job", "jobid", "inicio", "fin", "rc"} {
		if _, ok := col[need]; !ok {
			res.Errors = append(res.Errors, "al CSV le falta la columna "+need+" (se espera: job,jobid,inicio,fin,rc[,abend])")
			return res
		}
	}
	get := func(row []string, name string) string {
		if i, ok := col[name]; ok && i < len(row) {
			return strings.TrimSpace(row[i])
		}
		return ""
	}
	for n, row := range rows[1:] {
		line := n + 2
		r := model.Run{Job: strings.ToUpper(get(row, "job")), JobID: strings.ToUpper(get(row, "jobid")), Source: "csv",
			Abend: strings.ToUpper(get(row, "abend"))}
		if r.Job == "" || r.JobID == "" {
			res.Errors = append(res.Errors, fmt.Sprintf("línea %d: faltan job o jobid", line))
			continue
		}
		var e1, e2 error
		r.Start, e1 = parseTime(get(row, "inicio"))
		r.End, e2 = parseTime(get(row, "fin"))
		if e1 != nil || e2 != nil {
			res.Errors = append(res.Errors, fmt.Sprintf("línea %d: %v", line, firstErr(e1, e2)))
			continue
		}
		if rc := get(row, "rc"); rc != "" {
			if r.MaxRC, err = strconv.Atoi(rc); err != nil {
				res.Errors = append(res.Errors, fmt.Sprintf("línea %d: rc %q no es un número", line, rc))
				continue
			}
		}
		if r.End.Before(r.Start) {
			res.Errors = append(res.Errors, fmt.Sprintf("línea %d: el fin es anterior al inicio", line))
			continue
		}
		r.Classify()
		res.Runs = append(res.Runs, r)
	}
	return res
}

func firstErr(errs ...error) error {
	for _, e := range errs {
		if e != nil {
			return e
		}
	}
	return nil
}

func (b *builder) order(step string) int {
	if i, ok := b.execIdx[step]; ok {
		return i
	}
	return len(b.execIdx) + 1000
}
