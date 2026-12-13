import { useEffect, useState } from "react";
import { api } from "../api";
import type { SLA } from "../types";

const EMPTY: SLA = { job: "", aplicativo: "", responsable: "", fin_antes_de: "", duracion_max_min: 0, critico: false };

export default function SLAs({ readOnly }: { readOnly: boolean }) {
  const [list, setList] = useState<SLA[]>([]);
  const [form, setForm] = useState<SLA>(EMPTY);
  const [editing, setEditing] = useState(false);
  const [error, setError] = useState("");

  const load = () => api.get<SLA[]>("/api/slas").then((l) => setList(l ?? [])).catch((e: Error) => setError(e.message));
  useEffect(() => { load(); }, []);

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setError("");
    try {
      const body = { ...form, duracion_max_min: Number(form.duracion_max_min) || 0 };
      setList(await api.put<SLA[]>(`/api/slas/${encodeURIComponent(form.job.trim())}`, body));
      setForm(EMPTY);
      setEditing(false);
    } catch (err) {
      setError((err as Error).message);
    }
  }

  async function remove(job: string) {
    if (!confirm(`¿Borrar el SLA de ${job}?`)) return;
    try {
      await api.del(`/api/slas/${encodeURIComponent(job)}`);
      load();
    } catch (err) {
      setError((err as Error).message);
    }
  }

  const set = (k: keyof SLA) => (e: React.ChangeEvent<HTMLInputElement>) =>
    setForm({ ...form, [k]: e.target.type === "checkbox" ? e.target.checked : e.target.value });

  return (
    <section>
      <h1>SLA por job</h1>
      <p className="muted">
        Un job incumple el SLA si termina después de la hora límite (la primera después de su inicio, así que una ventana
        que cruza la medianoche funciona) o si dura más que el máximo.
      </p>
      {!readOnly && (
        <form className="card form-row" onSubmit={save}>
          <label>Job<input required value={form.job} onChange={set("job")} disabled={editing} className="mono" maxLength={8} /></label>
          <label>Aplicativo<input value={form.aplicativo} onChange={set("aplicativo")} /></label>
          <label>Responsable<input value={form.responsable} onChange={set("responsable")} /></label>
          <label>Fin antes de<input type="time" value={form.fin_antes_de} onChange={set("fin_antes_de")} /></label>
          <label>Duración máx. (min)<input type="number" min={0} value={form.duracion_max_min ?? 0} onChange={set("duracion_max_min")} /></label>
          <label className="check"><input type="checkbox" checked={!!form.critico} onChange={set("critico")} /> Crítico</label>
          <div className="toolbar-actions">
            <button type="submit">{editing ? "Guardar cambios" : "Agregar"}</button>
            {editing && <button type="button" className="secondary" onClick={() => { setForm(EMPTY); setEditing(false); }}>Cancelar</button>}
          </div>
        </form>
      )}
      {error && <p className="error">{error}</p>}
      <div className="card table-wrap">
        <table>
          <thead>
            <tr><th>Job</th><th>Aplicativo</th><th>Responsable</th><th>Fin antes de</th><th className="num">Duración máx.</th><th>Crítico</th><th></th></tr>
          </thead>
          <tbody>
            {list.map((s) => (
              <tr key={s.job}>
                <td><a className="mono strong" href={`#/job/${encodeURIComponent(s.job)}`}>{s.job}</a></td>
                <td>{s.aplicativo}</td>
                <td>{s.responsable}</td>
                <td>{s.fin_antes_de || "—"}</td>
                <td className="num">{s.duracion_max_min ? `${s.duracion_max_min} min` : "—"}</td>
                <td>{s.critico ? "Sí" : ""}</td>
                <td className="actions">
                  {!readOnly && (
                    <>
                      <button className="link" onClick={() => { setForm({ ...EMPTY, ...s }); setEditing(true); scrollTo(0, 0); }}>Editar</button>
                      <button className="link danger" onClick={() => remove(s.job)}>Borrar</button>
                    </>
                  )}
                </td>
              </tr>
            ))}
            {list.length === 0 && <tr><td colSpan={7} className="muted">No hay SLA definidos.</td></tr>}
          </tbody>
        </table>
      </div>
    </section>
  );
}
