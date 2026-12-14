import { useMemo, useState } from "react";
import { Copy, Search, Trash2, X } from "lucide-react";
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
import { VirtualLogList } from "@/components/vpn/VirtualLogList";
import type { AppStateContext } from "@/hooks/useAppState";
import { formatLogLine } from "@/utils/format";

interface LogsPageProps {
  app: AppStateContext;
  theme: "light" | "dark";
}

type LevelFilter = "all" | "info" | "warning" | "error";

export function LogsPage({ app }: LogsPageProps) {
  const snapshot = app.snapshot;
  const [level, setLevel] = useState<LevelFilter>("all");
  const [searchQuery, setSearchQuery] = useState("");
  const [follow, setFollow] = useState(true);

  const entries = snapshot?.logs.entries ?? [];
  const warnings = snapshot?.logs.warnings ?? 0;
  const errors = snapshot?.logs.errors ?? 0;

  const filtered = useMemo(() => {
    const q = searchQuery.trim().toLowerCase();
    return entries.filter((entry) => {
      if (level !== "all" && entry.level !== level) return false;
      if (!q) return true;
      return (
        entry.message.toLowerCase().includes(q) ||
        entry.component.toLowerCase().includes(q) ||
        entry.level.toLowerCase().includes(q)
      );
    });
  }, [entries, level, searchQuery]);

  const copyText = async (text: string, label: string) => {
    try {
      if (navigator.clipboard && typeof navigator.clipboard.writeText === "function") {
        await navigator.clipboard.writeText(text);
        toast.success(label);
        return;
      }
      toast.error("当前环境不支持剪贴板写入");
    } catch {
      toast.error("复制失败");
    }
  };

  if (!snapshot) return null;

  const levels: { value: LevelFilter; label: string }[] = [
    { value: "all", label: `全部 (${entries.length})` },
    { value: "info", label: "信息" },
    { value: "warning", label: warnings > 0 ? `警告 (${warnings})` : "警告" },
    { value: "error", label: errors > 0 ? `错误 (${errors})` : "错误" },
  ];

  return (
    <div className="flex h-full flex-col gap-3 pb-2">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="apple-group flex h-8 min-w-[180px] flex-1 items-center gap-1.5 rounded-lg px-2.5">
          <Search className="size-3.5 shrink-0 text-neutral-400" />
          <input
            type="search"
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
            placeholder="搜索日志…"
            aria-label="搜索日志"
            className="w-full bg-transparent text-xs text-neutral-900 placeholder:text-neutral-400 focus:outline-none dark:text-white dark:placeholder:text-neutral-500"
          />
          {searchQuery && (
            <button
              type="button"
              aria-label="清空搜索"
              onClick={() => setSearchQuery("")}
              className="flex size-4 shrink-0 cursor-pointer items-center justify-center rounded-full text-neutral-400 hover:text-neutral-700 dark:hover:text-neutral-200"
            >
              <X className="size-3" />
            </button>
          )}
        </div>

        <div className="flex flex-wrap items-center gap-1.5">
          <div
            role="group"
            aria-label="日志级别筛选"
            className="inline-flex h-8 items-center rounded-lg bg-black/[0.045] p-0.5 text-xs dark:bg-white/[0.07]"
          >
            {levels.map((item) => {
              const active = level === item.value;
              return (
                <button
                  key={item.value}
                  type="button"
                  aria-pressed={active}
                  onClick={() => setLevel(item.value)}
                  className={`h-7 cursor-pointer rounded-[6px] px-2.5 font-medium transition-colors ${
                    active
                      ? "bg-white text-neutral-900 shadow-xs dark:bg-white/15 dark:text-white"
                      : "text-neutral-600 hover:text-neutral-900 dark:text-neutral-400 dark:hover:text-white"
                  }`}
                >
                  {item.label}
                </button>
              );
            })}
          </div>

          <button
            type="button"
            aria-pressed={follow}
            onClick={() => setFollow((prev) => !prev)}
            className={`h-8 cursor-pointer rounded-lg border px-2.5 text-xs font-medium transition-colors ${
              follow
                ? "border-[#007AFF]/35 bg-[#007AFF]/10 text-[#007AFF] dark:text-[#0A84FF]"
                : "apple-divider bg-transparent text-neutral-600 hover:bg-black/4 dark:text-neutral-400 dark:hover:bg-white/6"
            }`}
          >
            跟随
          </button>

          <button
            type="button"
            disabled={filtered.length === 0}
            aria-label="复制全部筛选日志"
            onClick={() => {
              const payload = filtered.map(formatLogLine).join("\n");
              void copyText(payload, `已复制 ${filtered.length} 条日志`);
            }}
            className="apple-group flex h-8 cursor-pointer items-center gap-1 rounded-lg px-2.5 text-xs font-medium text-neutral-700 hover:bg-black/4 disabled:cursor-not-allowed disabled:opacity-40 dark:text-neutral-200 dark:hover:bg-white/8"
          >
            <Copy className="size-3.5" />
            <span>复制</span>
          </button>

          <GlassDialog alert>
            <GlassDialogTrigger asChild disabled={entries.length === 0}>
              <button
                type="button"
                disabled={entries.length === 0}
                className="apple-group flex h-8 cursor-pointer items-center gap-1 rounded-lg px-2.5 text-xs font-medium text-[#FF3B30] hover:bg-[#FF3B30]/8 disabled:cursor-not-allowed disabled:opacity-40"
              >
                <Trash2 className="size-3.5" />
                <span>清空</span>
              </button>
            </GlassDialogTrigger>
            <GlassDialogContent>
              <GlassDialogIcon className="bg-[#FF3B30]/15 text-[#FF3B30]">
                <Trash2 />
              </GlassDialogIcon>
              <GlassDialogTitle>清空内存日志？</GlassDialogTitle>
              <GlassDialogDescription>
                将清除当前界面展示的 {entries.length} 条日志记录；macOS 本地历史日志归档不受影响。
              </GlassDialogDescription>
              <GlassDialogFooter>
                <GlassDialogClose>取消</GlassDialogClose>
                <GlassDialogClose
                  variant="destructive"
                  onClick={() => {
                    void app
                      .clearLogs()
                      .then(() => toast.success("日志已清空"))
                      .catch((err) => toast.error(err instanceof Error ? err.message : String(err)));
                  }}
                >
                  清空日志
                </GlassDialogClose>
              </GlassDialogFooter>
            </GlassDialogContent>
          </GlassDialog>
        </div>
      </div>

      <div className="apple-group flex min-h-[300px] flex-1 flex-col overflow-hidden">
        <VirtualLogList
          entries={filtered}
          follow={follow}
          onCopyEntry={(line) => {
            void copyText(line, "已复制该条日志");
          }}
        />
      </div>
    </div>
  );
}
