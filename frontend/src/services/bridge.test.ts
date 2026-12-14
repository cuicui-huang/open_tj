import { describe, expect, it } from "vitest";
import { backend, isMyGoRuntime, mygoEvents } from "./bridge";

describe("bridge outside MyGo WebView", () => {
  it("does not throw when subscribing to events without window.mygo", async () => {
    expect(isMyGoRuntime()).toBe(false);
    const unsubState = mygoEvents.vpnState.on(() => {});
    const unsubTraffic = mygoEvents.vpnTraffic.on(() => {});
    const unsubDiag = mygoEvents.vpnDiagnostics.on(() => {});
    const unsubLog = mygoEvents.vpnLog.on(() => {});
    const unsubPrefs = mygoEvents.appPreferences.on(() => {});
    const unsubCaps = mygoEvents.appCapabilities.on(() => {});

    expect(() => {
      unsubState();
      unsubTraffic();
      unsubDiag();
      unsubLog();
      unsubPrefs();
      unsubCaps();
    }).not.toThrow();

    const snap = await backend.getSnapshot();
    expect(snap.gateway).toBe("vpn.tongji.cn");
  });
});
