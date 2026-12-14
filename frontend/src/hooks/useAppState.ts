import { useCallback, useEffect, useRef, useState } from "react";
import type {
  AppSnapshot,
  CapabilitiesEvent,
  Entry,
  LicenseNotice,
  PreferencesEvent,
  PreferencesRequest,
  VPNDiagnosticsEvent,
  VPNLogEvent,
  VPNStateEvent,
  VPNTrafficEvent,
} from "@/bindings/mygo";
import { backend, mygoEvents } from "@/services/bridge";
import type { PageTab } from "./useShortcuts";

export interface AppStateContext {
  snapshot: AppSnapshot | null;
  loading: boolean;
  licenses: LicenseNotice[];
  activePage: PageTab;
  setActivePage: (tab: PageTab) => void;
  draftUsername: string;
  setDraftUsername: (v: string) => void;
  draftPassword: string;
  setDraftPassword: (v: string) => void;
  draftMethod: string;
  setDraftMethod: (v: string) => void;
  draftRemember: boolean;
  setDraftRemember: (v: boolean) => void;
  connect: () => Promise<void>;
  disconnect: () => Promise<void>;
  updatePreferences: (req: PreferencesRequest) => Promise<void>;
  forgetCredentials: () => Promise<void>;
  refreshDiagnostics: () => Promise<void>;
  clearLogs: () => Promise<void>;
  requestVpnPermission: () => Promise<boolean>;
  requestNotificationPermission: () => Promise<boolean>;
  openMainWindow: () => Promise<void>;
  quitApp: () => Promise<void>;
  resync: () => Promise<void>;
}

const MAX_LOG_ITEMS = 2000;

export function shouldAcceptEvent(
  currentSeq: number,
  currentSessionId: number,
  evSeq: number,
  evSessionId?: number
): boolean {
  if (evSeq <= currentSeq) return false;
  if (typeof evSessionId === "number" && evSessionId > 0 && evSessionId < currentSessionId) {
    return false;
  }
  return true;
}

export function applyVPNStateEvent(prev: AppSnapshot, ev: VPNStateEvent): AppSnapshot {
  if (!shouldAcceptEvent(prev.seq, prev.sessionId, ev.seq, ev.sessionId)) {
    return prev;
  }
  return {
    ...prev,
    seq: ev.seq,
    sessionId: Math.max(prev.sessionId, ev.sessionId),
    vpn: ev.payload,
  };
}

export function applyVPNTrafficEvent(prev: AppSnapshot, ev: VPNTrafficEvent): AppSnapshot {
  if (!shouldAcceptEvent(prev.seq, prev.sessionId, ev.seq, ev.sessionId)) {
    return prev;
  }
  return {
    ...prev,
    seq: ev.seq,
    sessionId: Math.max(prev.sessionId, ev.sessionId),
    traffic: ev.snapshot,
  };
}

export function applyVPNDiagnosticsEvent(prev: AppSnapshot, ev: VPNDiagnosticsEvent): AppSnapshot {
  if (!shouldAcceptEvent(prev.seq, prev.sessionId, ev.seq, ev.sessionId)) {
    return prev;
  }
  return {
    ...prev,
    seq: ev.seq,
    sessionId: Math.max(prev.sessionId, ev.sessionId),
    diagnostics: ev.payload,
  };
}

export function applyVPNLogEvent(prev: AppSnapshot, ev: VPNLogEvent): AppSnapshot {
  if (!shouldAcceptEvent(prev.seq, prev.sessionId, ev.seq, ev.sessionId)) {
    return prev;
  }
  let entries: Entry[] = ev.reset ? [] : prev.logs.entries;
  if (ev.entry) {
    entries = [...entries, ev.entry];
    if (entries.length > MAX_LOG_ITEMS) {
      entries = entries.slice(entries.length - MAX_LOG_ITEMS);
    }
  }
  return {
    ...prev,
    seq: ev.seq,
    sessionId: Math.max(prev.sessionId, ev.sessionId),
    logs: {
      entries,
      total: entries.length,
      warnings: ev.warnings,
      errors: ev.errors,
    },
  };
}

export function applyPreferencesEvent(prev: AppSnapshot, ev: PreferencesEvent): AppSnapshot {
  if (!shouldAcceptEvent(prev.seq, prev.sessionId, ev.seq)) {
    return prev;
  }
  return {
    ...prev,
    seq: ev.seq,
    preferences: ev.preferences,
    hasStoredCredential: ev.hasStoredCredential,
    credentialError: ev.credentialError,
    loginError: ev.loginError,
    firstLaunch: ev.preferences.username.trim() === "",
  };
}

export function applyCapabilitiesEvent(prev: AppSnapshot, ev: CapabilitiesEvent): AppSnapshot {
  if (!shouldAcceptEvent(prev.seq, prev.sessionId, ev.seq)) {
    return prev;
  }
  return {
    ...prev,
    seq: ev.seq,
    capabilities: ev.capabilities,
  };
}

