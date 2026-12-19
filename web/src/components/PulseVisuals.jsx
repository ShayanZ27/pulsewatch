import React from 'react';

export function LogoPulseSVG({ color = 'var(--pw-accent)', size = 26, className = '' }) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="none" className={`shrink-0 ${className}`}>
      <path
        d="M3 12h3l3 -8l4 16l3 -8h5"
        stroke={color}
        strokeWidth="2.5"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
      <circle cx="19" cy="12" r="2.5" fill={color} />
    </svg>
  );
}

export function PlayingHeartbeat({ color = 'var(--pw-accent)', size = 16, className = '' }) {
  return (
    <span className={`inline-flex items-center justify-center shrink-0 ${className}`}>
      <svg
        width={size}
        height={size}
        viewBox="0 0 24 24"
        fill="none"
        role="img"
        aria-label="Live heartbeat"
        className="overflow-visible"
      >
        <path
          d="M3 12h3l3 -8l4 16l3 -8h5"
          stroke={color}
          strokeOpacity="0.25"
          strokeWidth="2.5"
          strokeLinecap="round"
          strokeLinejoin="round"
        />
        <path
          d="M3 12h3l3 -8l4 16l3 -8h5"
          pathLength="100"
          stroke={color}
          strokeWidth="2.5"
          strokeLinecap="round"
          strokeLinejoin="round"
          className="pb-anim-trace"
          style={{ filter: `drop-shadow(0 0 3px ${color})` }}
        />
        <circle
          cx="19"
          cy="12"
          r="2.5"
          fill={color}
          className="pb-anim-dot"
          style={{ filter: `drop-shadow(0 0 4px ${color})` }}
        />
      </svg>
    </span>
  );
}

export function HeartbeatLoader({
  color = 'var(--pw-accent)',
  size = 20,
  text = '',
  variant = 'inline',
  className = '',
}) {
  if (variant === 'inline') {
    return (
      <span className={`inline-flex items-center gap-2 ${className}`}>
        <svg
          width={size}
          height={Math.round(size * 0.75) || size}
          viewBox="0 0 28 20"
          fill="none"
          className="shrink-0 overflow-visible"
          role="status"
          aria-label="Loading"
        >
          <path
            d="M2 10h4l2 -6l3 13l3 -10l2 5h10"
            stroke={color}
            strokeOpacity="0.25"
            strokeWidth="2.2"
            strokeLinecap="round"
            strokeLinejoin="round"
          />
          <path
            d="M2 10h4l2 -6l3 13l3 -10l2 5h10"
            pathLength="100"
            stroke={color}
            strokeWidth="2.4"
            strokeLinecap="round"
            strokeLinejoin="round"
            className="pb-loader-trace"
            style={{ filter: `drop-shadow(0 0 3px ${color})` }}
          />
          <circle
            cx="24"
            cy="10"
            r="2"
            fill={color}
            className="pb-loader-dot"
            style={{ filter: `drop-shadow(0 0 3px ${color})` }}
          />
        </svg>
        {text && <span className="text-xs font-medium">{text}</span>}
      </span>
    );
  }

  return (
    <div
      className={`w-full py-12 flex flex-col items-center justify-center text-center select-none ${className}`}
      role="status"
      aria-label="Loading"
    >
      <div className="relative flex flex-col items-center justify-center">
        <div
          className="absolute -inset-4 rounded-3xl blur-xl pointer-events-none pb-scope-glow"
          style={{ backgroundColor: color }}
        />
        <div
          className="relative px-7 py-5 rounded-2xl pw-surface flex flex-col items-center gap-3"
          style={{ boxShadow: 'var(--pw-shadow)' }}
        >
          <svg width="84" height="34" viewBox="0 0 72 28" fill="none" className="overflow-visible">
            <path
              d="M2 14h18l3 -9l4 18l4 -14l3 7l2 -2h34"
              stroke={color}
              strokeOpacity="0.2"
              strokeWidth="2.5"
              strokeLinecap="round"
              strokeLinejoin="round"
            />
            <path
              d="M2 14h18l3 -9l4 18l4 -14l3 7l2 -2h34"
              pathLength="100"
              stroke={color}
              strokeWidth="2.8"
              strokeLinecap="round"
              strokeLinejoin="round"
              className="pb-loader-trace"
              style={{ filter: `drop-shadow(0 0 6px ${color})` }}
            />
            <circle
              cx="68"
              cy="14"
              r="2.5"
              fill={color}
              className="pb-loader-dot"
              style={{ filter: `drop-shadow(0 0 6px ${color})` }}
            />
          </svg>
          <div className="flex items-center gap-2">
            <span className="w-2 h-2 rounded-full pb-loader-dot" style={{ backgroundColor: color }} />
            <span className="text-xs font-semibold uppercase tracking-wider" style={{ color: 'var(--pw-muted)' }}>
              {text || 'Syncing PulseWatch Telemetry...'}
            </span>
          </div>
        </div>
      </div>
    </div>
  );
}

export function ConfirmModal({ open, title, message, confirmLabel, danger = false, loading = false, onCancel, onConfirm }) {
  if (!open) return null;

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center p-4"
      style={{ backgroundColor: 'rgba(0, 0, 0, 0.6)', backdropFilter: 'blur(4px)' }}
      onClick={(e) => {
        if (e.target === e.currentTarget && !loading) onCancel();
      }}
    >
      <div className="w-full max-w-sm pw-surface rounded-2xl p-6 space-y-4" style={{ boxShadow: 'var(--pw-shadow)' }}>
        <div className="space-y-1.5">
          <h3 className="text-base font-semibold">{title}</h3>
          <p className="text-sm leading-relaxed" style={{ color: 'var(--pw-muted)' }}>
            {message}
          </p>
        </div>
        <div className="flex items-center justify-end gap-2 pt-2">
          <button
            type="button"
            disabled={loading}
            onClick={onCancel}
            className="px-4 py-2 rounded-full text-xs font-medium pw-elevated cursor-pointer hover:opacity-90 disabled:opacity-50"
            style={{ color: 'var(--pw-text)' }}
          >
            Cancel
          </button>
          <button
            type="button"
            disabled={loading}
            onClick={onConfirm}
            className="px-4 py-2 rounded-full text-xs font-semibold cursor-pointer hover:opacity-90 disabled:opacity-50 inline-flex items-center gap-2"
            style={{
              backgroundColor: danger ? 'var(--pw-down)' : 'var(--pw-warn)',
              color: danger ? '#ffffff' : '#111827',
            }}
          >
            {loading ? <HeartbeatLoader color={danger ? '#ffffff' : '#111827'} size={16} text="Working..." /> : confirmLabel}
          </button>
        </div>
      </div>
    </div>
  );
}
