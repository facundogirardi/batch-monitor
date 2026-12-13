import { useState } from "react";
import type { AbendCount, Run } from "../types";
import { fmtDate, fmtDateTime, fmtDuration, fmtNum } from "../format";

interface Tip {
  x: number;
  y: number;
  lines: string[];
}

function Tooltip({ tip }: { tip: Tip | null }) {
  if (!tip) return null;
  return (
    <div className="tooltip" style={{ left: tip.x, top: tip.y }} role="status">
      {tip.lines.map((l, i) => (
        <div key={i} className={i === 0 ? "tooltip-title" : undefined}>{l}</div>
      ))}
    </div>
  );
}

/** Columnas: duración de cada corrida, de la más vieja a la más nueva.
 *  Las corridas con error se pintan con el color de estado "crítico" y llevan ✖ (nunca solo color).
 *  Líneas de referencia punteadas: promedio y duración máxima del SLA. */
export function DurationChart({ runs, avgSec, slaMaxMin }: { runs: Run[]; avgSec: number; slaMaxMin?: number }) {
  const [tip, setTip] = useState<Tip | null>(null);
  const data = [...runs].reverse(); // vienen de la más nueva a la más vieja
  if (!data.length) return <p className="muted">No hay corridas en el período.</p>;

  const W = 900, H = 260, padL = 52, padR = 120, padT = 16, padB = 28;
  const plotW = W - padL - padR, plotH = H - padT - padB;
  const slaSec = slaMaxMin ? slaMaxMin * 60 : 0;
  const maxV = Math.max(...data.map((r) => r.duracion_seg), avgSec, slaSec) * 1.1;
  const yMin = maxV / 60; // eje en minutos
  const step = niceStep(yMin);
  const ticks: number[] = [];
  for (let v = 0; v <= yMin; v += step) ticks.push(v);
  const y = (sec: number) => padT + plotH - (sec / maxV) * plotH;
  const band = plotW / data.length;
  const barW = Math.min(24, Math.max(2, band - 2)); // ≤ 24px y 2px de aire entre barras
  const labelEvery = Math.ceil(data.length / 10);

  const refs = [
    { sec: avgSec, label: `Promedio ${fmtDuration(avgSec)}` },
    ...(slaSec ? [{ sec: slaSec, label: `SLA máx. ${fmtDuration(slaSec)}` }] : []),
  ];

  return (
    <div className="chart">
      <svg viewBox={`0 0 ${W} ${H}`} role="img" aria-label="Duración de cada corrida" onMouseLeave={() => setTip(null)}>
        {ticks.map((t) => (
          <g key={t}>
            <line className="grid" x1={padL} x2={padL + plotW} y1={y(t * 60)} y2={y(t * 60)} />
            <text className="axis" x={padL - 8} y={y(t * 60) + 4} textAnchor="end">{t} min</text>
          </g>
        ))}
        {data.map((r, i) => {
          const x = padL + i * band + (band - barW) / 2;
          const top = y(r.duracion_seg);
          const h = Math.max(1, padT + plotH - top);
          const err = r.estado === "ERROR";
          const lines = [
            `${r.job} · ${fmtDateTime(r.inicio)}`,
            `Duración: ${fmtDuration(r.duracion_seg)}`,
            `Estado: ${err ? "✖ Error" : r.estado === "WARN" ? "▲ Advertencia" : "✔ OK"} ${r.abend ?? ""}${r.estado !== "ERROR" || !r.abend ? ` RC ${r.rc_max}` : ""}`,
            ...(r.sla_incumplido ? [`⏱ SLA: ${r.sla_motivo}`] : []),
          ];
          return (
            <g key={r.id}>
              <path d={roundedTop(x, top, barW, h, Math.min(4, barW / 2))} className={err ? "bar bar-error" : "bar"} />
              {err && <text className="mark-label" x={x + barW / 2} y={top - 4} textAnchor="middle">✖</text>}
              {i % labelEvery === 0 && (
                <text className="axis" x={x + barW / 2} y={H - 8} textAnchor="middle">{fmtDate(r.inicio)}</text>
              )}
              {/* objetivo de hover más grande que la barra */}
              <rect x={padL + i * band} y={padT} width={band} height={plotH} fill="transparent"
                onMouseMove={(e) => setTip({ x: e.nativeEvent.offsetX + 12, y: e.nativeEvent.offsetY - 10, lines })} />
            </g>
          );
        })}
        {refs.map((ref) => (
          <g key={ref.label} pointerEvents="none">
            <line className="ref" x1={padL} x2={padL + plotW} y1={y(ref.sec)} y2={y(ref.sec)} />
            <text className="ref-label" x={padL + plotW + 6} y={y(ref.sec) + 4}>{ref.label}</text>
          </g>
        ))}
        <line className="baseline" x1={padL} x2={padL + plotW} y1={padT + plotH} y2={padT + plotH} />
      </svg>
      <Tooltip tip={tip} />
      <div className="legend">
        <span><i className="swatch swatch-bar" /> Corrida</span>
        <span><i className="swatch swatch-error" /> ✖ Corrida con error</span>
        <span><i className="swatch-ref" /> Referencia</span>
      </div>
    </div>
  );
}

