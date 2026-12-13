package jes

import (
	"os"
	"strings"
	"testing"
	"time"

	"batch-monitor/internal/model"
)

func TestListadoJES(t *testing.T) {
	data, err := os.ReadFile("../../../samples/jes-ejemplo.txt")
	if err != nil {
		t.Fatal(err)
	}
	res := Parse(string(data))
	if len(res.Errors) != 0 || len(res.Runs) != 2 {
		t.Fatalf("errores=%v corridas=%d", res.Errors, len(res.Runs))
	}

	ok := res.Runs[0]
	if ok.Job != "CTDIA010" || ok.JobID != "JOB04711" || ok.MaxRC != 4 || ok.Status != model.StatusWarn {
		t.Fatalf("CTDIA010: %+v", ok)
	}
	if want := time.Date(2026, 12, 11, 22, 10, 5, 0, time.UTC); !ok.Start.Equal(want) {
		t.Fatalf("inicio = %v", ok.Start)
	}
	if ok.DurationSec != 31*60+32 {
		t.Fatalf("duración = %d", ok.DurationSec)
	}
	if len(ok.Steps) != 3 || ok.Steps[0].Program != "NATBATCH" || ok.Steps[1].Program != "SORT" || *ok.Steps[1].RC != 4 {
		t.Fatalf("pasos: %+v", ok.Steps)
	}

	ab := res.Runs[1]
	if ab.Job != "PRSTM100" || ab.Abend != "S0C7" || ab.Status != model.StatusError {
		t.Fatalf("PRSTM100: %+v", ab)
	}
	// cruzó la medianoche
	if want := time.Date(2026, 12, 12, 0, 32, 49, 0, time.UTC); !ab.End.Equal(want) {
		t.Fatalf("fin = %v", ab.End)
	}
	if strings.Join(ab.NatErrors, ",") != "NAT0954" {
		t.Fatalf("NAT: %v", ab.NatErrors)
	}
	if ab.Steps[1].Abend != "S0C7" || ab.Steps[2].Executed {
		t.Fatalf("pasos: %+v", ab.Steps)
	}
	if ab.ID != "JOB04790-20261211" {
		t.Fatalf("id = %s", ab.ID)
	}
}

func TestJobSinTerminar(t *testing.T) {
	res := Parse(" 10.00.00 JOB00001 ---- MONDAY,    07 DEC 2026 ----\n 10.00.01 JOB00001  $HASP373 XX STARTED - INIT 1\n")
	if len(res.Runs) != 0 || len(res.Errors) != 1 || !strings.Contains(res.Errors[0], "no terminó") {
		t.Fatalf("%+v", res)
	}
}

func TestErrorDeJCL(t *testing.T) {
	res := Parse(` 10.00.00 JOB00002 ---- MONDAY,    07 DEC 2026 ----
 10.00.00 JOB00002  IEFC452I CTMAL001 - JOB NOT RUN - JCL ERROR
 10.00.00 JOB00002  $HASP396 CTMAL001 TERMINATED
`)
	if len(res.Errors) != 1 || !strings.Contains(res.Errors[0], "nombre del job") {
		// sin $HASP373/$HASP395 no hay nombre: se informa
		t.Fatalf("%+v", res)
	}
}

func TestCSV(t *testing.T) {
	res := Parse("job;jobid;inicio;fin;rc;abend\nCTDIA010;JOB00010;2026-12-10 22:00:00;2026-12-10 22:30:00;0;\nPRSTM100;JOB00011;2026-12-10 23:00;2026-12-11 00:10;0;U4038\nMAL;;x;y;0;\n")
	if len(res.Runs) != 2 || len(res.Errors) != 1 {
		t.Fatalf("%+v", res)
	}
	if res.Runs[0].Status != model.StatusOK || res.Runs[0].DurationSec != 1800 {
		t.Fatalf("%+v", res.Runs[0])
	}
	if res.Runs[1].Status != model.StatusError || res.Runs[1].Abend != "U4038" {
		t.Fatalf("%+v", res.Runs[1])
	}
}

func TestSLA(t *testing.T) {
	start := time.Date(2026, 12, 11, 22, 0, 0, 0, time.UTC)
	r := model.Run{Start: start, End: start.Add(9 * time.Hour), DurationSec: 9 * 3600}
	if br, why := (model.SLA{EndBy: "06:00"}).Breach(r); !br || !strings.Contains(why, "06:00") {
		t.Fatalf("debería incumplir: %v %s", br, why)
	}
	r.End = start.Add(7 * time.Hour)
	if br, _ := (model.SLA{EndBy: "06:00"}).Breach(r); br {
		t.Fatal("terminó 05:00, no incumple")
	}
	if br, _ := (model.SLA{MaxMinutes: 60}).Breach(r); !br {
		t.Fatal("debería superar la duración")
	}
}
