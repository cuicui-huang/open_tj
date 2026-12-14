import {
  OpenTJ,
  events,
  type AppSnapshot,
  type Capabilities,
  type ConnectRequest,
  type LicenseNotice,
  type LogPage,
  type LogQuery,
  type PreferencesRequest,
  type PreferencesState,
} from "@/bindings/mygo";

export function isMyGoRuntime(): boolean {
  return typeof window !== "undefined" && typeof window.mygo !== "undefined";
}

const previewSnapshot: AppSnapshot = {
  seq: 1,
  sessionId: 0,
  version: "0.5.0",
  gateway: "vpn.tongji.cn",
  firstLaunch: false,
  hasStoredCredential: true,
  preferences: {
    username: "2250001",
    method: "LDAP3",
    remember: true,
    autoConnect: false,
    notifyOnConnect: true,
    openAtLogin: false,
    appearance: "system",
  },
  vpn: {
    state: "idle",
    status: "未连接",
    detail: "输入同济 VPN 账号后连接",
    iface: "",
    active: false,
    stopping: false,
    connected: false,
    recoveryRequired: false,
  },
  traffic: {
    uploadBps: 0,
    downloadBps: 0,
    uploadBytes: 0,
    downloadBytes: 0,
    uploadHistory: [],
    downHistory: [],
  },
  diagnostics: {
    checking: false,
    probes: [],
  },
  capabilities: {
    platform: "darwin",
    supportsOpenAtLogin: true,
    supportsTray: true,
    supportsWindowShortcuts: true,
    supportsFileLogs: true,
    supportsSleepWake: true,
    supportsVpnPermission: false,
    supportsNotifyPermission: false,
    vpnAuthorized: true,
    notificationAuthorized: true,
    networkAvailable: true,
    canOpenTunnel: true,
  },
  logs: {
    entries: [
      {
        id: 1,
        timestamp: new Date().toISOString(),
        level: "info",
        component: "app",
        message: "Open TJ 0.5.0 已就绪（浏览预览模式）",
      },
      {
        id: 2,
        timestamp: new Date().toISOString(),
        level: "warning",
        component: "network",
        message: "未连接到校园网关（预览模式示例警告）",
      },
    ],
    total: 2,
    warnings: 1,
    errors: 0,
  },
};

const previewLicenses: LicenseNotice[] = [
  { Name: "Open TJ", License: "MIT", Detail: "同济大学校园 VPN 跨平台客户端" },
  { Name: "MyGo", License: "MIT", Detail: "跨平台应用框架" },
  { Name: "Liquid Glass UI", License: "MIT", Detail: "WebGL2 液态玻璃组件库" },
  { Name: "React / Tailwind CSS", License: "MIT", Detail: "共享界面与样式系统" },
].map((x) => ({ name: x.Name, license: x.License, detail: x.Detail }));

export const backend = {
  getSnapshot: (): Promise<AppSnapshot> =>
    isMyGoRuntime() ? OpenTJ.getSnapshot() : Promise.resolve(structuredClone(previewSnapshot)),

  connect: (req: ConnectRequest): Promise<void> =>
    isMyGoRuntime() ? OpenTJ.connect(req) : Promise.resolve(),

  disconnect: (): Promise<void> =>
    isMyGoRuntime() ? OpenTJ.disconnect() : Promise.resolve(),

  updatePreferences: (req: PreferencesRequest): Promise<PreferencesState> => {
    if (isMyGoRuntime()) {
      return OpenTJ.updatePreferences(req);
    }
    previewSnapshot.preferences = {
      ...previewSnapshot.preferences,
      username: req.username ?? previewSnapshot.preferences.username,
      method: req.method ?? previewSnapshot.preferences.method,
      remember: req.remember ?? previewSnapshot.preferences.remember,
      autoConnect: req.autoConnect ?? previewSnapshot.preferences.autoConnect,
      notifyOnConnect: req.notifyOnConnect ?? previewSnapshot.preferences.notifyOnConnect,
      openAtLogin: req.openAtLogin ?? previewSnapshot.preferences.openAtLogin,
      appearance: req.appearance ?? previewSnapshot.preferences.appearance,
    };
    return Promise.resolve(structuredClone(previewSnapshot.preferences));
  },

  forgetCredentials: (): Promise<void> =>
    isMyGoRuntime() ? OpenTJ.forgetCredentials() : Promise.resolve(),

  refreshDiagnostics: (): Promise<void> =>
    isMyGoRuntime() ? OpenTJ.refreshDiagnostics() : Promise.resolve(),

  getLogs: (query: LogQuery): Promise<LogPage> =>
    isMyGoRuntime() ? OpenTJ.getLogs(query) : Promise.resolve(previewSnapshot.logs),

  clearLogs: (): Promise<void> =>
    isMyGoRuntime() ? OpenTJ.clearLogs() : Promise.resolve(),

  getCapabilities: (): Promise<Capabilities> =>
    isMyGoRuntime()
      ? OpenTJ.getCapabilities()
      : Promise.resolve(previewSnapshot.capabilities),

  requestVpnPermission: (): Promise<boolean> =>
    isMyGoRuntime() ? OpenTJ.requestVpnPermission() : Promise.resolve(true),

  requestNotificationPermission: (): Promise<boolean> =>
    isMyGoRuntime() ? OpenTJ.requestNotificationPermission() : Promise.resolve(true),

  openMainWindow: (): Promise<void> =>
    isMyGoRuntime() ? OpenTJ.openMainWindow() : Promise.resolve(),

  quitApp: (): Promise<void> =>
    isMyGoRuntime() ? OpenTJ.quitApp() : Promise.resolve(),

  getLicenses: (): Promise<LicenseNotice[]> =>
    isMyGoRuntime() ? OpenTJ.getLicenses() : Promise.resolve(previewLicenses),
};

function safeEvent<T>(ev: { on: (cb: (payload: T) => void) => () => void }) {
  return {
    on: (cb: (payload: T) => void): (() => void) => (isMyGoRuntime() ? ev.on(cb) : () => {}),
  };
}

export const mygoEvents = {
  vpnState: safeEvent(events.vpnState),
  vpnTraffic: safeEvent(events.vpnTraffic),
  vpnDiagnostics: safeEvent(events.vpnDiagnostics),
  vpnLog: safeEvent(events.vpnLog),
  appPreferences: safeEvent(events.appPreferences),
  appCapabilities: safeEvent(events.appCapabilities),
};
