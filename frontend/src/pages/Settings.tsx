import { useState } from "react";
import { ChevronRight, ShieldCheck } from "lucide-react";
import { GlassTabs } from "@/components/liquid-glass";
import {
  GlassDialog,
  GlassDialogClose,
  GlassDialogContent,
  GlassDialogDescription,
  GlassDialogFooter,
  GlassDialogTitle,
  GlassDialogTrigger,
} from "@/components/liquid-glass/glass-dialog";
import { toast } from "@/components/liquid-glass/glass-toast";
import { Switch } from "@/components/liquid-glass/controls/Switch";
import type { AppStateContext } from "@/hooks/useAppState";

interface SettingsPageProps {
  app: AppStateContext;
  theme: "light" | "dark";
}

type AppearanceMode = "system" | "light" | "dark";

export function SettingsPage({ app, theme }: SettingsPageProps) {
  const snapshot = app.snapshot;
  const [licensesOpen, setLicensesOpen] = useState(false);

  if (!snapshot) return null;

  const { preferences, capabilities } = snapshot;

  const savePreference = async (patch: Parameters<AppStateContext["updatePreferences"]>[0]) => {
    try {
      await app.updatePreferences(patch);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : String(err));
    }
  };

  const appearance = (preferences.appearance || "system") as AppearanceMode;

  return (
    <div className="flex flex-col gap-5 pb-6">
      <section>
        <h2 className="apple-section-title">常规</h2>
        <div className="apple-group divide-y apple-divider overflow-hidden">
          {capabilities.supportsOpenAtLogin && (
            <div className="flex items-center justify-between gap-4 px-4 py-2.5">
              <div className="min-w-0">
                <div className="text-[13px] font-medium text-neutral-900 dark:text-white">
                  开机自启
                </div>
                <div className="text-[11px] text-neutral-500 dark:text-neutral-400">
                  登录后自动启动并常驻菜单栏
                </div>
              </div>
              <Switch
                checked={preferences.openAtLogin}
                theme={theme}
                color="#007AFF"
                size="sm"
                label=""
                onChange={(checked) => {
                  void savePreference({ openAtLogin: checked });
                }}
              />
            </div>
          )}

          <div className="flex items-center justify-between gap-4 px-4 py-2.5">
            <div className="min-w-0">
              <div className="text-[13px] font-medium text-neutral-900 dark:text-white">
                连接成功通知
              </div>
              <div className="text-[11px] text-neutral-500 dark:text-neutral-400">
                隧道建立或自动重连成功时发送系统通知
              </div>
            </div>
            <Switch
              checked={preferences.notifyOnConnect}
              theme={theme}
              color="#34C759"
              size="sm"
              label=""
              onChange={(checked) => {
                void savePreference({ notifyOnConnect: checked });
              }}
            />
          </div>

          <div className="flex flex-wrap items-center justify-between gap-3 px-4 py-2.5">
            <div className="text-[13px] font-medium text-neutral-900 dark:text-white">外观</div>
            <GlassTabs<AppearanceMode>
              key={theme}
              aria-label="外观模式"
              size="sm"
              value={appearance}
              onValueChange={(next) => {
                void savePreference({ appearance: next });
              }}
              options={[
                { value: "system", label: "跟随系统" },
                { value: "light", label: "浅色" },
                { value: "dark", label: "深色" },
              ]}
            />
          </div>
        </div>
      </section>

      <section>
        <h2 className="apple-section-title">连接</h2>
        <div className="apple-group overflow-hidden">
          <div className="flex items-center justify-between gap-4 px-4 py-2.5">
            <div className="min-w-0">
              <div className="text-[13px] font-medium text-neutral-900 dark:text-white">
                启动时自动连接
              </div>
              <div className="text-[11px] text-neutral-500 dark:text-neutral-400">
                需在账号页开启“记住密码”并保存完整凭据
              </div>
            </div>
            <Switch
              checked={preferences.autoConnect}
              theme={theme}
              color="#007AFF"
              size="sm"
              label=""
              onChange={(checked) => {
                void savePreference({ autoConnect: checked });
              }}
            />
          </div>
        </div>
      </section>

      {(capabilities.supportsVpnPermission || capabilities.supportsNotifyPermission) && (
        <section>
          <h2 className="apple-section-title">系统权限</h2>
          <div className="apple-group divide-y apple-divider overflow-hidden text-[13px]">
            {capabilities.supportsVpnPermission && (
              <div className="flex items-center justify-between gap-3 px-4 py-2.5">
                <div className="min-w-0">
                  <div className="font-medium text-neutral-900 dark:text-white">VPN 系统授权</div>
                  <div className="text-[11px] text-neutral-500 dark:text-neutral-400">
                    {capabilities.vpnAuthorized ? "已授予 VpnService 权限" : "需要授权建立 VPN 隧道"}
                  </div>
                </div>
                {capabilities.vpnAuthorized ? (
                  <span className="inline-flex items-center gap-1 text-xs font-medium text-[#248A3D] dark:text-[#30D158]">
                    <ShieldCheck className="size-3.5" />
                    已授权
                  </span>
                ) : (
                  <button
                    type="button"
                    onClick={() => {
                      void app.requestVpnPermission().then((ok) => {
                        if (ok) toast.success("VPN 权限已就绪");
                        else toast.error("未授予 VPN 权限");
                      });
                    }}
                    className="cursor-pointer text-xs font-medium text-[#007AFF] hover:underline dark:text-[#0A84FF]"
                  >
                    前往授权 ›
                  </button>
                )}
              </div>
            )}

            {capabilities.supportsNotifyPermission && (
              <div className="flex items-center justify-between gap-3 px-4 py-2.5">
                <div className="min-w-0">
                  <div className="font-medium text-neutral-900 dark:text-white">通知权限</div>
                  <div className="text-[11px] text-neutral-500 dark:text-neutral-400">
                    {capabilities.notificationAuthorized
                      ? "可在通知栏显示状态与快捷断开"
                      : "未开启前台连接通知"}
                  </div>
                </div>
                {capabilities.notificationAuthorized ? (
                  <span className="text-xs font-medium text-[#248A3D] dark:text-[#30D158]">
                    已开启
                  </span>
                ) : (
                  <button
                    type="button"
                    onClick={() => {
                      void app.requestNotificationPermission().then((ok) => {
                        if (ok) toast.success("通知权限已开启");
                        else toast.error("未授予通知权限");
                      });
                    }}
                    className="cursor-pointer text-xs font-medium text-[#007AFF] hover:underline dark:text-[#0A84FF]"
                  >
                    前往授权 ›
                  </button>
                )}
              </div>
            )}

            <div className="flex h-10 items-center justify-between px-4">
              <span className="font-medium text-neutral-900 dark:text-white">底层物理网络</span>
              <span className="text-xs text-neutral-500 dark:text-neutral-400">
                {capabilities.networkAvailable
                  ? capabilities.networkTransport || "已联网"
                  : "暂无可用网络"}
              </span>
            </div>
          </div>
        </section>
      )}

      <section>
        <h2 className="apple-section-title">关于</h2>
        <div className="apple-group divide-y apple-divider overflow-hidden text-[13px]">
          <div className="flex h-10 items-center justify-between px-4">
            <span className="text-neutral-800 dark:text-neutral-100">版本</span>
            <span className="font-mono text-xs text-neutral-500 dark:text-neutral-400">
              {snapshot.version}
            </span>
          </div>
          <div className="flex h-10 items-center justify-between px-4">
            <span className="text-neutral-800 dark:text-neutral-100">网关</span>
            <span className="font-mono text-xs text-neutral-500 dark:text-neutral-400">
              {snapshot.gateway}
            </span>
          </div>
          <div className="flex h-10 items-center justify-between px-4">
            <span className="text-neutral-800 dark:text-neutral-100">运行平台</span>
            <span className="text-xs text-neutral-500 dark:text-neutral-400">
              {capabilities.platform === "darwin" ? "macOS" : "Android"}
            </span>
          </div>

          <GlassDialog open={licensesOpen} onOpenChange={setLicensesOpen}>
            <GlassDialogTrigger asChild>
              <button
                type="button"
                className="flex h-10 w-full cursor-pointer items-center justify-between px-4 text-left transition-colors hover:bg-black/[0.025] dark:hover:bg-white/[0.04]"
              >
                <span className="text-neutral-800 dark:text-neutral-100">开源许可</span>
                <span className="inline-flex items-center gap-1 text-xs text-neutral-500 dark:text-neutral-400">
                  <span>{app.licenses.length} 项声明</span>
                  <ChevronRight className="size-3.5" />
                </span>
              </button>
            </GlassDialogTrigger>
            <GlassDialogContent>
              <GlassDialogTitle>开源许可声明</GlassDialogTitle>
              <GlassDialogDescription>
                Open TJ 跨平台客户端包含并使用了以下开源项目：
              </GlassDialogDescription>
              <div className="mt-2 max-h-64 divide-y apple-divider overflow-y-auto rounded-xl border apple-divider">
                {app.licenses.map((item) => (
                  <div key={item.name} className="px-3.5 py-2.5 text-xs">
                    <div className="flex items-center justify-between gap-2 font-medium text-neutral-900 dark:text-white">
                      <span>{item.name}</span>
                      <span className="font-mono text-[11px] text-neutral-500 dark:text-neutral-400">
                        {item.license}
                      </span>
                    </div>
                    <p className="mt-0.5 text-[11px] text-neutral-500 dark:text-neutral-400">
                      {item.detail}
                    </p>
                  </div>
                ))}
              </div>
              <GlassDialogFooter>
                <GlassDialogClose variant="solid">完成</GlassDialogClose>
              </GlassDialogFooter>
            </GlassDialogContent>
          </GlassDialog>
        </div>
      </section>
    </div>
  );
}
