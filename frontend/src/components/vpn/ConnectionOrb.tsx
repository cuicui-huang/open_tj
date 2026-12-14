import type { State } from "@/bindings/mygo";
import { ShieldAlert, ShieldCheck, ShieldOff, RefreshCw, Wifi } from "lucide-react";

interface ConnectionOrbProps {
  state: State;
  status: string;
  duration: string;
  compact?: boolean;
  variant?: "inline" | "centered";
}

const STATE_PALETTE: Record<
  State,
  { ring: string; glow: string; badge: string; bg: string }
> = {
  idle: {
    ring: "stroke-neutral-400/40 dark:stroke-white/20",
    glow: "rgba(120, 130, 150, 0.12)",
    badge: "text-neutral-500 dark:text-neutral-300",
    bg: "bg-black/[0.05] dark:bg-white/[0.08]",
  },
  authorizing: {
    ring: "stroke-[#007AFF]",
    glow: "rgba(0, 122, 255, 0.20)",
    badge: "text-[#007AFF] dark:text-[#0A84FF]",
    bg: "bg-[#007AFF]/12",
  },
  connecting: {
    ring: "stroke-[#007AFF]",
    glow: "rgba(0, 122, 255, 0.24)",
    badge: "text-[#007AFF] dark:text-[#0A84FF]",
    bg: "bg-[#007AFF]/12",
  },
  connected: {
    ring: "stroke-[#34C759]",
    glow: "rgba(52, 199, 89, 0.24)",
    badge: "text-[#248A3D] dark:text-[#30D158]",
    bg: "bg-[#34C759]/14",
  },
  disconnecting: {
    ring: "stroke-[#FF9500]",
    glow: "rgba(255, 149, 0, 0.20)",
    badge: "text-[#C93400] dark:text-[#FF9F0A]",
    bg: "bg-[#FF9500]/14",
  },
  reconnecting: {
    ring: "stroke-[#FF9500]",
    glow: "rgba(255, 149, 0, 0.22)",
    badge: "text-[#C93400] dark:text-[#FF9F0A]",
    bg: "bg-[#FF9500]/14",
  },
  suspended: {
    ring: "stroke-[#FF9500]",
    glow: "rgba(255, 149, 0, 0.18)",
    badge: "text-[#C93400] dark:text-[#FF9F0A]",
    bg: "bg-[#FF9500]/12",
  },
  failed: {
    ring: "stroke-[#FF3B30]",
    glow: "rgba(255, 59, 48, 0.22)",
    badge: "text-[#D70015] dark:text-[#FF453A]",
    bg: "bg-[#FF3B30]/14",
  },
  recovery_required: {
    ring: "stroke-[#FF9500]",
    glow: "rgba(255, 149, 0, 0.24)",
    badge: "text-[#C93400] dark:text-[#FF9F0A]",
    bg: "bg-[#FF9500]/16",
  },
};

export function ConnectionOrb({
  state,
  status,
  duration,
  compact = false,
  variant = "centered",
}: ConnectionOrbProps) {
  const palette = STATE_PALETTE[state] ?? STATE_PALETTE.idle;
  const isBusy =
    state === "authorizing" ||
    state === "connecting" ||
    state === "reconnecting" ||
    state === "disconnecting";
  const isConnected = state === "connected";

  const size = variant === "inline" ? 44 : compact ? 58 : 76;
  const r = variant === "inline" ? 19 : compact ? 24 : 32;
  const center = size / 2;

  const Icon = isConnected
    ? ShieldCheck
    : state === "failed" || state === "recovery_required"
      ? ShieldAlert
      : isBusy
        ? RefreshCw
        : state === "suspended"
          ? Wifi
          : ShieldOff;

  const orb = (
    <div
      className="relative flex shrink-0 items-center justify-center"
      style={{ width: size, height: size }}
    >
      {isConnected && (
        <span
          aria-hidden="true"
          className="tj-pulse-ring absolute inset-0 rounded-full"
          style={{ backgroundColor: palette.glow }}
        />
      )}
      <svg
        width={size}
        height={size}
        viewBox={`0 0 ${size} ${size}`}
        className={isBusy ? "tj-spin-slow" : ""}
        aria-hidden="true"
      >
        <circle
          cx={center}
          cy={center}
          r={r}
          fill="none"
          strokeWidth={variant === "inline" ? 2.25 : 3}
          className="stroke-black/6 dark:stroke-white/10"
        />
        <circle
          cx={center}
          cy={center}
          r={r}
          fill="none"
          strokeWidth={variant === "inline" ? 2.25 : 3}
          strokeLinecap="round"
          strokeDasharray={isBusy ? `${Math.round(r * 3.1)} ${Math.round(r * 3.1)}` : undefined}
          className={`transition-colors duration-300 ${palette.ring}`}
        />
      </svg>
      <div
        className={`absolute flex items-center justify-center rounded-full transition-colors duration-300 ${
          variant === "inline" ? "inset-1.5" : "inset-2"
        } ${palette.bg} ${palette.badge}`}
      >
        <Icon className={variant === "inline" ? "size-4.5" : compact ? "size-5" : "size-6"} />
      </div>
    </div>
  );

  if (variant === "inline") {
    return orb;
  }

  return (
    <div className="flex flex-col items-center gap-2.5">
      {orb}
      <div className="text-center">
        <div className="flex items-center justify-center gap-2">
          <span className="text-lg font-semibold tracking-tight text-neutral-900 dark:text-white">
            {status}
          </span>
          {isConnected && (
            <span className="inline-flex items-center gap-1 rounded-full bg-[#34C759]/15 px-2 py-0.5 text-[11px] font-medium text-[#248A3D] dark:text-[#30D158]">
              <span className="size-1.5 rounded-full bg-[#34C759]" />
              在线
            </span>
          )}
        </div>
        {isConnected && duration && (
          <div className="mt-0.5 font-mono text-xs font-medium tabular-nums text-neutral-500 dark:text-neutral-400">
            {duration}
          </div>
        )}
      </div>
    </div>
  );
}
