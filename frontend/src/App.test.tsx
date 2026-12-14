import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { AppSnapshot, LicenseNotice } from "@/bindings/mygo";

const appMocks = vi.hoisted(() => ({
  snapshot: null as unknown as AppSnapshot,
  licenses: [
    { name: "Open TJ", license: "MIT", detail: "Tongji Campus VPN Client" },
  ] as LicenseNotice[],
  connectSpy: vi.fn().mockResolvedValue(undefined),
  disconnectSpy: vi.fn().mockResolvedValue(undefined),
  forgetSpy: vi.fn().mockResolvedValue(undefined),
  clearLogsSpy: vi.fn().mockResolvedValue(undefined),
  reqVpnPermSpy: vi.fn().mockResolvedValue(true),
  reqNotifyPermSpy: vi.fn().mockResolvedValue(true),
  openMainSpy: vi.fn().mockResolvedValue(undefined),
  quitSpy: vi.fn().mockResolvedValue(undefined),
}));

function buildSnapshot(overrides: Partial<AppSnapshot> = {}): AppSnapshot {
  return {
    seq: 1,
    sessionId: 1,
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
      detail: "准备就绪",
      iface: "",
      active: false,
      stopping: false,
      connected: false,
      recoveryRequired: false,
    },
    traffic: {
      uploadBps: 1024,
      downloadBps: 2048,
      uploadBytes: 4096,
      downloadBytes: 8192,
      uploadHistory: [512, 1024],
      downHistory: [1024, 2048],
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
          timestamp: "2026-01-01T10:00:00Z",
          level: "info",
          component: "app",
          message: "initialized service",
        },
        {
          id: 2,
          timestamp: "2026-01-01T10:00:05Z",
          level: "error",
          component: "gateway",
          message: "certificate check failed",
        },
      ],
      total: 2,
      warnings: 0,
      errors: 1,
    },
    ...overrides,
  };
}

vi.mock("@/services/bridge", () => {
  const noopEvent = () => ({ on: () => () => {} });
  return {
    backend: {
      getSnapshot: () => Promise.resolve(structuredClone(appMocks.snapshot)),
      getLicenses: () => Promise.resolve(structuredClone(appMocks.licenses)),
      connect: appMocks.connectSpy,
      disconnect: appMocks.disconnectSpy,
      updatePreferences: vi.fn().mockImplementation((req) =>
        Promise.resolve({ ...appMocks.snapshot.preferences, ...req })
      ),
      forgetCredentials: appMocks.forgetSpy,
      refreshDiagnostics: vi.fn().mockResolvedValue(undefined),
      getLogs: vi.fn(),
      clearLogs: appMocks.clearLogsSpy,
      getCapabilities: vi.fn(),
      requestVpnPermission: appMocks.reqVpnPermSpy,
      requestNotificationPermission: appMocks.reqNotifyPermSpy,
      openMainWindow: appMocks.openMainSpy,
      quitApp: appMocks.quitSpy,
    },
    mygoEvents: {
      vpnState: noopEvent(),
      vpnTraffic: noopEvent(),
      vpnDiagnostics: noopEvent(),
      vpnLog: noopEvent(),
      appPreferences: noopEvent(),
      appCapabilities: noopEvent(),
    },
  };
});

import { App } from "./App";

