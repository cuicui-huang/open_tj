import { describe, expect, it } from "vitest";
import {
  explainProbe,
  formatBytes,
  formatDuration,
  graphCeiling,
  levelLabel,
  methodLabel,
  probeLevel,
  rateParts,
} from "./format";

describe("format utilities", () => {
  it("formats byte totals cleanly", () => {
    expect(formatBytes(0)).toBe("0 B");
    expect(formatBytes(1024)).toBe("1 KB");
    expect(formatBytes(1536)).toBe("1.5 KB");
    expect(formatBytes(2 * 1024 * 1024)).toBe("2 MB");
  });

  it("splits throughput into numeric and unit parts", () => {
    expect(rateParts(512)).toEqual({ num: 512, unit: "B/s", text: "512" });
    expect(rateParts(1024 * 1024 * 1.5)).toEqual({ num: 1.5, unit: "MB/s", text: "1.5" });
    expect(graphCeiling([1000, 2000])).toBe(16384);
    expect(graphCeiling([1000, 70000])).toBe(131072);
  });

  it("formats session duration", () => {
    const start = "2026-01-01T00:00:00.000Z";
    expect(formatDuration(undefined, Date.parse(start))).toBe("00:00");
    expect(formatDuration(start, Date.parse(start) + 65_000)).toBe("01:05");
    expect(formatDuration(start, Date.parse(start) + 3_725_000)).toBe("1:02:05");
  });

  it("explains diagnostics probes and maps severity levels", () => {
    expect(
      probeLevel({
        url: "https://www.tongji.edu.cn",
        system_dns_ms: 10,
        vpn_dns_ms: 12,
        tcp_ms: 20,
        tls_ms: 30,
        first_byte_ms: 40,
        total_ms: 50,
        http_status: 200,
      })
    ).toBe(0);

    const dnsWarn = {
      url: "https://mirrors.tongji.edu.cn",
      vpn_dns_error: "timeout",
      system_dns_ms: 10,
      vpn_dns_ms: 0,
      tcp_ms: 20,
      tls_ms: 30,
      first_byte_ms: 40,
      total_ms: 50,
    };
    expect(probeLevel(dnsWarn)).toBe(1);
    expect(explainProbe(dnsWarn)).toContain("系统 DNS");

    const tlsIntercept = {
      url: "https://ids.tongji.edu.cn",
      system_dns_ms: 10,
      vpn_dns_ms: 10,
      tcp_ms: 15,
      tls_ms: 0,
      first_byte_ms: 0,
      total_ms: 15,
    };
    expect(probeLevel(tlsIntercept)).toBe(2);
    expect(explainProbe(tlsIntercept)).toContain("证书握手");
  });

  it("maps log levels and auth methods", () => {
    expect(levelLabel("warning")).toBe("WARN");
    expect(levelLabel("error")).toBe("ERROR");
    expect(methodLabel("LDAP3")).toBe("LDAP3（默认）");
    expect(methodLabel("custom")).toBe("custom");
  });
});
