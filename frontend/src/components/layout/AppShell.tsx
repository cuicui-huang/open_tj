import { useEffect, useState, type ReactNode } from "react";
import {
  Activity,
  ChevronRight,
  Ellipsis,
  Power,
  RefreshCw,
  ScrollText,
  Settings,
  UserRound,
} from "lucide-react";
import { GlassTabs } from "@/components/liquid-glass";
import {
  GlassDropdownMenu,
  GlassDropdownMenuContent,
  GlassDropdownMenuItem,
  GlassDropdownMenuSeparator,
  GlassDropdownMenuTrigger,
} from "@/components/liquid-glass/glass-dropdown-menu";
import {
  GlassPopover,
  GlassPopoverClose,
  GlassPopoverContent,
  GlassPopoverDescription,
  GlassPopoverTitle,
  GlassPopoverTrigger,
} from "@/components/liquid-glass/glass-popover";
import { toast } from "@/components/liquid-glass/glass-toast";
import type { AppStateContext } from "@/hooks/useAppState";
import type { PageTab } from "@/hooks/useShortcuts";
import { formatDuration } from "@/utils/format";

interface AppShellProps {
  app: AppStateContext;
  theme: "light" | "dark";
  children: ReactNode;
}

const NAV_OPTIONS: {
  value: PageTab;
  label: string;
  shortcut: string;
  icon: ReactNode;
}[] = [
  { value: "overview", label: "概览", shortcut: "⌘1", icon: <Activity className="size-4" /> },
  { value: "account", label: "账号", shortcut: "⌘2", icon: <UserRound className="size-4" /> },
  { value: "logs", label: "日志", shortcut: "⌘3", icon: <ScrollText className="size-4" /> },
  { value: "settings", label: "设置", shortcut: "⌘4", icon: <Settings className="size-4" /> },
];

function useWideLayout(): boolean {
  const [wide, setWide] = useState<boolean>(() => {
    if (typeof window === "undefined") return true;
    if (typeof window.matchMedia === "function") {
      return window.matchMedia("(min-width: 720px)").matches;
    }
    return window.innerWidth >= 720;
  });

  useEffect(() => {
    if (typeof window === "undefined" || typeof window.matchMedia !== "function") {
      return;
    }
    const mq = window.matchMedia("(min-width: 720px)");
    const update = () => setWide(mq.matches);
    update();
    mq.addEventListener("change", update);
    return () => mq.removeEventListener("change", update);
  }, []);

  return wide;
}

function useKeyboardOpen(enabled: boolean): boolean {
  const [keyboardOpen, setKeyboardOpen] = useState(false);

  useEffect(() => {
    if (!enabled || typeof window === "undefined" || !window.visualViewport) {
      setKeyboardOpen(false);
      return;
    }
    const vv = window.visualViewport;
    const baseHeight = window.innerHeight;
    const onResize = () => {
      setKeyboardOpen(vv.height > 0 && vv.height < baseHeight * 0.72);
    };
    vv.addEventListener("resize", onResize);
    return () => vv.removeEventListener("resize", onResize);
  }, [enabled]);

  return keyboardOpen;
}

