export type Status = "OK" | "WARN" | "ERROR";

export interface Step {
  paso: string;
  programa?: string;
  rc?: number;
  abend?: string;
  ejecutado: boolean;
}

export interface Run {
  id: string;
  job: string;
  jobid: string;
  inicio: string;
  fin: string;
  duracion_seg: number;
  rc_max: number;
  abend?: string;
  error_jcl?: boolean;
  errores_natural?: string[];
  pasos?: Step[];
  estado: Status;
  origen: string;
  sla_incumplido: boolean;
  sla_motivo?: string;
}

export interface SLA {
  job: string;
  aplicativo?: string;
  responsable?: string;
  fin_antes_de?: string;
  duracion_max_min?: number;
  critico?: boolean;
}

export interface JobSummary {
  job: string;
  aplicativo?: string;
  critico?: boolean;
  corridas: number;
  ok: number;
  advertencias: number;
  errores: number;
  sla_incumplidos: number;
  duracion_prom_seg: number;
  duracion_p90_seg: number;
  tendencia_pct?: number;
  ultima?: Run;
  sla?: SLA;
}

export interface AbendCount {
  codigo: string;
  tipo: "sistema" | "usuario" | "natural";
  descripcion?: string;
  veces: number;
  jobs: string[];
  ultima: string;
}

export interface Dashboard {
  al: string;
  desde: string;
  dias: number;
  kpis: { corridas: number; ok: number; advertencias: number; errores: number; sla_incumplidos: number; jobs: number };
  jobs: JobSummary[];
  abends: AbendCount[];
  aplicativos: string[] | null;
}

export interface Config {
  solo_lectura: boolean;
  umbral_lentitud_pct: number;
}
