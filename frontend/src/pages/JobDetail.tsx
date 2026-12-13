import { Fragment, useEffect, useState } from "react";
import { api } from "../api";
import type { Run, SLA } from "../types";
import { fmtDateTime, fmtDuration, fmtTime } from "../format";
import { RunCause, SLABadge, StatusBadge } from "../components/Status";
import { DurationChart } from "../components/Charts";

interface Resp {
  job: string;
  sla: SLA | null;
  corridas: Run[];
}

export default function JobDetail({ job }: { job: string }) {
  const [days, setDays] = useState(60);
  const [data, setData] = useState<Resp | null>(null);
  const [open, setOpen] = useState<string | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    api.get<Resp>(`/api/jobs/${encodeURIComponent(job)}/runs?days=${days}`).then(setData).catch((e: Error) => setError(e.message));
  }, [job, days]);

  if (error) return <p className="error">{error}</p>;
  if (!data) return <p className="muted">Cargando…</p>;
  const runs = data.corridas;
  const avg = runs.length ? Math.round(runs.reduce((s, r) => s + r.duracion_seg, 0) / runs.length) : 0;
  const errors = runs.filter((r) => r.estado === "ERROR").length;
  const sla = data.sla;

  return (
    <section>
      <p><a href="#/">← Tablero</a></p>
      <div className="toolbar">
        <h1 className="mono">{data.job}</h1>
        <div className="segmented" role="group" aria-label="Período">
          {[30, 60, 90].map((p) => (
            <button key={p} className={p === days ? "seg active" : "seg"} onClick={() => setDays(p)}>{p} días</button>
          ))}
        </div>
      </div>
      <p className="muted">
        {sla ? (
          <>
            {sla.aplicativo ?? "Sin aplicativo"} · {sla.responsable ?? "sin responsable"}
            {sla.fin_antes_de && <> · debe terminar antes de las <strong>{sla.fin_antes_de}</strong></>}
            {sla.duracion_max_min ? <> · duración máxima <strong>{sla.duracion_max_min} min</strong></> : null}
            {sla.critico && <span className="tag">crítico</span>}
          </>
        ) : (
          <>Este job no tiene SLA. <a href="#/sla">Definir SLA →</a></>
        )}
      </p>

      <div className="card">
        <h2>Duración por corrida</h2>
        <p className="muted small">{runs.length} corridas · {errors} con error · promedio {fmtDuration(avg)}</p>
        <DurationChart runs={runs} avgSec={avg} slaMaxMin={sla?.duracion_max_min} />
      </div>

      <div className="card">
        <h2>Historial</h2>
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th>Inicio</th><th>Fin</th><th>JOBID</th><th>Estado</th><th>Resultado</th><th className="num">Duración</th><th></th>
              </tr>
            </thead>
            <tbody>
              {runs.map((r) => (
                <Fragment key={r.id}>
                  <tr>
                    <td>{fmtDateTime(r.inicio)}</td>
                    <td>{fmtTime(r.fin)}</td>
                    <td className="mono">{r.jobid}</td>
                    <td><StatusBadge status={r.estado} /> <SLABadge run={r} /></td>
                    <td><RunCause run={r} /></td>
                    <td className="num">{fmtDuration(r.duracion_seg)}</td>
                    <td>
                      {r.pasos?.length ? (
                        <button className="link" onClick={() => setOpen(open === r.id ? null : r.id)} aria-expanded={open === r.id}>
                          {open === r.id ? "Ocultar pasos" : "Ver pasos"}
                        </button>
                      ) : null}
                    </td>
                  </tr>
                  {open === r.id && (
                    <tr className="sub">
                      <td colSpan={7}>
                        {r.sla_incumplido && <p className="small">⏱ SLA incumplido: {r.sla_motivo}</p>}
                        <table className="inner">
                          <thead><tr><th>Paso</th><th>Programa</th><th>Resultado</th></tr></thead>
                          <tbody>
                            {r.pasos!.map((p) => (
                              <tr key={p.paso}>
                                <td className="mono">{p.paso}</td>
                                <td className="mono">{p.programa ?? "—"}</td>
                                <td className="mono">
                                  {!p.ejecutado ? "no se ejecutó (FLUSH)" : p.abend ? `ABEND ${p.abend}` : `RC ${String(p.rc ?? 0).padStart(4, "0")}`}
                                </td>
                              </tr>
                            ))}
                          </tbody>
                        </table>
                      </td>
                    </tr>
                  )}
                </Fragment>
              ))}
            </tbody>
          </table>
        </div>
      </div>
    </section>
  );
}
