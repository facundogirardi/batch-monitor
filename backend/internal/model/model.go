// Package model define las corridas batch y los SLA.
package model

import "time"

// Estados de una corrida.
const (
	StatusOK    = "OK"    // RC 0
	StatusWarn  = "WARN"  // RC 1 a 7 (típicamente 4: advertencia)
	StatusError = "ERROR" // RC >= 8, abend o error de JCL
)

// Step es un paso (EXEC) del job.
type Step struct {
	Name     string `json:"paso"`
	Program  string `json:"programa,omitempty"`
	RC       *int   `json:"rc,omitempty"`
	Abend    string `json:"abend,omitempty"`
	Executed bool   `json:"ejecutado"`
}

// Run es una corrida de un job.
type Run struct {
	ID          string    `json:"id"` // JOBID + fecha de inicio: los JOBID se reciclan
	Job         string    `json:"job"`
	JobID       string    `json:"jobid"`
	Start       time.Time `json:"inicio"`
	End         time.Time `json:"fin"`
	DurationSec int       `json:"duracion_seg"`
	MaxRC       int       `json:"rc_max"`
	Abend       string    `json:"abend,omitempty"`
	JCLError    bool      `json:"error_jcl,omitempty"`
	NatErrors   []string  `json:"errores_natural,omitempty"`
	Steps       []Step    `json:"pasos,omitempty"`
	Status      string    `json:"estado"`
	Source      string    `json:"origen"` // jes | csv | demo
}

// Classify calcula el estado a partir del RC, el abend y el error de JCL.
func (r *Run) Classify() {
	switch {
	case r.Abend != "" || r.JCLError || r.MaxRC >= 8:
		r.Status = StatusError
	case r.MaxRC > 0:
		r.Status = StatusWarn
	default:
		r.Status = StatusOK
	}
	if !r.End.IsZero() && !r.Start.IsZero() {
		r.DurationSec = int(r.End.Sub(r.Start).Seconds())
	}
	r.ID = r.JobID + "-" + r.Start.Format("20060102")
}

// SLA es el compromiso de un job: hora límite de fin y/o duración máxima.
type SLA struct {
	Job        string `json:"job"`
	App        string `json:"aplicativo,omitempty"`
	Owner      string `json:"responsable,omitempty"`
	EndBy      string `json:"fin_antes_de,omitempty"` // "06:00": hora límite (la primera después del inicio)
	MaxMinutes int    `json:"duracion_max_min,omitempty"`
	Critical   bool   `json:"critico,omitempty"`
}

// Breach dice si la corrida incumplió el SLA y por qué.
func (s SLA) Breach(r Run) (bool, string) {
	if r.End.IsZero() {
		return false, ""
	}
	if s.MaxMinutes > 0 && r.DurationSec > s.MaxMinutes*60 {
		return true, "superó la duración máxima"
	}
	if s.EndBy != "" {
		t, err := time.Parse("15:04", s.EndBy)
		if err == nil {
			y, m, d := r.Start.Date()
			deadline := time.Date(y, m, d, t.Hour(), t.Minute(), 0, 0, r.Start.Location())
			if deadline.Before(r.Start) {
				deadline = deadline.Add(24 * time.Hour) // ventana batch que cruza la medianoche
			}
			if r.End.After(deadline) {
				return true, "terminó después de las " + s.EndBy
			}
		}
	}
	return false, ""
}