export function AppShell({ app, theme, children }: AppShellProps) {
  const wide = useWideLayout();
  const keyboardOpen = useKeyboardOpen(!wide);
  const [scrolled, setScrolled] = useState(false);
  const snapshot = app.snapshot;

  useEffect(() => {
    setScrolled(false);
  }, [app.activePage]);

  if (!snapshot) return null;

  const { vpn, capabilities, gateway } = snapshot;
  const isMac = capabilities.platform === "darwin";

  const statusDot = vpn.connected
    ? "bg-[#34C759]"
    : vpn.active
      ? "bg-[#007AFF] animate-pulse"
      : vpn.state === "failed" || vpn.recoveryRequired
        ? "bg-[#FF3B30]"
        : "bg-neutral-400 dark:bg-neutral-500";

  const activeNav = NAV_OPTIONS.find((n) => n.value === app.activePage);

  const handleQuickToggle = () => {
    const op = vpn.active ? app.disconnect() : app.connect();
    void op.catch((err) => {
      toast.error(err instanceof Error ? err.message : String(err));
    });
  };

  if (wide) {
    return (
      <div className="tj-ambient-canvas flex h-screen w-screen overflow-hidden">
        <aside className="apple-sidebar relative z-10 flex w-[200px] shrink-0 flex-col justify-between px-2.5 pb-3">
          <div className="flex flex-col">
            <div className={isMac ? "tj-drag-region h-11 shrink-0" : "h-3.5 shrink-0"} />

            <nav
              role="radiogroup"
              aria-label="主导航"
              className="flex flex-col gap-0.5"
            >
              {NAV_OPTIONS.map((item) => {
                const selected = app.activePage === item.value;
                return (
                  <button
                    key={item.value}
                    type="button"
                    role="radio"
                    aria-checked={selected}
                    aria-label={item.label}
                    onClick={() => app.setActivePage(item.value)}
                    className={`group flex h-[34px] w-full cursor-pointer items-center justify-between rounded-[9px] px-2.5 text-[13px] transition-colors outline-none focus-visible:ring-2 focus-visible:ring-[#007AFF] ${
                      selected
                        ? "bg-black/[0.065] font-medium text-neutral-900 dark:bg-white/[0.11] dark:text-white"
                        : "font-normal text-neutral-600 hover:bg-black/[0.035] hover:text-neutral-900 dark:text-neutral-300 dark:hover:bg-white/[0.05] dark:hover:text-white"
                    }`}
                  >
                    <span className="flex items-center gap-2.5">
                      <span
                        className={
                          selected
                            ? "text-[#007AFF] dark:text-[#0A84FF]"
                            : "text-neutral-500 dark:text-neutral-400"
                        }
                      >
                        {item.icon}
                      </span>
                      <span>{item.label}</span>
                    </span>
                    {capabilities.supportsWindowShortcuts && (
                      <span
                        className={`font-sans text-[11px] font-medium text-neutral-400 transition-opacity dark:text-neutral-500 ${
                          selected ? "opacity-100" : "opacity-0 group-hover:opacity-100"
                        }`}
                      >
                        {item.shortcut}
                      </span>
                    )}
                  </button>
                );
              })}
            </nav>
          </div>

          <div className="border-t apple-divider pt-2.5">
            <GlassPopover from="bottom">
              <GlassPopoverTrigger className="!flex !h-9 !w-full !items-center !justify-between !gap-2 !rounded-[10px] !px-2.5 !text-[12px] !font-medium">
                <span className="flex min-w-0 items-center gap-2 text-neutral-800 dark:text-neutral-100">
                  <span className={`size-1.5 shrink-0 rounded-full ${statusDot}`} />
                  <span className="truncate">{vpn.status}</span>
                </span>
                {vpn.connected && vpn.connectedAt ? (
                  <span className="ml-auto shrink-0 font-mono text-[11px] tabular-nums text-neutral-500 dark:text-neutral-400">
                    {formatDuration(vpn.connectedAt)}
                  </span>
                ) : (
                  <ChevronRight className="ml-auto size-3.5 shrink-0 text-neutral-400 dark:text-neutral-500" />
                )}
              </GlassPopoverTrigger>
              <GlassPopoverContent over="edge" side="top" align="start" className="w-60">
                <GlassPopoverTitle>{vpn.status}</GlassPopoverTitle>
                <GlassPopoverDescription>
                  {vpn.detail || `网关：${gateway}`}
                </GlassPopoverDescription>
                <div className="mt-2 flex flex-col gap-1 rounded-xl bg-black/[0.04] p-2.5 text-xs dark:bg-white/[0.06]">
                  <div className="flex justify-between">
                    <span className="text-neutral-500 dark:text-neutral-400">网关</span>
                    <span className="font-medium">{gateway}</span>
                  </div>
                  {vpn.iface && (
                    <div className="flex justify-between">
                      <span className="text-neutral-500 dark:text-neutral-400">接口</span>
                      <span className="font-medium">{vpn.iface}</span>
                    </div>
                  )}
                </div>
                <div className="mt-3 flex items-center justify-between gap-2">
                  <GlassPopoverClose variant="solid" onClick={handleQuickToggle}>
                    {vpn.active ? "断开连接" : "立即连接"}
                  </GlassPopoverClose>
                  {capabilities.supportsTray && (
                    <GlassPopoverClose variant="quiet" onClick={() => void app.quitApp()}>
                      退出应用
                    </GlassPopoverClose>
                  )}
                </div>
              </GlassPopoverContent>
            </GlassPopover>
          </div>
        </aside>

        <div className="relative z-10 flex min-w-0 flex-1 flex-col">
          <header
            className={`tj-drag-region flex h-11 shrink-0 items-center justify-between px-6 transition-colors ${
              scrolled ? "border-b apple-divider" : "border-b border-transparent"
            }`}
          >
            <h1 className="tj-no-drag text-[15px] font-semibold tracking-tight text-neutral-900 dark:text-white">
              {activeNav?.label}
            </h1>
            {vpn.iface && (
              <span className="tj-no-drag font-mono text-[11px] font-medium text-neutral-500 dark:text-neutral-400">
                {vpn.iface}
              </span>
            )}
          </header>

          <main
            onScroll={(e) => setScrolled(e.currentTarget.scrollTop > 4)}
            className="tj-scroll min-h-0 flex-1 overflow-y-auto px-6 pt-1.5 pb-6"
          >
            <div className="mx-auto w-full max-w-[660px]">{children}</div>
          </main>
        </div>
      </div>
    );
  }

  return (
    <div className="tj-ambient-canvas flex h-screen w-screen flex-col overflow-hidden">
      <header
        className={`tj-drag-region relative z-20 flex min-h-11 shrink-0 items-center justify-between pb-2 ${
          isMac ? "pl-[78px] pr-4" : "px-4"
        }`}
        style={{ paddingTop: "max(0.65rem, var(--safe-top))" }}
      >
        <div className="tj-no-drag flex items-center gap-2">
          <span className="text-[15px] font-semibold tracking-tight text-neutral-900 dark:text-white">
            {activeNav?.label}
          </span>
          <span className="inline-flex items-center gap-1 rounded-full bg-black/[0.05] px-2 py-0.5 text-[11px] font-medium text-neutral-600 dark:bg-white/[0.09] dark:text-neutral-300">
            <span className={`size-1.5 rounded-full ${statusDot}`} />
            {vpn.status}
          </span>
        </div>

        <div className="tj-no-drag">
          <GlassDropdownMenu>
            <GlassDropdownMenuTrigger
              aria-label="更多操作"
              className="tj-touch-target !h-8 !px-2.5"
            >
              <Ellipsis className="size-4" />
            </GlassDropdownMenuTrigger>
            <GlassDropdownMenuContent align="end">
              <GlassDropdownMenuItem onSelect={handleQuickToggle}>
                <Power className="mr-2 size-4" />
                {vpn.active ? "断开连接" : "连接 VPN"}
              </GlassDropdownMenuItem>
              {vpn.connected && (
                <GlassDropdownMenuItem
                  onSelect={() => {
                    void app.refreshDiagnostics().catch((err) => {
                      toast.error(err instanceof Error ? err.message : String(err));
                    });
                  }}
                >
                  <RefreshCw className="mr-2 size-4" />
                  重新检测校园网
                </GlassDropdownMenuItem>
              )}
              <GlassDropdownMenuSeparator />
              <GlassDropdownMenuItem onSelect={() => app.setActivePage("account")}>
                账号管理
              </GlassDropdownMenuItem>
              <GlassDropdownMenuItem onSelect={() => app.setActivePage("logs")}>
                查看日志
              </GlassDropdownMenuItem>
              <GlassDropdownMenuItem onSelect={() => app.setActivePage("settings")}>
                应用设置
              </GlassDropdownMenuItem>
            </GlassDropdownMenuContent>
          </GlassDropdownMenu>
        </div>
      </header>

      <main
        className="tj-scroll relative z-10 min-h-0 flex-1 overflow-y-auto px-4 pt-1"
        style={{ paddingBottom: keyboardOpen ? "1rem" : "calc(5.25rem + var(--safe-bottom))" }}
      >
        <div className="mx-auto w-full max-w-[640px]">{children}</div>
      </main>

      {!keyboardOpen && (
        <nav
          aria-label="底部导航"
          className="pointer-events-none fixed inset-x-0 z-30 flex justify-center px-3"
          style={{ bottom: "max(0.75rem, var(--safe-bottom))" }}
        >
          <div className="pointer-events-auto tj-frosted-surface rounded-full p-1 shadow-lg">
            <GlassTabs<PageTab>
              key={theme}
              aria-label="主导航"
              size="md"
              value={app.activePage}
              onValueChange={app.setActivePage}
              options={NAV_OPTIONS}
            />
          </div>
        </nav>
      )}
    </div>
  );
}
