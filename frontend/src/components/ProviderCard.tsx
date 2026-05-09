import React from "react";
import type { ProviderStatus, UsageLine } from "../types";
import { main } from "../../wailsjs/go/models";

interface Props {
  provider: ProviderStatus;
}

function ProgressLine({ line, color }: { line: UsageLine; color: string }) {
  const pct = line.limit ? Math.min((line.used ?? 0) / line.limit, 1) * 100 : 0;
  const isWarning = pct > 80;
  const isDanger = pct > 95;

  return (
    <div className="usage-line usage-line--progress">
      <div className="usage-line-header">
        <span className="usage-line-label">{line.label}</span>
        <div className="usage-line-right">
          <span
            className="usage-line-value"
            style={{ color: isDanger ? "#f87171" : isWarning ? "#fb923c" : color }}
          >
            {formatUsed(line)} / {formatLimit(line)}
          </span>
          {line.resetAt && <span className="usage-line-reset">{line.resetAt}</span>}
        </div>
      </div>
      <div className="progress-track">
        <div
          className="progress-fill"
          style={{
            width: `${pct}%`,
            background: isDanger
              ? "linear-gradient(90deg, #ef4444, #f87171)"
              : isWarning
                ? "linear-gradient(90deg, #f97316, #fb923c)"
                : `linear-gradient(90deg, ${color}cc, ${color})`,
          }}
        />
      </div>
    </div>
  );
}

function formatUsed(line: UsageLine): string {
  if (line.unit === "$") return `$${line.used?.toFixed(2)}`;
  if (line.unit === "%") return `${Math.round(line.used ?? 0)}%`;
  return `${line.used?.toLocaleString()}`;
}

function formatLimit(line: UsageLine): string {
  if (line.unit === "$") return `$${line.limit?.toFixed(2)}`;
  if (line.unit === "%") return "100%";
  return `${line.limit?.toLocaleString()} ${line.unit}`;
}

function StatLine({ line }: { line: UsageLine }) {
  return (
    <div className="usage-line usage-line--stat">
      <span className="usage-line-label">{line.label}</span>
      <span className="usage-line-value mono">{line.value}</span>
    </div>
  );
}

function TextLine({ line }: { line: UsageLine }) {
  return (
    <div className="usage-line usage-line--text">
      <span className="usage-line-label dim">{line.label}</span>
      <span className="usage-line-value dim">{line.value}</span>
    </div>
  );
}

export function ProviderCard({ provider }: Props) {
  return (
    <div className={`provider-card${provider.loading ? " provider-card--loading" : ""}`}>
      <div className="provider-header">
        <div className="provider-icon" style={{ color: provider.color }}>
          {provider.icon}
        </div>
        <div className="provider-meta">
          <span className="provider-name">{provider.name}{provider.plan ? ` ${provider.plan}` : ""}</span>
          {provider.fetchedAt && (
            <span className="provider-time">
              {new Date(provider.fetchedAt as string).toLocaleTimeString([], {
                hour: "2-digit",
                minute: "2-digit",
              })}
            </span>
          )}
        </div>
        {provider.loading && <div className="spinner" style={{ borderTopColor: provider.color }} />}
      </div>

      <div className="provider-body">
        {provider.error ? (
          <div className="error-msg">{provider.error}</div>
        ) : provider.loading && (!provider.lines || provider.lines.length === 0) ? (
          <div className="skeleton-lines">
            <div className="skeleton" />
            <div className="skeleton skeleton--short" />
            <div className="skeleton" />
          </div>
        ) : (
          (provider.lines ?? []).map((line: main.UsageLine, i: number) => {
            if (line.type === "progress") return <ProgressLine key={i} line={line} color={provider.color} />;
            if (line.type === "stat") return <StatLine key={i} line={line} />;
            return <TextLine key={i} line={line} />;
          })
        )}
      </div>
    </div>
  );
}
