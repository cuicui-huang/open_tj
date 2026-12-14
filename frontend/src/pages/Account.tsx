import { useState } from "react";
import { Eye, EyeOff, KeyRound, Lock, ShieldCheck, X } from "lucide-react";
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
import { GlassSelect } from "@/components/liquid-glass/glass-select";
import { toast } from "@/components/liquid-glass/glass-toast";
import { Switch } from "@/components/liquid-glass/controls/Switch";
import type { AppStateContext } from "@/hooks/useAppState";
import { AUTH_METHODS } from "@/utils/format";

interface AccountPageProps {
  app: AppStateContext;
  theme: "light" | "dark";
}

export function AccountPage({ app, theme }: AccountPageProps) {
  const snapshot = app.snapshot;
  const [showPassword, setShowPassword] = useState(false);

  if (!snapshot) return null;

  const { vpn, hasStoredCredential, credentialError, loginError } = snapshot;
  const locked = vpn.active;

  const methodOptions = AUTH_METHODS.map((m) => ({
    value: m.value,
    label: m.label,
  }));

  const passwordPlaceholder =
    hasStoredCredential && app.draftRemember
      ? "已保存凭据（留空直接使用）"
      : "请输入校园网密码";

  const handleConnect = async () => {
    try {
      await app.connect();
      toast.success("正在建立校园 VPN 连接");
      app.setActivePage("overview");
    } catch (err) {
      toast.error(err instanceof Error ? err.message : String(err));
    }
  };

  return (
    <div className="flex flex-col gap-4 pb-6">
      {locked && (
        <div className="apple-group flex items-center gap-2.5 border-[#007AFF]/25 bg-[#007AFF]/[0.07] px-4 py-2.5 text-xs text-neutral-700 dark:text-neutral-200">
          <Lock className="size-3.5 shrink-0 text-[#007AFF] dark:text-[#0A84FF]" />
          <span>连接期间账号已锁定，如需修改或清除凭据请先断开连接。</span>
        </div>
      )}

      {(loginError || credentialError) && (
        <div className="apple-group flex items-start gap-2.5 border-[#FF3B30]/25 bg-[#FF3B30]/[0.07] px-4 py-2.5 text-xs">
          <KeyRound className="mt-0.5 size-3.5 shrink-0 text-[#FF3B30]" />
          <div className="text-neutral-700 dark:text-neutral-200">
            <span className="font-medium text-[#D70015] dark:text-[#FF6961]">
              {credentialError ? "系统凭据提示：" : "身份验证未通过："}
            </span>
            <span>{credentialError || loginError}</span>
          </div>
        </div>
      )}

      <section>
        <div className="mb-1.5 flex items-center justify-between px-3">
          <h2 className="text-xs font-medium text-neutral-500 dark:text-neutral-400">
            校园网账号
          </h2>
          {hasStoredCredential && (
            <span className="inline-flex items-center gap-1 text-[11px] font-medium text-[#248A3D] dark:text-[#30D158]">
              <ShieldCheck className="size-3" />
              已保存系统凭据
            </span>
          )}
        </div>

        <div className="apple-group divide-y apple-divider overflow-hidden">
          <label className="flex min-h-11 items-center gap-4 px-4 py-1.5">
            <span className="w-20 shrink-0 text-[13px] font-medium text-neutral-800 dark:text-neutral-100">
              学工号
            </span>
            <div className="flex min-w-0 flex-1 items-center gap-1.5">
              <input
                type="text"
                value={app.draftUsername}
                onChange={(e) => app.setDraftUsername(e.target.value)}
                disabled={locked}
                autoComplete="username"
                placeholder="请输入同济大学学工号"
                aria-label="同济大学学工号"
                className="w-full bg-transparent text-right text-[13px] text-neutral-900 placeholder:text-neutral-400 focus:outline-none disabled:cursor-not-allowed disabled:opacity-50 dark:text-white dark:placeholder:text-neutral-500"
              />
              {app.draftUsername && !locked && (
                <button
                  type="button"
                  aria-label="清空学工号"
                  onClick={() => app.setDraftUsername("")}
                  className="flex size-5 shrink-0 cursor-pointer items-center justify-center rounded-full bg-black/8 text-neutral-500 hover:bg-black/14 hover:text-neutral-800 dark:bg-white/12 dark:text-neutral-300"
                >
                  <X className="size-3" />
                </button>
              )}
            </div>
          </label>

          <label className="flex min-h-11 items-center gap-4 px-4 py-1.5">
            <span className="w-20 shrink-0 text-[13px] font-medium text-neutral-800 dark:text-neutral-100">
              密码
            </span>
            <div className="flex min-w-0 flex-1 items-center gap-1.5">
              <input
                type={showPassword ? "text" : "password"}
                value={app.draftPassword}
                onChange={(e) => app.setDraftPassword(e.target.value)}
                disabled={locked}
                autoComplete="current-password"
                placeholder={passwordPlaceholder}
                aria-label="校园网密码"
                className="w-full bg-transparent text-right text-[13px] text-neutral-900 placeholder:text-neutral-400 focus:outline-none disabled:cursor-not-allowed disabled:opacity-50 dark:text-white dark:placeholder:text-neutral-500"
              />
              <button
                type="button"
                disabled={locked}
                onClick={() => setShowPassword((prev) => !prev)}
                aria-label={showPassword ? "隐藏密码" : "显示密码"}
                className="flex size-6 shrink-0 cursor-pointer items-center justify-center rounded-md text-neutral-400 transition-colors hover:bg-black/5 hover:text-neutral-800 disabled:cursor-not-allowed disabled:opacity-40 dark:hover:bg-white/10 dark:hover:text-white"
              >
                {showPassword ? <EyeOff className="size-3.5" /> : <Eye className="size-3.5" />}
              </button>
            </div>
          </label>

          <div className="flex min-h-11 items-center justify-between gap-4 px-4 py-1.5">
            <span className="w-20 shrink-0 text-[13px] font-medium text-neutral-800 dark:text-neutral-100">
              认证方式
            </span>
            <GlassSelect
              label={<span className="sr-only">认证方式</span>}
              options={methodOptions}
              value={app.draftMethod}
              disabled={locked}
              onValueChange={(next) => {
                if (!next) return;
                app.setDraftMethod(next);
                void app.updatePreferences({ method: next }).catch((err) => {
                  toast.error(err instanceof Error ? err.message : String(err));
                });
              }}
              className="!w-48 !gap-0 [&_[data-glass-host]]:!h-9 [&_[data-glass-host]]:!text-[13px]"
            />
          </div>

          <div className="flex items-center justify-between gap-4 px-4 py-2.5">
            <div className="min-w-0">
              <div className="text-[13px] font-medium text-neutral-900 dark:text-white">
                记住密码
              </div>
              <div className="text-[11px] text-neutral-500 dark:text-neutral-400">
                仅保存至系统钥匙串，不会写入浏览器或本地日志
              </div>
            </div>
            <Switch
              checked={app.draftRemember}
              disabled={locked}
              theme={theme}
              color="#007AFF"
              size="sm"
              label=""
              onChange={(checked) => {
                app.setDraftRemember(checked);
                void app.updatePreferences({ remember: checked }).catch((err) => {
                  toast.error(err instanceof Error ? err.message : String(err));
                });
              }}
            />
          </div>
        </div>
      </section>

      <div className="flex items-center justify-between gap-3 px-1">
        <GlassDialog alert>
          <GlassDialogTrigger
            asChild
            disabled={locked || (!hasStoredCredential && app.draftPassword.length === 0)}
          >
            <button
              type="button"
              disabled={locked || (!hasStoredCredential && app.draftPassword.length === 0)}
              className="cursor-pointer text-[13px] font-medium text-[#FF3B30] hover:underline disabled:cursor-not-allowed disabled:opacity-40"
            >
              清除已保存凭据
            </button>
          </GlassDialogTrigger>
          <GlassDialogContent>
            <GlassDialogIcon className="bg-[#FF3B30]/15 text-[#FF3B30]">
              <KeyRound />
            </GlassDialogIcon>
            <GlassDialogTitle>清除已保存凭据？</GlassDialogTitle>
            <GlassDialogDescription>
              将从系统钥匙串移除密码并关闭“记住密码”，后续连接需要重新输入密码。
            </GlassDialogDescription>
            <GlassDialogFooter>
              <GlassDialogClose>取消</GlassDialogClose>
              <GlassDialogClose
                variant="destructive"
                onClick={() => {
                  void app
                    .forgetCredentials()
                    .then(() => toast.success("已清除系统凭据"))
                    .catch((err) => toast.error(err instanceof Error ? err.message : String(err)));
                }}
              >
                清除凭据
              </GlassDialogClose>
            </GlassDialogFooter>
          </GlassDialogContent>
        </GlassDialog>

        <GlassButton
          size="md"
          material="tinted"
          disabled={locked}
          onClick={handleConnect}
          className="tj-touch-target bg-[#007AFF] text-white dark:bg-[#0A84FF]"
        >
          {app.draftRemember ? "保存并连接" : "连接 VPN"}
        </GlassButton>
      </div>
    </div>
  );
}
