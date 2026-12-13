import { useState } from "react";
import { api } from "../api";

interface Result {
  agregadas: number;
  actualizadas: number;
  corridas: string[];
  errores: string[];
}

const CSV_EXAMPLE = `job,jobid,inicio,fin,rc,abend
CTDIA010,JOB01234,2026-12-10 22:00:05,2026-12-10 22:31:40,0,
PRSTM100,JOB01240,2026-12-10 23:50:10,2026-12-11 00:20:02,0,S0C7`;

export default function Upload({ readOnly }: { readOnly: boolean }) {
  const [text, setText] = useState("");
  const [busy, setBusy] = useState(false);
  const [result, setResult] = useState<Result | null>(null);
  const [error, setError] = useState("");

  async function send(content: string) {
    setBusy(true);
    setError("");
    setResult(null);
    try {
      setResult(await api.postText<Result>("/api/ingest", content));
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }

  async function onFiles(files: FileList | null) {
    if (!files?.length) return;
    const parts = await Promise.all([...files].map((f) => f.text()));
    // Varios listados JES se pueden concatenar; los CSV se mandan de a uno.
    if (parts.every((p) => !/^\s*job[,;]/i.test(p))) return send(parts.join("\n"));
    for (const p of parts) await send(p);
  }

  return (
    <section>
      <h1>Cargar listados</h1>
      {readOnly && <p className="notice">Esta instancia es una demo de solo lectura: la carga está deshabilitada.</p>}
      <div className="grid-2">
        <div className="card">
          <h2>Salida de JES o CSV del planificador</h2>
          <p className="small">
            Pegá uno o varios listados de JES2 (JESMSGLG + JESJCL + JESYSMSG; con SDSF: <span className="mono">XDC</span> o{" "}
            <span className="mono">PRINT</span>), o elegí los archivos. Si cargás la misma corrida dos veces, se actualiza: no se duplica.
          </p>
          <label className="file">
            <input type="file" multiple accept=".txt,.log,.csv,text/plain" disabled={readOnly || busy} onChange={(e) => onFiles(e.target.files)} />
          </label>
          <textarea rows={14} className="mono" placeholder="Pegá aquí el listado…" value={text} onChange={(e) => setText(e.target.value)} disabled={readOnly} />
          <div className="toolbar-actions">
            <button disabled={readOnly || busy || !text.trim()} onClick={() => send(text)}>{busy ? "Procesando…" : "Procesar"}</button>
            <button className="secondary" disabled={readOnly || busy}
              onClick={() => fetch("/samples/jes-ejemplo.txt").then((r) => r.text()).then(setText).catch(() => setError("No se encontró el ejemplo"))}>
              Pegar un ejemplo
            </button>
          </div>
          {error && <p className="error">{error}</p>}
          {result && (
            <div className="result">
              <p><strong>✔ {result.agregadas} corridas nuevas, {result.actualizadas} actualizadas.</strong></p>
              {result.corridas.length > 0 && <ul className="small mono">{result.corridas.map((c) => <li key={c}>{c}</li>)}</ul>}
              {result.errores.length > 0 && (
                <>
                  <p><strong>▲ No se pudieron leer:</strong></p>
                  <ul className="small">{result.errores.map((e) => <li key={e}>{e}</li>)}</ul>
                </>
              )}
            </div>
          )}
        </div>
        <div className="card">
          <h2>Qué se lee del listado</h2>
          <ul className="small">
            <li><span className="mono">$HASP373</span> / <span className="mono">$HASP395</span>: nombre, inicio, fin, RC o abend del job.</li>
            <li>La fecha, del renglón <span className="mono">---- FRIDAY, 11 DEC 2026 ----</span>. Si el job cruza la medianoche, se detecta.</li>
            <li><span className="mono">IEF142I</span>, <span className="mono">IEF472I</span>, <span className="mono">IEF450I</span>, <span className="mono">IEF272I</span>: RC, abend o FLUSH de cada paso.</li>
            <li><span className="mono">//PASO EXEC PGM=</span> del JESJCL: el programa de cada paso.</li>
            <li>Errores <span className="mono">NATnnnn</span> en cualquier parte del SYSOUT.</li>
            <li><span className="mono">IEFC452I</span> / <span className="mono">$HASP396</span>: error de JCL.</li>
          </ul>
          <h2>CSV del planificador</h2>
          <p className="small">Si el planificador (Control-M, TWS…) exporta las corridas, se pueden cargar así (coma o punto y coma):</p>
          <pre className="code">{CSV_EXAMPLE}</pre>
          <p className="small muted">Las horas se toman tal cual, como hora del mainframe.</p>
        </div>
      </div>
    </section>
  );
}
