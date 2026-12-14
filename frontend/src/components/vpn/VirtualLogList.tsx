import { useEffect, useMemo, useRef, useState } from "react";
import { ChevronDown, ChevronRight, Copy } from "lucide-react";
import type { Entry } from "@/bindings/mygo";
import { formatLogLine, formatLogTime, levelLabel } from "@/utils/format";

interface VirtualLogListProps {
  entries: Entry[];
  follow: boolean;
  onCopyEntry: (line: string) => void;
}

const ROW_HEIGHT = 34;
const OVERSCAN = 10;

export function VirtualLogList({
  entries,
  follow,
  onCopyEntry,
}: VirtualLogListProps) {
  const containerRef = useRef<HTMLDivElement>(null);
  const [scrollTop, setScrollTop] = useState(0);
  const [viewportHeight, setViewportHeight] = useState(420);
  const [expanded, setExpanded] = useState<Record<number, boolean>>({});

  useEffect(() => {
    const el = containerRef.current;
    if (!el) return;
    const update = () => setViewportHeight(el.clientHeight || 420);
    update();
    if (typeof ResizeObserver !== "undefined") {
      const ro = new ResizeObserver(update);
      ro.observe(el);
      return () => ro.disconnect();
    }
    return undefined;
  }, []);

  useEffect(() => {
    const el = containerRef.current;
    if (!el || !follow) return;
    el.scrollTop = el.scrollHeight;
  }, [entries.length, follow]);

  const layout = useMemo(() => {
    const offsets = new Array<number>(entries.length);
    let y = 0;
    for (let i = 0; i < entries.length; i++) {
      offsets[i] = y;
      const isExp = Boolean(expanded[entries[i].id]);
      const extra = isExp ? Math.min(240, 64 + entries[i].message.split("\n").length * 17) : 0;
      y += ROW_HEIGHT + extra;
    }
    return { offsets, totalHeight: y };
  }, [entries, expanded]);

  const { startIdx, endIdx } = useMemo(() => {
    if (entries.length === 0) return { startIdx: 0, endIdx: 0 };
    let lo = 0;
    let hi = entries.length - 1;
    while (lo < hi) {
      const mid = (lo + hi) >> 1;
      if (layout.offsets[mid] + ROW_HEIGHT < scrollTop) lo = mid + 1;
      else hi = mid;
    }
    const start = Math.max(0, lo - OVERSCAN);
    const maxY = scrollTop + viewportHeight;
    let end = lo;
    while (end < entries.length && layout.offsets[end] < maxY) {
      end++;
    }
    return {
      startIdx: start,
      endIdx: Math.min(entries.length, end + OVERSCAN),
    };
  }, [entries.length, layout.offsets, scrollTop, viewportHeight]);

  if (entries.length === 0) {
    return (
      <div className="flex flex-1 items-center justify-center py-12 text-[13px] text-neutral-500 dark:text-neutral-400">
        暂无匹配的日志记录
      </div>
    );
  }

  return (
    <div
      ref={containerRef}
      onScroll={(e) => setScrollTop(e.currentTarget.scrollTop)}
      className="tj-scroll relative flex-1 overflow-y-auto"
      role="log"
      aria-live="polite"
    >
      <div style={{ height: layout.totalHeight, position: "relative" }}>
        {entries.slice(startIdx, endIdx).map((entry, idx) => {
          const realIdx = startIdx + idx;
          const top = layout.offsets[realIdx];
          const hasDetails =
            entry.message.includes("\n") || entry.message.length > 120;
          const isExp = Boolean(expanded[entry.id]);
          const firstLine = entry.message.startsWith("{")
            ? "连接结果与网络恢复详情"
            : entry.message.split("\n")[0];

          const levelColor =
            entry.level === "error"
              ? "text-[#D70015] dark:text-[#FF453A]"
              : entry.level === "warning"
                ? "text-[#C93400] dark:text-[#FF9F0A]"
                : "text-[#007AFF] dark:text-[#0A84FF]";

          return (
            <div
              key={entry.id}
              style={{
                position: "absolute",
                top,
                left: 0,
                right: 0,
              }}
              className="group border-b apple-divider px-3 py-1.5 text-xs transition-colors hover:bg-black/[0.025] dark:hover:bg-white/[0.03]"
            >
              <div className="flex h-[22px] items-center justify-between gap-2">
                <div className="flex min-w-0 flex-1 items-center gap-2">
                  {hasDetails ? (
                    <button
                      type="button"
                      onClick={() =>
                        setExpanded((prev) => ({
                          ...prev,
                          [entry.id]: !prev[entry.id],
                        }))
                      }
                      aria-label={isExp ? "收起详情" : "展开详情"}
                      className="flex size-5 shrink-0 cursor-pointer items-center justify-center rounded text-neutral-400 hover:bg-black/5 dark:hover:bg-white/10"
                    >
                      {isExp ? (
                        <ChevronDown className="size-3.5" />
                      ) : (
                        <ChevronRight className="size-3.5" />
                      )}
                    </button>
                  ) : (
                    <span className="w-5 shrink-0" />
                  )}

                  <span className="shrink-0 font-mono text-[11px] tabular-nums text-neutral-400 dark:text-neutral-500">
                    {formatLogTime(entry.timestamp)}
                  </span>
                  <span className={`w-10 shrink-0 font-mono text-[10px] font-semibold ${levelColor}`}>
                    {levelLabel(entry.level)}
                  </span>
                  <span className="shrink-0 font-mono text-[10px] text-neutral-500 dark:text-neutral-400">
                    {entry.component}
                  </span>
                  <span className="truncate font-mono text-[11.5px] text-neutral-800 dark:text-neutral-100">
                    {firstLine}
                  </span>
                </div>

                <button
                  type="button"
                  onClick={() => onCopyEntry(formatLogLine(entry))}
                  aria-label="复制此条日志"
                  className="flex size-6 shrink-0 cursor-pointer items-center justify-center rounded text-neutral-400 opacity-0 transition-opacity group-hover:opacity-100 hover:bg-black/5 hover:text-neutral-900 dark:hover:bg-white/10 dark:hover:text-white"
                >
                  <Copy className="size-3" />
                </button>
              </div>

              {isExp && (
                <pre className="tj-scroll mt-1.5 ml-7 max-h-48 overflow-auto rounded-lg bg-black/[0.04] p-2.5 font-mono text-[11px] whitespace-pre-wrap break-all text-neutral-800 select-text dark:bg-white/[0.06] dark:text-neutral-200">
                  {entry.message}
                </pre>
              )}
            </div>
          );
        })}
      </div>
    </div>
  );
}
