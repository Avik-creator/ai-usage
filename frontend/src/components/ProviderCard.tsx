import React from "react";
import type { ProviderStatus, UsageLine } from "../types";
import { main } from "../../wailsjs/go/models";

interface Props {
  provider: ProviderStatus;
}

function ProgressLine({ line, color }: { line: UsageLine; color: string }) {
  const remaining = line.used ?? 0;
  const limit = line.limit ?? 100;
  const pct = limit > 0 ? (remaining / limit) * 100 : 0;
  const isWarning = pct < 20;
  const isDanger = pct < 5;

  let displayValue: string;
  if (line.unit === "$") {
    const remainingDollars = remaining / 100;
    const limitDollars = limit / 100;
    displayValue = `$${remainingDollars.toFixed(2)} / $${limitDollars.toFixed(2)} left`;
  } else if (line.unit === "%") {
    displayValue = `${Math.round(remaining)}% left`;
  } else {
    displayValue = `${remaining.toLocaleString()} / ${limit.toLocaleString()} ${line.unit}`;
  }

  return (
    <div className="usage-line usage-line--progress">
      <div className="usage-line-row">
        <span className="usage-line-label">{line.label}</span>
        <span
          className="usage-line-value"
          style={{ color: isDanger ? "#f87171" : isWarning ? "#fb923c" : "rgba(255,255,255,0.85)" }}
        >
          {displayValue}
        </span>
      </div>
      <div className="progress-track">
        <div
          className="progress-fill"
          style={{
            width: `${Math.min(pct, 100)}%`,
            background: isDanger
              ? "linear-gradient(90deg, #ef4444, #f87171)"
              : isWarning
                ? "linear-gradient(90deg, #f97316, #fb923c)"
                : `linear-gradient(90deg, ${color}99, ${color})`,
          }}
        />
      </div>
      {line.resetAt && <span className="usage-line-reset">{line.resetAt}</span>}
    </div>
  );
}

function TextLine({ line }: { line: UsageLine }) {
  return (
    <div className="usage-line usage-line--text">
      {line.label && <span className="usage-line-label dim">{line.label}</span>}
      <span className="usage-line-value dim">{line.value}</span>
    </div>
  );
}

export function ProviderCard({ provider }: Props) {
  const displayName = provider.plan ? `${provider.name} ${provider.plan}` : provider.name;

  return (
    <div className={`provider-card${provider.loading ? " provider-card--loading" : ""}`}>
      <div className="provider-header">
        <div className="provider-icon" style={{ color: provider.color }}>
          {provider.icon}
        </div>
        <span className="provider-name">{displayName}</span>
        {provider.loading && <div className="spinner" style={{ borderTopColor: provider.color }} />}
      </div>

      <div className="provider-body">
        {provider.error ? (
          <div className="error-msg">{provider.error}</div>
        ) : provider.loading && (!provider.lines || provider.lines.length === 0) ? (
          <div className="skeleton-lines">
            <div className="skeleton" />
            <div className="skeleton skeleton--short" />
          </div>
        ) : (
          (provider.lines ?? []).map((line: main.UsageLine, i: number) => {
            if (line.type === "progress") return <ProgressLine key={i} line={line} color={provider.color} />;
            return <TextLine key={i} line={line} />;
          })
        )}
      </div>
    </div>
  );
}
