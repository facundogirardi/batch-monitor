import { useEffect, useState } from "react";
import { api } from "./api";
import type { Config } from "./types";
import Dashboard from "./pages/Dashboard";
import JobDetail from "./pages/JobDetail";
import Runs from "./pages/Runs";
import Upload from "./pages/Upload";
import SLAs from "./pages/SLAs";

function useHash() {
  const [hash, setHash] = useState(location.hash || "#/");
  useEffect(() => {
    const on = () => setHash(location.hash || "#/");
    addEventListener("hashchange", on);
    return () => removeEventListener("hashchange", on);
  }, []);
  return hash;
}

const TABS = [
  { href: "#/", label: "Tablero" },
  { href: "#/corridas", label: "Corridas" },
  { href: "#/cargar", label: "Cargar listados" },
  { href: "#/sla", label: "SLA" },
];

export default function App() {
  const hash = useHash();
  const [config, setConfig] = useState<Config>({ solo_lectura: false, umbral_lentitud_pct: 20 });
  useEffect(() => {
    api.get<Config>("/api/config").then(setConfig).catch(() => {});
  }, []);

  const path = hash.slice(1);
  let page;
  if (path.startsWith("/job/")) page = <JobDetail job={decodeURIComponent(path.slice(5))} />;
  else if (path.startsWith("/corridas")) page = <Runs />;
  else if (path.startsWith("/cargar")) page = <Upload readOnly={config.solo_lectura} />;
  else if (path.startsWith("/sla")) page = <SLAs readOnly={config.solo_lectura} />;
  else page = <Dashboard slowPct={config.umbral_lentitud_pct} />;

  const active = (href: string) =>
    href === "#/" ? path === "/" || path.startsWith("/job/") : path.startsWith(href.slice(1));

  return (
    <>
      <header className="topbar">
        <div className="brand"><span className="brand-mark">▦</span> Monitor batch</div>
        <nav className="tabs">
          {TABS.map((t) => (
            <a key={t.href} href={t.href} className={active(t.href) ? "tab active" : "tab"}>{t.label}</a>
          ))}
        </nav>
        {config.solo_lectura && <span className="ro">Demo · solo lectura</span>}
      </header>
      <main className="content">{page}</main>
    </>
  );
}
