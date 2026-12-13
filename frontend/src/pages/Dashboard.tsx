import { useEffect, useState } from "react";
import { api } from "../api";
import type { Dashboard as D, JobSummary } from "../types";
import { fmtDate, fmtDateTime, fmtDuration, fmtNum, fmtPct } from "../format";
import { RunCause, SLABadge, StatusBadge } from "../components/Status";
import { AbendChart } from "../components/Charts";

export const PERIODS = [7, 30, 90];

export default function Dashboard({ slowPct }: { slowPct: number }) {
  const [days, setDays] = useState(30);
  const [app, setApp] = useState("");
  const [data, setData] = useState<D | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    const q = new URLSearchParams({ days: String(days) });
    if (app) q.set("app", app);
    api.get<D>(`/api/dashboard?${q}`).then(setData).catch((e: Error) => setError(e.message));
  }, [days, app]);

  if (error) return <p className="error">{error}</p>;
  if (!data) return <p className="muted">Cargando…</p>;
  const k = data.kpis;

  return (
    <section>
      <div className="toolbar">
        <h1>Tablero batch</h1>
        <div className="toolbar-actions">
          <div className="segmented" role="group" aria-label="Período">
            {PERIODS.map((p) => (
              <button key={p} className={p === days ? "seg active" : "seg"} onClick={() => setDays(p)}>{p} días</button>
            ))}
          </div>
          <select value={app} onChange={(e) => setApp(e.target.value)} aria-label="Aplicativo">
            <option value="">Todos los aplicativos</option>
            {(data.aplicativos ?? []).map((a) => <option key={a}>{a}</option>)}
          </select>
        </div>
      </div>
      <p className="muted small">
        Del {fmtDate(data.desde)} al {fmtDate(data.al)} · última corrida cargada: {fmtDateTime(data.al)}
      </p>

      {k.corridas === 0 ? (
        <div className="card empty">
          <p>Todavía no hay corridas cargadas.</p>
          <a href="#/cargar">Cargá listados de JES o un CSV del planificador →</a>
        </div>
      ) : (
        <>
          <div className="kpis">
            <Kpi label="Corridas" value={k.corridas} sub={`${k.jobs} jobs`} />
            <Kpi label="OK" value={k.ok} sub={pct(k.ok, k.corridas)} />
            <Kpi label="Con advertencia" value={k.advertencias} sub={pct(k.advertencias, k.corridas)} icon="▲" />
            <Kpi label="Con error" value={k.errores} sub={pct(k.errores, k.corridas)} icon="✖" tone={k.errores ? "critical" : undefined} />
            <Kpi label="SLA incumplidos" value={k.sla_incumplidos} sub="fuera de horario o de duración" icon="⏱" tone={k.sla_incumplidos ? "serious" : undefined} />
          </div>

          <div className="grid-2">
            <div className="card">
              <h2>Jobs</h2>
              <p className="muted small">Primero lo que hay que mirar: error en la última corrida, SLA incumplido o tendencia a la lentitud (≥ {slowPct} %).</p>
              <JobsTable jobs={data.jobs} slowPct={slowPct} />
            </div>
            <div className="card">
              <h2>Abends y errores más frecuentes</h2>
              <p className="muted small">Pasá el mouse para ver la causa probable y los jobs afectados.</p>
              <AbendChart abends={data.abends} />
            </div>
          </div>
        </>
      )}
    </section>
  );
}

function pct(n: number, total: number) {
  return total ? `${((n * 100) / total).toLocaleString("es-AR", { maximumFractionDigits: 1 })} %` : "";
}

function Kpi({ label, value, sub, icon, tone }: { label: string; value: number; sub?: string; icon?: string; tone?: string }) {
  return (
    <div className={`kpi ${tone ? "kpi-" + tone : ""}`}>
      <div className="kpi-label">{icon && <span aria-hidden="true">{icon} </span>}{label}</div>
      <div className="kpi-value">{fmtNum(value)}</div>
      {sub && <div className="kpi-sub">{sub}</div>}
    </div>
  );
}

function JobsTable({ jobs, slowPct }: { jobs: JobSummary[]; slowPct: number }) {
  return (
    <div className="table-wrap">
      <table>
        <thead>
          <tr>
            <th>Job</th>
            <th>Última corrida</th>
            <th>Estado</th>
            <th className="num">Duración</th>
            <th className="num">Promedio</th>
            <th className="num">Tendencia</th>
            <th className="num">Errores</th>
            <th className="num">SLA</th>
          </tr>
        </thead>
        <tbody>
          {jobs.map((j) => {
            const slow = j.tendencia_pct !== undefined && j.tendencia_pct >= slowPct;
            return (
              <tr key={j.job} className="clickable" onClick={() => (location.hash = `#/job/${encodeURIComponent(j.job)}`)}>
                <td>
                  <a href={`#/job/${encodeURIComponent(j.job)}`} className="mono strong">{j.job}</a>
                  {j.critico && <span className="tag" title="Job crítico">crítico</span>}
                  <div className="muted small">{j.aplicativo ?? "sin aplicativo"}</div>
                </td>
                <td>{j.ultima && fmtDateTime(j.ultima.inicio)}</td>
                <td>
                  {j.ultima && (
                    <div className="stack">
                      <span><StatusBadge status={j.ultima.estado} /> <SLABadge run={j.ultima} /></span>
                      {j.ultima.estado !== "OK" && <span className="small"><RunCause run={j.ultima} /></span>}
                    </div>
                  )}
                </td>
                <td className="num">{j.ultima && fmtDuration(j.ultima.duracion_seg)}</td>
                <td className="num">{fmtDuration(j.duracion_prom_seg)}</td>
                <td className="num">
                  {j.tendencia_pct === undefined ? "—" : (
                    <span className={slow ? "trend-up" : undefined} title="Promedio de las últimas 3 corridas contra las anteriores">
                      {slow ? "▲ " : ""}{fmtPct(j.tendencia_pct)}
                    </span>
                  )}
                </td>
                <td className="num">{j.errores ? <strong>{j.errores}</strong> : 0} / {j.corridas}</td>
                <td className="num">{j.sla ? (j.sla_incumplidos ? <strong>{j.sla_incumplidos}</strong> : "0") : <span className="muted">sin SLA</span>}</td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}
