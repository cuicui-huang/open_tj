import { ArrowDown, ArrowUp, ExternalLink, Power } from "lucide-react";
import { GlassButton, GlassCard } from "@/components/liquid-glass";
import { toast } from "@/components/liquid-glass/glass-toast";
import { ConnectionOrb } from "@/components/vpn/ConnectionOrb";
import type { AppStateContext } from "@/hooks/useAppState";
import { formatDuration, rateParts } from "@/utils/format";

interface TrayViewProps {
  app: AppStateContext;
}

export function TrayView({ app }: TrayViewProps) {
  const snapshot = app.snapshot;
  if (!snapshot) {
    return (
      <div className="tj-ambient-canvas flex h-screen w-screen items-center justify-center p-4">
        <span className="text-xs text-neutral-500 dark:text-neutral-400">正在加载状态…</span>
      </div>
    );
  }

  const { vpn, traffic } = snapshot;
  const down = rateParts(traffic.downloadBps);
  const up = rateParts(traffic.uploadBps);
  const duration = vpn.connected && vpn.connectedAt ? formatDuration(vpn.connectedAt) : "00:00";

  const handleToggle = async () => {
    try {
      if (vpn.active) {
        await app.disconnect();
      } else {
        await app.connect();
      }
    } catch (err) {
      toast.error(err instanceof Error ? err.message : String(err));
    }
  };

  return (
    <div className="tj-ambient-canvas flex h-screen w-screen flex-col justify-between gap-3 p-3.5">
      <div className="tj-ambient-orb tj-ambient-orb-1" />
      <div className="tj-ambient-orb tj-ambient-orb-2" />

      <GlassCard className="relative z-10 flex flex-1 flex-col items-center justify-between gap-3 rounded-[24px] p-4">
        <ConnectionOrb state={vpn.state} status={vpn.status} duration={duration} compact />

        <div className="grid w-full grid-cols-2 gap-2 text-xs">
          <div className="flex items-center justify-between rounded-2xl bg-black/[0.04] px-3 py-2 dark:bg-white/[0.06]">
            <span className="flex items-center gap-1 text-neutral-500 dark:text-neutral-400">
              <ArrowDown className="size-3.5 text-[#007AFF]" />
              下载
            </span>
            <span className="font-semibold tabular-nums text-neutral-900 dark:text-white">
              {down.text} {down.unit}
            </span>
          </div>
          <div className="flex items-center justify-between rounded-2xl bg-black/[0.04] px-3 py-2 dark:bg-white/[0.06]">
            <span className="flex items-center gap-1 text-neutral-500 dark:text-neutral-400">
              <ArrowUp className="size-3.5 text-[#34C759]" />
              上传
            </span>
            <span className="font-semibold tabular-nums text-neutral-900 dark:text-white">
              {up.text} {up.unit}
            </span>
          </div>
        </div>

        <GlassButton
          material="tinted"
          size="md"
          disabled={vpn.stopping}
          className={`w-full ${
            vpn.connected
              ? "bg-[#FF3B30] text-white"
              : vpn.active
                ? "bg-[#FF9500] text-white"
                : "bg-[#007AFF] text-white"
          }`}
          onClick={handleToggle}
        >
          {vpn.stopping ? "正在断开…" : vpn.connected ? "断开连接" : vpn.active ? "取消连接" : "立即连接"}
        </GlassButton>
      </GlassCard>

      <div className="relative z-10 grid grid-cols-2 gap-2">
        <GlassButton
          size="sm"
          icon={<ExternalLink />}
          className="w-full"
          onClick={() => app.openMainWindow()}
        >
          打开主窗口
        </GlassButton>
        <GlassButton
          size="sm"
          icon={<Power />}
          className="w-full text-[#FF3B30]"
          onClick={() => app.quitApp()}
        >
          退出 Open TJ
        </GlassButton>
      </div>
    </div>
  );
}
