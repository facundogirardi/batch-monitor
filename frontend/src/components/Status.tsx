import type { Run, Status } from "../types";

const LABEL: Record<Status, string> = { OK: "OK", WARN: "Advertencia", ERROR: "Error" };
const ICON: Record<Status, string> = { OK: "✔", WARN: "▲", ERROR: "✖" };

// El color de estado siempre va con ícono y texto: nunca solo color.
export function StatusBadge({ status }: { status: Status }) {
  return (
    <span className={`badge st-${status.toLowerCase()}`}>
      <span aria-hidden="true">{ICON[status]}</span> {LABEL[status]}
    </span>
  );
}

export function SLABadge({ run }: { run: Pick<Run, "sla_incumplido" | "sla_motivo"> }) {
  if (!run.sla_incumplido) return null;
  return (
    <span className="badge st-serious" title={run.sla_motivo}>
      <span aria-hidden="true">⏱</span> SLA
    </span>
  );
}

export function RunCause({ run }: { run: Run }) {
  const parts: string[] = [];
  if (run.abend) parts.push(run.abend);
  if (run.error_jcl) parts.push("JCL ERROR");
  if (run.errores_natural?.length) parts.push(...run.errores_natural);
  if (!parts.length) return <span className="mono">RC {String(run.rc_max).padStart(4, "0")}</span>;
  return <span className="mono">{parts.join(" · ")}</span>;
}
