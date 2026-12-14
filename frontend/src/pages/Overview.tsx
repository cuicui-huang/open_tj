import { useEffect, useState } from "react";
import { AlertCircle, AlertTriangle, ArrowDownUp, ChevronRight, ShieldAlert, X } from "lucide-react";
import { GlassButton } from "@/components/liquid-glass";
import {
  GlassDialog,
  GlassDialogClose,
  GlassDialogContent,
  GlassDialogDescription,
  GlassDialogFooter,
  GlassDialogIcon,
  GlassDialogTitle,
  GlassDialogTrigger,
} from "@/components/liquid-glass/glass-dialog";
import { toast } from "@/components/liquid-glass/glass-toast";
import { ConnectionOrb } from "@/components/vpn/ConnectionOrb";
import { DiagnosticsPanel } from "@/components/vpn/DiagnosticsPanel";
import { TrafficCard } from "@/components/vpn/TrafficChart";
import type { AppStateContext } from "@/hooks/useAppState";
import { formatBytes, formatDuration, methodLabel } from "@/utils/format";

interface OverviewProps {
  app: AppStateContext;
  hidden: boolean;
}

export function OverviewPage({ app, hidden }: OverviewProps) {
  const snapshot = app.snapshot;
  const [nowMs, setNowMs] = useState(() => Date.now());
  const [dismissedCredErr, setDismissedCredErr] = useState<string>("");

  const vpn = snapshot?.vpn;
  const connected = Boolean(vpn?.connected);
  const connectedAt = vpn?.connectedAt;

  useEffect(() => {
    if (!connected || hidden) return;
    setNowMs(Date.now());
    const id = window.setInterval(() => setNowMs(Date.now()), 1000);
    return () => window.clearInterval(id);
  }, [connected, hidden, connectedAt]);

  if (!snapshot || !vpn) return null;

  const { traffic, diagnostics, capabilities, preferences } = snapshot;
  const duration = vpn.connected && vpn.connectedAt ? formatDuration(vpn.connectedAt, nowMs) : "00:00";

  const needsVpnPermission = capabilities.supportsVpnPermission && !capabilities.vpnAuthorized;
  const missingUsername = !app.draftUsername.trim() && !preferences.username.trim();
  const missingPassword =
    !app.draftPassword && !(app.draftRemember && snapshot.hasStoredCredential);
  const showMissingCredHint = !vpn.active && (missingUsername || missingPassword);
  const showCredError =
    Boolean(snapshot.credentialError) && snapshot.credentialError !== dismissedCredErr;

  const primaryLabel = vpn.stopping
    ? "断开中…"
    : vpn.connected
      ? "断开"
      : vpn.active
        ? "取消"
        : vpn.state === "failed"
          ? "重新连接"
          : "连接 VPN";

  const handlePrimaryClick = async () => {
    try {
      if (vpn.active) {
        await app.disconnect();
        return;
      }
      if (needsVpnPermission) {
        const granted = await app.requestVpnPermission();
        if (!granted) {
          toast.error("请先在系统中授予 Open TJ 创建 VPN 隧道的权限");
          return;
        }
      }
      await app.connect();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : String(err));
    }
  };

  const subtitle = vpn.connected
    ? `同济大学校园网 · ${duration}${vpn.iface ? ` · ${vpn.iface}` : ""}`
    : vpn.gatewayReason
      ? `网关原因代码 ${vpn.gatewayReason}（已停止自动重试）`
      : vpn.detail || `同济大学校园网 · ${snapshot.gateway}`;

  const showTrafficGraphs = vpn.connected;
  const hasPreviousTraffic = traffic.downloadBytes > 0 || traffic.uploadBytes > 0;

  return (
    <div className="flex flex-col gap-4 pb-6">
      <div className="apple-group overflow-hidden">
        <div className="flex flex-wrap items-center justify-between gap-4 px-4 py-3.5">
          <div className="flex min-w-0 items-center gap-3.5">
            <ConnectionOrb
              variant="inline"
              state={vpn.state}
              status={vpn.status}
              duration={duration}
            />
            <div className="min-w-0">
              <div className="text-[17px] font-semibold tracking-tight text-neutral-900 dark:text-white">
                {vpn.status}
              </div>
              <div className="mt-0.5 truncate text-[12px] tabular-nums text-neutral-500 dark:text-neutral-400">
                {subtitle}
              </div>
            </div>
          </div>

          <GlassButton
            size="md"
            material={vpn.active ? "clear" : "tinted"}
            disabled={vpn.stopping}
            onClick={handlePrimaryClick}
            className={`tj-touch-target shrink-0 ${
              vpn.active
                ? "text-neutral-900 dark:text-white"
                : "bg-[#007AFF] text-white dark:bg-[#0A84FF]"
            }`}
          >
            {primaryLabel}
          </GlassButton>
        </div>

        {needsVpnPermission && (
          <div className="flex items-center justify-between gap-3 border-t apple-divider bg-[#FF9500]/[0.06] px-4 py-2 text-xs">
            <span className="flex items-center gap-2 text-[#B25000] dark:text-[#FF9F0A]">
              <ShieldAlert className="size-3.5 shrink-0" />
              <span>首次连接前需授予系统 VpnService 权限</span>
            </span>
            <button
              type="button"
              onClick={() => {
                void app.requestVpnPermission().then((ok) => {
                  if (ok) toast.success("系统 VPN 权限已授权");
                  else toast.error("尚未授予 VPN 权限");
                });
              }}
              className="shrink-0 cursor-pointer font-medium text-[#007AFF] hover:underline dark:text-[#0A84FF]"
            >
              前往授权 ›
            </button>
          </div>
        )}

        {(vpn.recoveryRequired || vpn.error) && (
          <div className="flex items-center justify-between gap-3 border-t apple-divider bg-[#FF3B30]/[0.05] px-4 py-2 text-xs">
            <span className="flex min-w-0 items-center gap-2 text-[#C93400] dark:text-[#FF6961]">
              <AlertTriangle className="size-3.5 shrink-0" />
              <span className="truncate">
                {vpn.recoveryRequired
                  ? "部分系统网络项恢复未确认，建议查看详情或重连恢复"
                  : vpn.error}
              </span>
            </span>
            <GlassDialog>
              <GlassDialogTrigger
                asChild
                className="shrink-0 cursor-pointer text-xs font-medium text-[#007AFF] hover:underline dark:text-[#0A84FF]"
              >
                <button type="button">查看详情 ›</button>
              </GlassDialogTrigger>
              <GlassDialogContent>
                <GlassDialogIcon className="bg-[#FF3B30]/15 text-[#FF3B30]">
                  <AlertTriangle />
                </GlassDialogIcon>
                <GlassDialogTitle>
                  {vpn.recoveryRequired ? "网络恢复异常" : "连接错误详情"}
                </GlassDialogTitle>
                <GlassDialogDescription>
                  {vpn.recoveryRequired
                    ? "系统网络配置尚未完全确认恢复，可尝试再次断开恢复或重启网络。"
                    : vpn.error || ""}
                </GlassDialogDescription>
                {vpn.restoreFailures && vpn.restoreFailures.length > 0 && (
                  <ul className="mt-2 max-h-44 list-disc space-y-1 overflow-y-auto rounded-xl bg-black/5 py-2 pr-3 pl-7 text-xs text-neutral-700 dark:bg-white/10 dark:text-neutral-200">
                    {vpn.restoreFailures.map((item, idx) => (
                      <li key={idx} className="break-all">
                        {item}
                      </li>
                    ))}
                  </ul>
                )}
                <GlassDialogFooter>
                  <GlassDialogClose variant="solid">知道了</GlassDialogClose>
                </GlassDialogFooter>
              </GlassDialogContent>
            </GlassDialog>
          </div>
        )}

        {showCredError && snapshot.credentialError && (
          <div className="flex items-center justify-between gap-2 border-t apple-divider bg-[#FF9500]/[0.06] px-4 py-2 text-xs">
            <span className="flex min-w-0 items-center gap-2 text-[#B25000] dark:text-[#FF9F0A]">
              <AlertCircle className="size-3.5 shrink-0" />
              <span className="truncate">{snapshot.credentialError}</span>
            </span>
            <div className="flex shrink-0 items-center gap-2">
              <button
                type="button"
                onClick={() => app.setActivePage("account")}
                className="cursor-pointer font-medium text-[#007AFF] hover:underline dark:text-[#0A84FF]"
              >
                去账号页 ›
              </button>
              <button
                type="button"
                aria-label="关闭凭据提示"
                onClick={() => setDismissedCredErr(snapshot.credentialError || "")}
                className="flex size-5 cursor-pointer items-center justify-center rounded text-neutral-400 hover:bg-black/5 hover:text-neutral-700 dark:hover:bg-white/10 dark:hover:text-neutral-200"
              >
                <X className="size-3" />
              </button>
            </div>
          </div>
        )}

        {!showCredError && showMissingCredHint && (
          <div className="flex items-center justify-between gap-3 border-t apple-divider px-4 py-2 text-xs">
            <span className="flex items-center gap-2 text-[#B25000] dark:text-[#FF9F0A]">
              <AlertCircle className="size-3.5 shrink-0" />
              <span>{missingUsername ? "尚未填写校园网学工号" : "尚未填写或保存校园网密码"}</span>
            </span>
            <button
              type="button"
              onClick={() => app.setActivePage("account")}
              className="inline-flex shrink-0 cursor-pointer items-center gap-0.5 font-medium text-[#007AFF] hover:underline dark:text-[#0A84FF]"
            >
              <span>前往账号</span>
              <ChevronRight className="size-3" />
            </button>
          </div>
        )}
      </div>

      <DiagnosticsPanel
        connected={vpn.connected}
        checking={diagnostics.checking}
        updatedAt={diagnostics.updatedAt}
        probes={diagnostics.probes}
        onRefresh={app.refreshDiagnostics}
      />

      <section>
        {showTrafficGraphs ? (
          <>
            <h2 className="apple-section-title">实时流量</h2>
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <TrafficCard
                direction="download"
                bps={traffic.downloadBps}
                totalBytes={traffic.downloadBytes}
                history={traffic.downHistory}
              />
              <TrafficCard
                direction="upload"
                bps={traffic.uploadBps}
                totalBytes={traffic.uploadBytes}
                history={traffic.uploadHistory}
              />
            </div>
          </>
        ) : (
          <>
            <h2 className="apple-section-title">实时流量</h2>
            <div className="apple-group flex min-h-11 items-center justify-between gap-3 px-4 py-2.5 text-[13px] text-neutral-500 dark:text-neutral-400">
              <span className="flex items-center gap-2.5">
                <ArrowDownUp className="size-4 shrink-0 opacity-70" />
                <span>连接后显示实时速率</span>
              </span>
              <span className="text-xs text-neutral-400 dark:text-neutral-500">
                {hasPreviousTraffic
                  ? `累计 ↓ ${formatBytes(traffic.downloadBytes)} · ↑ ${formatBytes(traffic.uploadBytes)}`
                  : "最近 60 秒"}
              </span>
            </div>
          </>
        )}
      </section>

      {vpn.connected && (
        <section>
          <h2 className="apple-section-title">会话信息</h2>
          <div className="apple-group divide-y apple-divider overflow-hidden text-[13px]">
            <div className="flex h-9 items-center justify-between px-4">
              <span className="text-neutral-500 dark:text-neutral-400">账号</span>
              <span className="font-medium text-neutral-900 dark:text-white">
                {preferences.username || app.draftUsername}
              </span>
            </div>
            <div className="flex h-9 items-center justify-between px-4">
              <span className="text-neutral-500 dark:text-neutral-400">认证方式</span>
              <span className="font-medium text-neutral-900 dark:text-white">
                {methodLabel(preferences.method)}
              </span>
            </div>
            <div className="flex h-9 items-center justify-between px-4">
              <span className="text-neutral-500 dark:text-neutral-400">网关</span>
              <span className="font-mono text-xs font-medium text-neutral-900 dark:text-white">
                {snapshot.gateway}
              </span>
            </div>
            {vpn.iface && (
              <div className="flex h-9 items-center justify-between px-4">
                <span className="text-neutral-500 dark:text-neutral-400">隧道接口</span>
                <span className="font-mono text-xs font-medium text-neutral-900 dark:text-white">
                  {vpn.iface}
                </span>
              </div>
            )}
          </div>
        </section>
      )}
    </div>
  );
}
