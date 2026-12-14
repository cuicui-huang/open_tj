import { useCallback, useMemo } from "react";
import { GlassButton, GlassCard, GlassStyles } from "@/components/liquid-glass";
import { GlassToaster, toast } from "@/components/liquid-glass/glass-toast";
import { AppShell } from "@/components/layout/AppShell";
import { TrayView } from "@/components/layout/TrayView";
import { useAppState } from "@/hooks/useAppState";
import { useShortcuts } from "@/hooks/useShortcuts";
import { useTheme } from "@/hooks/useTheme";
import { useVisibility } from "@/hooks/useVisibility";
import { useWebGL2 } from "@/hooks/useWebGL2";
import { AccountPage } from "@/pages/Account";
import { LogsPage } from "@/pages/Logs";
import { OverviewPage } from "@/pages/Overview";
import { SettingsPage } from "@/pages/Settings";

interface AppProps {
  initialView?: "main" | "tray";
}

export function App({ initialView }: AppProps) {
  const isTray = useMemo(() => {
    if (initialView) return initialView === "tray";
    if (typeof window === "undefined") return false;
    return new URLSearchParams(window.location.search).get("view") === "tray";
  }, [initialView]);

  const handleError = useCallback((msg: string) => {
    toast.error(msg);
  }, []);

  const app = useAppState(handleError);
  const theme = useTheme(app.snapshot?.preferences.appearance ?? "system");
  useWebGL2();
  const hidden = useVisibility();

  useShortcuts(
    Boolean(!isTray && app.snapshot?.capabilities.supportsWindowShortcuts),
    app.activePage,
    app.setActivePage
  );

  return (
    <>
      <GlassStyles />
      <GlassToaster title="Open TJ" labels={{ less: "收起", clear: "清空" }} />
      {isTray ? (
        <TrayView app={app} />
      ) : app.loading || !app.snapshot ? (
        <div className="tj-ambient-canvas flex h-screen w-screen items-center justify-center p-6">
          <div className="tj-ambient-orb tj-ambient-orb-1" />
          <div className="tj-ambient-orb tj-ambient-orb-2" />
          <GlassCard className="relative z-10 flex flex-col items-center gap-3 rounded-[24px] px-8 py-6 text-center">
            <div className="size-6 animate-spin rounded-full border-2 border-[#007AFF] border-t-transparent" />
            <p className="text-sm font-medium text-neutral-700 dark:text-neutral-200">
              {app.loading ? "正在连接 Open TJ 服务…" : "无法获取应用状态"}
            </p>
            {!app.loading && !app.snapshot && (
              <GlassButton size="sm" onClick={() => void app.resync()}>
                重试
              </GlassButton>
            )}
          </GlassCard>
        </div>
      ) : (
        <AppShell key={theme} app={app} theme={theme}>
          {app.activePage === "overview" && <OverviewPage app={app} hidden={hidden} />}
          {app.activePage === "account" && <AccountPage app={app} theme={theme} />}
          {app.activePage === "logs" && <LogsPage app={app} theme={theme} />}
          {app.activePage === "settings" && <SettingsPage app={app} theme={theme} />}
        </AppShell>
      )}
    </>
  );
}

export default App;
