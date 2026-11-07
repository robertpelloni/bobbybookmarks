import React, { useEffect, useState } from "react";
import { createRoot } from "react-dom/client";

async function get<T>(p: string): Promise<T> {
  const r = await fetch(p);
  return r.json();
}

function Section(props: { title: string; tip: string; children: React.ReactNode }) {
  return (
    <div className="card" title={props.tip}>
      <h2>{props.title}</h2>
      {props.children}
    </div>
  );
}

function App() {
  const [summary, setSummary] = useState<any>(null);
  const [status, setStatus] = useState<any>(null);
  const [timeline, setTimeline] = useState<any[]>([]);
  const [cats, setCats] = useState<any[]>([]);
  const [tags, setTags] = useState<any[]>([]);
  const [feed, setFeed] = useState<any[]>([]);
  const [logs, setLogs] = useState<string[]>([]);
  const [q, setQ] = useState("");
  const [results, setResults] = useState<any[]>([]);

  async function load() {
    setSummary(await get("/api/analytics/summary"));
    setStatus(await get("/api/research/status"));
    setTimeline(await get("/api/analytics/timeline"));
    setCats(await get("/api/analytics/categories"));
    setTags(await get("/api/analytics/tags"));
    setFeed(await get("/api/live-feed"));
    setLogs(await get("/api/system/logs"));
  }

  useEffect(() => { load(); }, []);

  async function post(p: string) {
    await fetch("/api/" + p, { method: "POST" });
    load();
  }

  async function search() {
    const r: any = await get("/api/bookmarks?q=" + encodeURIComponent(q) + "&per_page=10");
    setResults(r.bookmarks || []);
  }

  function bars(rows: any[], k: string, v: string) {
    const m = Math.max(...rows.map((x) => x[v]), 1);
    return rows.slice(0, 12).map((x, i) => (
      <div key={i} title={x[k] + ": " + x[v]}>
        {x[k]} ({x[v]})
        <div className="bar"><i style={{ width: (100 * x[v]) / m + "%" }} /></div>
      </div>
    ));
  }

  return (
    <div>
      <h1>BOBBYINTEL // KINETIC HUD</h1>
      <div className="sub">Single-page dashboard. Highest value first.</div>
      <div title="Worker controls">
        <button className="btn" onClick={load} title="Reload every panel">Refresh</button>
        <button className="btn" onClick={() => post("research/start")} title="Resume research">Start Research</button>
        <button className="btn" onClick={() => post("research/stop")} title="Pause research">Stop Research</button>
        <button className="btn" onClick={() => post("bookmarks/deduplicate")} title="Run deduplication">Deduplicate</button>
        <button className="btn" onClick={() => post("categories/refresh")} title="Rebuild clusters">Refresh Categories</button>
        <span className="muted">{status ? "worker: " + status.worker_mode : "loading"}</span>
      </div>
      <div className="grid">
        <Section title="Battle cards" tip="Totals across the intel store">
          {summary ? <div>Total <b>{summary.total}</b> // Clusters <b>{summary.clusters}</b> // Pending <b>{summary.research.pending}</b> // Done <b>{summary.research.done}</b></div> : "loading"}
        </Section>
        <Section title="Timeline" tip="Harvest velocity, last 30 days">{bars(timeline, "day", "count")}</Section>
        <Section title="Categories" tip="Distribution across clusters">{bars(cats, "name", "value")}</Section>
        <Section title="Tags" tip="Top tags by count">{bars(tags, "name", "value")}</Section>
        <Section title="Live feed" tip="Newest bookmarks">
          <table><tbody>{feed.slice(0, 10).map((b: any) => <tr key={b.id}><td>{(b.page_title || b.url || "untitled").slice(0, 60)}</td></tr>)}</tbody></table>
        </Section>
        <Section title="System logs" tip="Backend lines"><pre>{logs.join("\n")}</pre></Section>
        <Section title="Search" tip="Matches URL and titles">
          <input value={q} onChange={(e) => setQ(e.target.value)} placeholder="query" />
          <button className="btn" onClick={search}>Go</button>
          <table><tbody>{results.map((b: any) => <tr key={b.id}><td>{(b.url || "").slice(0, 70)}</td></tr>)}</tbody></table>
        </Section>
      </div>
    </div>
  );
}

createRoot(document.getElementById("root")!).render(<App />);

