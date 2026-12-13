import { useEffect, useState } from "react";
import { api } from "../api";
import type { Run } from "../types";
import { fmtDateTime, fmtDuration } from "../format";
import { RunCause, SLABadge, StatusBadge } from "../components/Status";

const FILTERS = [
  { v: "", label: "Todas" },
  { v: "ERROR", label: "✖ Con error" },
  { v: "WARN", label: "▲ Con advertencia" },
  { v: "SLA", label: "⏱ SLA incumplido" },
];

export default function Runs() {
  const [days, setDays] = useState(7);
  const [status, setStatus] = useState("ERROR");
  const [job, setJob] = useState("");
  const [runs, setRuns] = useState<Run[] | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    const q = new URLSearchParams({ days: String(days), status, job });
    const t = setTimeout(() => api.get<Run[]>(`/api/runs?${q}`).then(setRuns).catch((e: Error) => setError(e.message)), 200);
    return () => clearTimeout(t);
  }, [days, status, job]);

  return (
    <section>
      <div className="toolbar">
        <h1>Corridas</h1>
        <div className="toolbar-actions">
          <div className="segmented" role="group" aria-label="Estado">
            {FILTERS.map((f) => (
              <button key={f.v} className={f.v === status ? "seg active" : "seg"} onClick={() => setStatus(f.v)}>{f.label}</button>
            ))}
          </div>
          <select value={days} onChange={(e) => setDays(Number(e.target.value))} aria-label="Período">
            {[1, 7, 30, 90].map((d) => <option key={d} value={d}>{d === 1 ? "Último día" : `Últimos ${d} días`}</option>)}
          </select>
          <input placeholder="Job (prefijo)…" value={job} onChange={(e) => setJob(e.target.value)} aria-label="Filtrar por job" />
        </div>
      </div>
      {error && <p className="error">{error}</p>}
      {!runs ? <p className="muted">Cargando…</p> : runs.length === 0 ? (
        <div className="card empty">No hay corridas con ese filtro. ✔</div>
      ) : (
        <div className="card table-wrap">
          <table>
            <thead>
              <tr><th>Inicio</th><th>Job</th><th>JOBID</th><th>Estado</th><th>Resultado</th><th className="num">Duración</th></tr>
            </thead>
            <tbody>
              {runs.map((r) => (
                <tr key={r.id}>
                  <td>{fmtDateTime(r.inicio)}</td>
                  <td><a className="mono strong" href={`#/job/${encodeURIComponent(r.job)}`}>{r.job}</a></td>
                  <td className="mono">{r.jobid}</td>
                  <td><StatusBadge status={r.estado} /> <SLABadge run={r} /></td>
                  <td><RunCause run={r} /></td>
                  <td className="num">{fmtDuration(r.duracion_seg)}</td>
                </tr>
              ))}
            </tbody>
          </table>
          {runs.length >= 1000 && <p className="muted small">Se muestran las 1.000 más recientes.</p>}
        </div>
      )}
    </section>
  );
}