export function useAppState(onError?: (msg: string) => void): AppStateContext {
  const [snapshot, setSnapshot] = useState<AppSnapshot | null>(null);
  const [loading, setLoading] = useState(true);
  const [licenses, setLicenses] = useState<LicenseNotice[]>([]);
  const [activePage, setActivePage] = useState<PageTab>("overview");
  const initialRouted = useRef(false);

  // Account draft fields (password is strictly transient in-memory only).
  const [draftUsername, setDraftUsername] = useState("");
  const [draftPassword, setDraftPassword] = useState("");
  const [draftMethod, setDraftMethod] = useState("LDAP3");
  const [draftRemember, setDraftRemember] = useState(false);

  const syncDraftFromSnapshot = useCallback((snap: AppSnapshot, initial: boolean) => {
    setDraftUsername((prev) => (initial || !prev ? snap.preferences.username : prev));
    setDraftMethod((prev) => (initial || !prev ? snap.preferences.method : prev));
    setDraftRemember(snap.preferences.remember);
  }, []);

  const resync = useCallback(async () => {
    try {
      const snap = await backend.getSnapshot();
      setSnapshot(snap);
      syncDraftFromSnapshot(snap, !initialRouted.current);
      if (!initialRouted.current) {
        initialRouted.current = true;
        if (snap.firstLaunch) {
          setActivePage("account");
        }
      }
    } catch (err) {
      onError?.(err instanceof Error ? err.message : String(err));
    } finally {
      setLoading(false);
    }
  }, [onError, syncDraftFromSnapshot]);

  useEffect(() => {
    void resync();
    void backend.getLicenses().then(setLicenses).catch(() => {});

    const offs = [
      mygoEvents.vpnState.on((ev) => {
        setSnapshot((prev) => (prev ? applyVPNStateEvent(prev, ev) : prev));
      }),
      mygoEvents.vpnTraffic.on((ev) => {
        setSnapshot((prev) => (prev ? applyVPNTrafficEvent(prev, ev) : prev));
      }),
      mygoEvents.vpnDiagnostics.on((ev) => {
        setSnapshot((prev) => (prev ? applyVPNDiagnosticsEvent(prev, ev) : prev));
      }),
      mygoEvents.vpnLog.on((ev) => {
        setSnapshot((prev) => (prev ? applyVPNLogEvent(prev, ev) : prev));
      }),
      mygoEvents.appPreferences.on((ev) => {
        setSnapshot((prev) => (prev ? applyPreferencesEvent(prev, ev) : prev));
        setDraftUsername(ev.preferences.username);
        setDraftMethod(ev.preferences.method);
        setDraftRemember(ev.preferences.remember);
      }),
      mygoEvents.appCapabilities.on((ev) => {
        setSnapshot((prev) => (prev ? applyCapabilitiesEvent(prev, ev) : prev));
      }),
    ];

    const onVisibility = () => {
      if (!document.hidden) {
        void resync();
      }
    };
    document.addEventListener("visibilitychange", onVisibility);

    return () => {
      offs.forEach((off) => off());
      document.removeEventListener("visibilitychange", onVisibility);
    };
  }, [resync]);

  const connect = useCallback(async () => {
    if (!snapshot) return;
    const username = draftUsername.trim() || snapshot.preferences.username.trim();
    const useSaved = draftPassword.length === 0 && draftRemember && snapshot.hasStoredCredential;
    if (!username) {
      setActivePage("account");
      throw new Error("请输入同济大学账号");
    }
    if (draftPassword.length === 0 && !useSaved) {
      setActivePage("account");
      throw new Error("请输入校园 VPN 密码");
    }
    await backend.connect({
      username,
      password: draftPassword,
      method: draftMethod || snapshot.preferences.method,
      remember: draftRemember,
      useSavedPassword: useSaved,
    });
    if (!draftRemember) {
      setDraftPassword("");
    }
  }, [snapshot, draftUsername, draftPassword, draftMethod, draftRemember]);

  const disconnect = useCallback(async () => {
    await backend.disconnect();
  }, []);

  const updatePreferences = useCallback(async (req: PreferencesRequest) => {
    const updated = await backend.updatePreferences(req);
    setSnapshot((prev) =>
      prev
        ? {
            ...prev,
            preferences: updated,
            hasStoredCredential: updated.remember ? prev.hasStoredCredential : false,
          }
        : prev
    );
    if (req.remember === false) {
      setDraftPassword("");
    }
  }, []);

  const forgetCredentials = useCallback(async () => {
    await backend.forgetCredentials();
    setDraftPassword("");
    setDraftRemember(false);
    setSnapshot((prev) =>
      prev
        ? {
            ...prev,
            hasStoredCredential: false,
            preferences: { ...prev.preferences, remember: false },
          }
        : prev
    );
  }, []);

  const refreshDiagnostics = useCallback(async () => {
    await backend.refreshDiagnostics();
  }, []);

  const clearLogs = useCallback(async () => {
    await backend.clearLogs();
  }, []);

  const requestVpnPermission = useCallback(async () => {
    const ok = await backend.requestVpnPermission();
    await resync();
    return ok;
  }, [resync]);

  const requestNotificationPermission = useCallback(async () => {
    const ok = await backend.requestNotificationPermission();
    await resync();
    return ok;
  }, [resync]);

  const openMainWindow = useCallback(async () => {
    await backend.openMainWindow();
  }, []);

  const quitApp = useCallback(async () => {
    await backend.quitApp();
  }, []);

  return {
    snapshot,
    loading,
    licenses,
    activePage,
    setActivePage,
    draftUsername,
    setDraftUsername,
    draftPassword,
    setDraftPassword,
    draftMethod,
    setDraftMethod,
    draftRemember,
    setDraftRemember,
    connect,
    disconnect,
    updatePreferences,
    forgetCredentials,
    refreshDiagnostics,
    clearLogs,
    requestVpnPermission,
    requestNotificationPermission,
    openMainWindow,
    quitApp,
    resync,
  };
}
