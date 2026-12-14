import { memo, useId } from "react";
import { ArrowDown, ArrowUp } from "lucide-react";
import { GlassCounter } from "@/components/liquid-glass";
import { formatBytes, graphCeiling, rateParts } from "@/utils/format";

interface TrafficCardProps {
  direction: "download" | "upload";
  bps: number;
  totalBytes: number;
  history: number[];
}

export const TrafficCard = memo(function TrafficCard({
  direction,
  bps,
  totalBytes,
  history,
}: TrafficCardProps) {
  const gradId = useId();
  const isDown = direction === "download";
  const accent = isDown ? "#007AFF" : "#34C759";
  const accentSoft = isDown ? "rgba(0,122,255,0.18)" : "rgba(52,199,89,0.18)";
  const rate = rateParts(bps);
  const peakBps = history.reduce((acc, v) => (v > acc ? v : acc), bps);
  const peak = rateParts(peakBps);
  const points = buildSparklinePoints(history, 200, 40);

  return (
    <div className="apple-group flex flex-col justify-between gap-2 px-4 py-3">
      <div className="flex items-center gap-1.5 text-[12px] font-medium text-neutral-600 dark:text-neutral-300">
        {isDown ? (
          <ArrowDown className="size-3.5 text-[#007AFF]" />
        ) : (
          <ArrowUp className="size-3.5 text-[#34C759]" />
        )}
        <span>{isDown ? "下载" : "上传"}</span>
      </div>

      <div className="flex items-baseline gap-1">
        <GlassCounter
          value={rate.num}
          follow
          format={{ maximumFractionDigits: 2 }}
          className="text-2xl font-semibold tracking-tight tabular-nums text-neutral-900 dark:text-white"
        />
        <span className="text-xs font-medium text-neutral-500 dark:text-neutral-400">
          {rate.unit}
        </span>
      </div>

      <div className="h-10 w-full overflow-hidden">
        <svg
          viewBox="0 0 200 40"
          preserveAspectRatio="none"
          className="h-full w-full"
          aria-hidden="true"
        >
          <defs>
            <linearGradient id={gradId} x1="0" y1="0" x2="0" y2="1">
              <stop offset="0%" stopColor={accentSoft} />
              <stop offset="100%" stopColor="transparent" />
            </linearGradient>
          </defs>
          <path d={points.area} fill={`url(#${gradId})`} />
          <path
            d={points.line}
            fill="none"
            stroke={accent}
            strokeWidth="1.75"
            strokeLinecap="round"
            strokeLinejoin="round"
          />
        </svg>
      </div>

      <div className="flex items-center justify-between text-[11px] tabular-nums text-neutral-500 dark:text-neutral-400">
        <span>峰值 {peak.text} {peak.unit}</span>
        <span>累计 {formatBytes(totalBytes)}</span>
      </div>
    </div>
  );
});

function buildSparklinePoints(history: number[], width: number, height: number) {
  const samples = history.length > 1 ? history.slice(-60) : [0, ...history];
  const maxVal = graphCeiling(samples);
  const padTop = 4;
  const padBottom = 2;
  const usableHeight = Math.max(1, height - padTop - padBottom);
  const stepX = samples.length > 1 ? width / (samples.length - 1) : width;

  const coords = samples.map((val, idx) => {
    const x = Number((idx * stepX).toFixed(2));
    const ratio = Math.min(1, Math.max(0, val / maxVal));
    const y = Number((height - padBottom - ratio * usableHeight).toFixed(2));
    return { x, y };
  });

  const line = coords
    .map((pt, idx) => `${idx === 0 ? "M" : "L"}${pt.x},${pt.y}`)
    .join(" ");
  const area = `${line} L${width},${height} L0,${height} Z`;
  return { line, area };
}
