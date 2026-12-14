import { act, renderHook, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import type { AppSnapshot } from "@/bindings/mygo";

const mocks = vi.hoisted(() => ({
  snapshot: null as unknown as AppSnapshot,
  connectSpy: vi.fn(),
  listeners: new Map<string, Set<(payload: unknown) => void>>(),
}));

function makeSnapshot(overrides: Partial<AppSnapshot> = {}): AppSnapshot {
  return {
    seq: 10,
    sessionId: 2,
    version: "0.5.0",
    gateway: "vpn.tongji.cn",
    firstLaunch: false,
    hasStoredCredential: true,
    preferences: {
      username: "2250001",
      method: "LDAP3",
      remember: false,
      autoConnect: false,
      notifyOnConnect: true,
      openAtLogin: false,
      appearance: "system",
    },
    vpn: {
      state: "idle",
      status: "未连接",
      detail: "",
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
    logs: { entries: [], total: 0, warnings: 0, errors: 0 },
    ...overrides,
  };
}

vi.mock("@/services/bridge", () => {
  const makeEvent = (name: string) => ({
    on: (cb: (payload: unknown) => void) => {
      if (!mocks.listeners.has(name)) mocks.listeners.set(name, new Set());
      mocks.listeners.get(name)!.add(cb);
      return () => mocks.listeners.get(name)?.delete(cb);
    },
  });
  return {
    backend: {
      getSnapshot: () => Promise.resolve(structuredClone(mocks.snapshot)),
      getLicenses: () => Promise.resolve([]),
      connect: mocks.connectSpy,
      disconnect: vi.fn().mockResolvedValue(undefined),
      updatePreferences: vi.fn().mockResolvedValue(undefined),
      forgetCredentials: vi.fn().mockResolvedValue(undefined),
      refreshDiagnostics: vi.fn().mockResolvedValue(undefined),
      getLogs: vi.fn(),
      clearLogs: vi.fn().mockResolvedValue(undefined),
      getCapabilities: vi.fn(),
      requestVpnPermission: vi.fn().mockResolvedValue(true),
      requestNotificationPermission: vi.fn().mockResolvedValue(true),
      openMainWindow: vi.fn().mockResolvedValue(undefined),
      quitApp: vi.fn().mockResolvedValue(undefined),
    },
    mygoEvents: {
      vpnState: makeEvent("vpn:state"),
      vpnTraffic: makeEvent("vpn:traffic"),
      vpnDiagnostics: makeEvent("vpn:diagnostics"),
      vpnLog: makeEvent("vpn:log"),
      appPreferences: makeEvent("app:preferences"),
      appCapabilities: makeEvent("app:capabilities"),
    },
  };
});

import {
  applyVPNLogEvent,
  applyVPNStateEvent,
  shouldAcceptEvent,
  useAppState,
} from "./useAppState";

describe("useAppState monotonic reducers and secret hygiene", () => {
  it("rejects out-of-order seq and stale sessionId events", () => {
    expect(shouldAcceptEvent(10, 2, 10, 2)).toBe(false);
    expect(shouldAcceptEvent(10, 2, 9, 2)).toBe(false);
    expect(shouldAcceptEvent(10, 2, 11, 1)).toBe(false);
    expect(shouldAcceptEvent(10, 2, 11, 2)).toBe(true);
    expect(shouldAcceptEvent(10, 2, 12, 3)).toBe(true);
  });

  it("drops stale VPN state and honors log reset events", () => {
    const snap = makeSnapshot();
    const ignored = applyVPNStateEvent(snap, {
      seq: 10,
      sessionId: 2,
      payload: { ...snap.vpn, state: "connected", status: "已连接", connected: true },
    });
    expect(ignored.vpn.state).toBe("idle");

    const updated = applyVPNStateEvent(snap, {
      seq: 11,
      sessionId: 3,
      payload: { ...snap.vpn, state: "connected", status: "已连接", connected: true },
    });
    expect(updated.seq).toBe(11);
    expect(updated.sessionId).toBe(3);
    expect(updated.vpn.connected).toBe(true);

    const withLog = applyVPNLogEvent(updated, {
      seq: 12,
      sessionId: 3,
      entry: {
        id: 1,
        timestamp: "2026-01-01T00:00:00Z",
        level: "error",
        component: "gateway",
        message: "auth failed",
      },
      warnings: 0,
      errors: 1,
    });
    expect(withLog.logs.entries).toHaveLength(1);

    const cleared = applyVPNLogEvent(withLog, {
      seq: 13,
      sessionId: 3,
      reset: true,
      warnings: 0,
      errors: 0,
    });
    expect(cleared.logs.entries).toHaveLength(0);
  });

  it("never stores password in localStorage or sessionStorage on connect", async () => {
    mocks.snapshot = makeSnapshot();
    mocks.connectSpy.mockResolvedValueOnce(undefined);
    localStorage.clear();
    sessionStorage.clear();

    const setLocalSpy = vi.spyOn(Storage.prototype, "setItem");

    const { result } = renderHook(() => useAppState());
    await waitFor(() => expect(result.current.loading).toBe(false));

    act(() => {
      result.current.setDraftPassword("SuperSecret123!");
    });
    await act(async () => {
      await result.current.connect();
    });

    expect(mocks.connectSpy).toHaveBeenCalledWith(
      expect.objectContaining({
        username: "2250001",
        password: "SuperSecret123!",
        useSavedPassword: false,
      })
    );
    expect(setLocalSpy).not.toHaveBeenCalled();
    expect(localStorage.length).toBe(0);
    expect(sessionStorage.length).toBe(0);
    expect(result.current.draftPassword).toBe("");
    setLocalSpy.mockRestore();
  });
});
