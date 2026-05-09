import { useState } from "react";
import { useUsage } from "./hooks/useUsage";
import { ProviderCard } from "./components/ProviderCard";
import { Quit, WindowHide } from "../wailsjs/runtime/runtime";
import "./App.css";

export default function App() {
  const { statuses, lastUpdated, isRefreshing, refresh } = useUsage();

  return (
    <div className="app">
      <div className="drag-region" data-wails-drag />

      <header className="topbar">
        <div className="topbar-left">
          <span className="app-glyph">◈</span>
          <span className="app-name">AI Usage</span>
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

        {lastUpdated && (
          <div className="footer-ts">
            updated{" "}
            {lastUpdated.toLocaleTimeString([], {
              hour: "2-digit",
              minute: "2-digit",
              second: "2-digit",
            })}
          </div>
        )}
      </main>
    </div>
  );
}
