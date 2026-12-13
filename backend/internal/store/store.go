// Package store guarda corridas y SLA en un archivo JSON (o solo en memoria).
package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"batch-monitor/internal/model"
)

type data struct {
	Runs []model.Run `json:"corridas"`
	SLAs []model.SLA `json:"slas"`
}

// Store es seguro para uso concurrente.
type Store struct {
	mu   sync.RWMutex
	path string // vacío: solo memoria
	d    data
}

// Open abre (o crea) el archivo. Con path vacío los datos viven solo en memoria.
func Open(path string) (*Store, error) {
	s := &Store{path: path}
	if path == "" {
		return s, nil
	}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &s.d); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) save() error {
	if s.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	b, err := json.Marshal(s.d)
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// Empty dice si no hay corridas ni SLA.
func (s *Store) Empty() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.d.Runs) == 0 && len(s.d.SLAs) == 0
}

// Runs devuelve una copia de las corridas, ordenadas por inicio.
func (s *Store) Runs() []model.Run {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]model.Run(nil), s.d.Runs...)
}

// SLAs devuelve una copia de los SLA.
func (s *Store) SLAs() []model.SLA {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]model.SLA(nil), s.d.SLAs...)
}

// Upsert agrega corridas; si ya existe una con el mismo ID, la reemplaza.
func (s *Store) Upsert(runs []model.Run) (added, updated int, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := make(map[string]int, len(s.d.Runs))
	for i, r := range s.d.Runs {
		idx[r.ID] = i
	}
	for _, r := range runs {
		if i, ok := idx[r.ID]; ok {
			s.d.Runs[i] = r
			updated++
			continue
		}
		idx[r.ID] = len(s.d.Runs)
		s.d.Runs = append(s.d.Runs, r)
		added++
	}
	sort.SliceStable(s.d.Runs, func(i, j int) bool { return s.d.Runs[i].Start.Before(s.d.Runs[j].Start) })
	return added, updated, s.save()
}

// PutSLA crea o reemplaza el SLA de un job.
func (s *Store) PutSLA(sla model.SLA) error {
	sla.Job = strings.ToUpper(strings.TrimSpace(sla.Job))
	if sla.Job == "" {
		return errors.New("falta el nombre del job")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.d.SLAs {
		if s.d.SLAs[i].Job == sla.Job {
			s.d.SLAs[i] = sla
			return s.save()
		}
	}
	s.d.SLAs = append(s.d.SLAs, sla)
	sort.Slice(s.d.SLAs, func(i, j int) bool { return s.d.SLAs[i].Job < s.d.SLAs[j].Job })
	return s.save()
}

// DeleteSLA borra el SLA de un job. Devuelve false si no existía.
func (s *Store) DeleteSLA(job string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.d.SLAs {
		if s.d.SLAs[i].Job == strings.ToUpper(job) {
			s.d.SLAs = append(s.d.SLAs[:i], s.d.SLAs[i+1:]...)
			return true, s.save()
		}
	}
	return false, nil
}
