import { useState } from "react";
import { ChevronRight, Globe, RefreshCw } from "lucide-react";
import type { ProbeResult } from "@/bindings/mygo";
import {
  explainProbe,
  formatMillis,
  formatRelativeTime,
  probeHost,
  probeLevel,
} from "@/utils/format";

interface DiagnosticsPanelProps {
  connected: boolean;
  checking: boolean;
  updatedAt?: string;
  probes: ProbeResult[];
  onRefresh: () => Promise<void>;
}

export function DiagnosticsPanel({
  connected,
  checking,
  updatedAt,
  probes,
  onRefresh,
}: DiagnosticsPanelProps) {
  const [expanded, setExpanded] = useState<Record<string, boolean>>({});

  return (
    <section>
      <div className="mb-1.5 flex items-center justify-between px-3">
        <h2 className="text-xs font-medium text-neutral-500 dark:text-neutral-400">
          连通性
        </h2>
        {connected && (
          <div className="flex items-center gap-2 text-[11px] text-neutral-500 dark:text-neutral-400">
            <span>
              {checking
                ? "正在检测…"
                : updatedAt
                  ? `更新于 ${formatRelativeTime(updatedAt)}`
                  : ""}
            </span>
            <button
              type="button"
              disabled={checking}
              onClick={() => void onRefresh()}
              aria-label="重新检测"
              className="flex size-6 cursor-pointer items-center justify-center rounded-md text-neutral-500 transition-colors hover:bg-black/6 hover:text-neutral-900 disabled:cursor-not-allowed disabled:opacity-40 dark:text-neutral-400 dark:hover:bg-white/10 dark:hover:text-white"
            >
              <RefreshCw className={`size-3.5 ${checking ? "animate-spin" : ""}`} />
            </button>
          </div>
        )}
      </div>

      {probes.length === 0 ? (
        <div className="apple-group flex min-h-11 items-center gap-2.5 px-4 py-2.5 text-[13px] text-neutral-500 dark:text-neutral-400">
          <Globe className="size-4 shrink-0 opacity-70" />
          <span>
            {connected && checking
              ? "正在探测校园网关、镜像站、统一身份认证与同济主页…"
              : "连接后自动检测校园网连通性"}
          </span>
        </div>
      ) : (
        <div className="apple-group divide-y apple-divider overflow-hidden">
          {probes.map((probe) => {
            const level = probeLevel(probe);
            const isOpen = Boolean(expanded[probe.url]);
            const dotClass =
              level === 0
                ? "bg-[#34C759]"
                : level === 1
                  ? "bg-[#FF9500]"
                  : "bg-[#FF3B30]";
            const summaryColor =
              level === 0
                ? "text-neutral-500 dark:text-neutral-400"
                : level === 1
                  ? "text-[#C93400] dark:text-[#FF9F0A]"
                  : "text-[#D70015] dark:text-[#FF453A]";

            const timings =
              level === 0
                ? [
                    probe.system_dns_ms > 0 ? formatMillis(probe.system_dns_ms) : null,
                    probe.tcp_ms > 0 ? formatMillis(probe.tcp_ms) : null,
                    probe.tls_ms > 0 ? formatMillis(probe.tls_ms) : null,
                    probe.total_ms > 0 ? formatMillis(probe.total_ms) : null,
                  ]
                    .filter(Boolean)
                    .slice(0, 3)
                    .join(" · ")
                : explainProbe(probe);

            return (
              <div key={probe.url}>
                <button
                  type="button"
                  onClick={() =>
                    setExpanded((prev) => ({
                      ...prev,
                      [probe.url]: !prev[probe.url],
                    }))
                  }
                  className="flex min-h-10 w-full cursor-pointer items-center justify-between gap-3 px-4 py-2 text-left transition-colors hover:bg-black/[0.02] dark:hover:bg-white/[0.03]"
                >
                  <div className="flex min-w-0 items-center gap-2">
                    <ChevronRight
                      className={`size-3.5 shrink-0 text-neutral-400 transition-transform ${
                        isOpen ? "rotate-90" : ""
                      }`}
                    />
                    <div className="min-w-0">
                      <div className="truncate text-[13px] font-medium text-neutral-900 dark:text-white">
                        {probe.label || probeHost(probe.url)}
                      </div>
                      {level > 0 && (
                        <div className={`truncate text-[11px] ${summaryColor}`}>
                          {explainProbe(probe)}
                        </div>
                      )}
                    </div>
                  </div>

                  <div className="flex shrink-0 items-center gap-2.5">
                    {level === 0 && (
                      <span className="font-mono text-[12px] tabular-nums text-neutral-500 dark:text-neutral-400">
                        {timings || "正常"}
                      </span>
                    )}
                    <span className={`size-2 rounded-full ${dotClass}`} />
                  </div>
                </button>

                {isOpen && (
                  <div className="border-t apple-divider bg-black/[0.015] px-4 py-2.5 text-xs text-neutral-600 dark:bg-white/[0.02] dark:text-neutral-300">
                    <div className="mb-2 flex flex-wrap items-center justify-between gap-2 text-[11px]">
                      <span>{probe.proves || explainProbe(probe)}</span>
                      <span className="font-mono text-neutral-500 dark:text-neutral-400">
                        {probe.url}
                      </span>
                    </div>
                    <div className="grid grid-cols-2 gap-2 rounded-lg bg-black/[0.03] px-3 py-2 font-mono text-[11px] dark:bg-white/[0.05] sm:grid-cols-4">
                      <div>
                        <span className="block font-sans text-[10px] text-neutral-500 dark:text-neutral-400">
                          系统 DNS
                        </span>
                        {formatMillis(probe.system_dns_ms)}
                      </div>
                      <div>
                        <span className="block font-sans text-[10px] text-neutral-500 dark:text-neutral-400">
                          隧道 DNS
                        </span>
                        {formatMillis(probe.vpn_dns_ms)}
                      </div>
                      <div>
                        <span className="block font-sans text-[10px] text-neutral-500 dark:text-neutral-400">
                          TCP / TLS
                        </span>
                        {formatMillis(probe.tcp_ms)} / {formatMillis(probe.tls_ms)}
                      </div>
                      <div>
                        <span className="block font-sans text-[10px] text-neutral-500 dark:text-neutral-400">
                          首字节 / 总耗时
                        </span>
                        {formatMillis(probe.first_byte_ms)} / {formatMillis(probe.total_ms)}
                      </div>
                    </div>
                    {probe.system_dns_error && (
                      <p className="mt-1.5 text-[11px] text-[#C93400] dark:text-[#FF9F0A]">
                        系统 DNS：{probe.system_dns_error}
                      </p>
                    )}
                    {probe.vpn_dns_error && (
                      <p className="mt-1 text-[11px] text-[#C93400] dark:text-[#FF9F0A]">
                        隧道 DNS：{probe.vpn_dns_error}
                      </p>
                    )}
                    {probe.redirects && probe.redirects.length > 0 && (
                      <div className="mt-2 space-y-1 border-t apple-divider pt-1.5 font-mono text-[11px]">
                        {probe.redirects.map((hop, idx) => (
                          <div key={`${hop.url}-${idx}`} className="flex justify-between gap-2">
                            <span className="truncate">→ {hop.url}</span>
                            <span className="shrink-0">
                              {hop.error
                                ? hop.error
                                : `HTTP ${hop.http_status ?? "—"} · ${formatMillis(hop.total_ms)}`}
                            </span>
                          </div>
                        ))}
                      </div>
                    )}
                  </div>
                )}
              </div>
            );
          })}
        </div>
      )}
    </section>
  );
}