/** Barras horizontales: veces que apareció cada código en el período. Una sola serie. */
export function AbendChart({ abends }: { abends: AbendCount[] }) {
  const [tip, setTip] = useState<Tip | null>(null);
  const data = abends.slice(0, 10);
  if (!data.length) return <p className="muted">Sin abends ni errores en el período. 🎉</p>;
  const W = 420, rowH = 30, padL = 90, padR = 40;
  const H = data.length * rowH + 8;
  const maxV = Math.max(...data.map((a) => a.veces));
  const plotW = W - padL - padR;
  return (
    <div className="chart">
      <svg viewBox={`0 0 ${W} ${H}`} role="img" aria-label="Abends y errores más frecuentes" onMouseLeave={() => setTip(null)}>
        {data.map((a, i) => {
          const w = Math.max(2, (a.veces / maxV) * plotW);
          const yy = 4 + i * rowH;
          const lines = [
            `${a.codigo} (${a.tipo})`,
            ...(a.descripcion ? [a.descripcion] : []),
            `${fmtNum(a.veces)} veces · última ${fmtDateTime(a.ultima)}`,
            `Jobs: ${a.jobs.join(", ")}`,
          ];
          return (
            <g key={a.codigo}>
              <text className="axis mono" x={padL - 8} y={yy + rowH / 2 + 4} textAnchor="end">{a.codigo}</text>
              <path d={roundedRight(padL, yy + (rowH - 18) / 2, w, 18, 4)} className="bar" />
              <text className="value" x={padL + w + 6} y={yy + rowH / 2 + 4}>{a.veces}</text>
              <rect x={0} y={yy} width={W} height={rowH} fill="transparent"
                onMouseMove={(e) => setTip({ x: Math.min(e.nativeEvent.offsetX + 12, 200), y: e.nativeEvent.offsetY + 12, lines })} />
            </g>
          );
        })}
        <line className="baseline" x1={padL} x2={padL} y1={0} y2={H} />
      </svg>
      <Tooltip tip={tip} />
    </div>
  );
}

function niceStep(max: number): number {
  const raw = max / 4;
  const pow = 10 ** Math.floor(Math.log10(Math.max(raw, 1)));
  for (const m of [1, 2, 5, 10]) if (raw <= m * pow) return m * pow;
  return 10 * pow;
}

// Extremo de datos redondeado (4px) y base recta.
function roundedTop(x: number, y: number, w: number, h: number, r: number) {
  r = Math.min(r, h);
  return `M${x},${y + h} V${y + r} Q${x},${y} ${x + r},${y} H${x + w - r} Q${x + w},${y} ${x + w},${y + r} V${y + h} Z`;
}
function roundedRight(x: number, y: number, w: number, h: number, r: number) {
  r = Math.min(r, w);
  return `M${x},${y} H${x + w - r} Q${x + w},${y} ${x + w},${y + r} V${y + h - r} Q${x + w},${y + h} ${x + w - r},${y + h} H${x} Z`;
}