describe("Open TJ unified React app", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    document.documentElement.removeAttribute("data-webgl2");
  });

  it("routes automatically to Account on first launch and marks WebGL2 fallback", async () => {
    appMocks.snapshot = buildSnapshot({ firstLaunch: true });

    render(<App />);

    await waitFor(() => {
      expect(screen.getByText("校园网账号")).toBeInTheDocument();
    });
    expect(document.documentElement.dataset.webgl2).toBe("off");
  });

  it("locks account editing controls while VPN is active", async () => {
    appMocks.snapshot = buildSnapshot({
      firstLaunch: true,
      vpn: {
        state: "connected",
        status: "已连接",
        detail: "已连接校园网",
        iface: "utun4",
        active: true,
        stopping: false,
        connected: true,
        recoveryRequired: false,
      },
    });

    render(<App />);

    await waitFor(() => {
      expect(screen.getByText(/连接期间账号已锁定/)).toBeInTheDocument();
    });
    expect(screen.getByLabelText("同济大学学工号")).toBeDisabled();
    expect(screen.getByLabelText("校园网密码")).toBeDisabled();
  });

  it("filters log entries by severity level", async () => {
    appMocks.snapshot = buildSnapshot();
    render(<App />);

    await waitFor(() => {
      expect(screen.getByRole("button", { name: /连接 VPN/ })).toBeInTheDocument();
    });

    fireEvent.click(screen.getByRole("radio", { name: "日志" }));

    await waitFor(() => {
      expect(screen.getByText(/initialized service/)).toBeInTheDocument();
      expect(screen.getByText(/certificate check failed/)).toBeInTheDocument();
    });

    fireEvent.click(screen.getByRole("button", { name: /错误 \(1\)/ }));

    await waitFor(() => {
      expect(screen.queryByText(/initialized service/)).not.toBeInTheDocument();
      expect(screen.getByText(/certificate check failed/)).toBeInTheDocument();
    });
  });

  it("gates Settings platform capabilities correctly for Android vs macOS", async () => {
    appMocks.snapshot = buildSnapshot({
      capabilities: {
        platform: "android",
        supportsOpenAtLogin: false,
        supportsTray: false,
        supportsWindowShortcuts: false,
        supportsFileLogs: false,
        supportsSleepWake: false,
        supportsVpnPermission: true,
        supportsNotifyPermission: true,
        vpnAuthorized: false,
        notificationAuthorized: false,
        networkAvailable: true,
        networkTransport: "Wi-Fi",
        canOpenTunnel: true,
      },
    });

    render(<App />);

    await waitFor(() => {
      expect(screen.getByRole("radio", { name: "设置" })).toBeInTheDocument();
    });
    fireEvent.click(screen.getByRole("radio", { name: "设置" }));

    await waitFor(() => {
      expect(screen.getByText("系统权限")).toBeInTheDocument();
      expect(screen.getByText("VPN 系统授权")).toBeInTheDocument();
      expect(screen.getByText("通知权限")).toBeInTheDocument();
    });
    expect(screen.queryByText("开机自启")).not.toBeInTheDocument();
  });

  it("renders compact TrayView controls when opened in tray mode", async () => {
    appMocks.snapshot = buildSnapshot();
    render(<App initialView="tray" />);

    await waitFor(() => {
      expect(screen.getByText("打开主窗口")).toBeInTheDocument();
      expect(screen.getByText("退出 Open TJ")).toBeInTheDocument();
    });
    fireEvent.click(screen.getByText("打开主窗口"));
    await waitFor(() => {
      expect(appMocks.openMainSpy).toHaveBeenCalledTimes(1);
    });
  });

  it("collapses Traffic charts while disconnected and expands them when connected", async () => {
    appMocks.snapshot = buildSnapshot();
    const { unmount } = render(<App />);

    await waitFor(() => {
      expect(screen.getByText("连接后显示实时速率")).toBeInTheDocument();
    });
    expect(screen.queryByText("下载")).not.toBeInTheDocument();
    unmount();

    appMocks.snapshot = buildSnapshot({
      vpn: {
        state: "connected",
        status: "已连接",
        detail: "已连接校园网",
        iface: "utun4",
        active: true,
        stopping: false,
        connected: true,
        recoveryRequired: false,
      },
    });
    render(<App />);

    await waitFor(() => {
      expect(screen.getByText("下载")).toBeInTheDocument();
      expect(screen.getByText("上传")).toBeInTheDocument();
      expect(screen.getByText("会话信息")).toBeInTheDocument();
    });
    expect(screen.queryByText("连接后显示实时速率")).not.toBeInTheDocument();
  });
});
