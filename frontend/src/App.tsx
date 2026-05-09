import { useUsage } from "./hooks/useUsage";
import { ProviderCard } from "./components/ProviderCard";
import { WindowHide } from "../wailsjs/runtime/runtime";
import "./App.css";

function formatCountdown(seconds: number): string {
  if (seconds <= 0) return "now";
  if (seconds < 60) return `${Math.ceil(seconds)}s`;
  const m = Math.floor(seconds / 60);
  const s = Math.ceil(seconds % 60);
  return s > 0 ? `${m}m ${s}s` : `${m}m`;
}

export default function App() {
  const { statuses, isRefreshing, refresh, nextUpdateIn } = useUsage();

  return (
    <div className="app">
      <div className="drag-region" data-wails-drag />

      <header className="topbar">
        <div className="topbar-left">
          <span className="app-name">OpenUsage</span>
          <span className="app-version">0.6.23</span>
        </div>
        <div className="topbar-right">
          <button
            className={`icon-btn${isRefreshing ? " spinning" : ""}`}
            onClick={refresh}
            title="Refresh"
            disabled={isRefreshing}
          >
            ↻
          </button>
          <button className="icon-btn" onClick={() => WindowHide()} title="Hide">
            −
          </button>
        </div>
      </header>

      <main className="content">
        <div className="provider-list">
          {statuses.map((p) => (
            <ProviderCard key={p.id} provider={p} />
          ))}
        </div>
      </main>

      <footer className="footer">
        <span className="footer-brand">OpenUsage 0.6.23</span>
        <span className="footer-countdown">Next update in {formatCountdown(nextUpdateIn)}</span>
      </footer>
    </div>
  );
}
