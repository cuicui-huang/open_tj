import type { Entry, ProbeResult } from "@/bindings/mygo";

export function formatBytes(value: number): string {
  const units = ["B", "KB", "MB", "GB", "TB"];
  let v = Math.max(0, value);
  let index = 0;
  while (v >= 1024 && index < units.length - 1) {
    v /= 1024;
    index++;
  }
  if (index === 0) return `${Math.round(v)} B`;
  const text = v.toFixed(1).replace(/\.0$/, "");
  return `${text} ${units[index]}`;
}

export function rateParts(value: number): { num: number; unit: string; text: string } {
  const units = ["B/s", "KB/s", "MB/s", "GB/s"];
  let v = Math.max(0, value);
  let index = 0;
  while (v >= 1024 && index < units.length - 1) {
    v /= 1024;
    index++;
  }
  if (index === 0) {
    const rounded = Math.round(v);
    return { num: rounded, unit: units[index], text: String(rounded) };
  }
  const text = v.toFixed(2).replace(/0+$/, "").replace(/\.$/, "");
  return { num: Number(text), unit: units[index], text };
}

export function graphCeiling(values: number[]): number {
  let peak = 16 * 1024;
  for (const v of values) {
    if (v > peak) peak = v;
  }
  return Math.pow(2, Math.ceil(Math.log2(peak)));
}

export function formatDuration(connectedAtIso?: string, nowMs = Date.now()): string {
  if (!connectedAtIso) return "00:00";
  const start = Date.parse(connectedAtIso);
  if (Number.isNaN(start)) return "00:00";
  const seconds = Math.max(0, Math.floor((nowMs - start) / 1000));
  const hours = Math.floor(seconds / 3600);
  const minutes = Math.floor((seconds % 3600) / 60);
  const secs = seconds % 60;
  const pad = (n: number) => String(n).padStart(2, "0");
  if (hours > 0) return `${hours}:${pad(minutes)}:${pad(secs)}`;
  return `${pad(minutes)}:${pad(secs)}`;
}

export function formatMillis(ms: number): string {
  if (ms <= 0) return "—";
  if (ms < 1000) return `${ms}ms`;
  return `${Math.floor(ms / 1000)}.${Math.floor((ms % 1000) / 100)}s`;
}

export function formatRelativeTime(iso?: string, nowMs = Date.now()): string {
  if (!iso) return "";
  const at = Date.parse(iso);
  if (Number.isNaN(at)) return "";
  const seconds = Math.max(0, Math.floor((nowMs - at) / 1000));
  if (seconds < 5) return "刚刚";
  if (seconds < 60) return `${seconds} 秒前`;
  if (seconds < 3600) return `${Math.floor(seconds / 60)} 分钟前`;
  return `${Math.floor(seconds / 3600)} 小时前`;
}

export function explainProbe(r: ProbeResult): string {
  if (r.system_dns_error && !r.vpn_dns_error) {
    return "系统 DNS 解析失败，隧道内正常；可能是本机 DNS 配置问题";
  }
  if (r.system_dns_error && r.vpn_dns_error) {
    return "隧道内也无法解析，请尝试断开重连";
  }
  if (r.vpn_dns_error) {
    return "隧道 DNS 不可用，正在使用系统 DNS";
  }
  if (!r.system_dns_error && !r.vpn_dns_error && r.tls_ms === 0 && r.tcp_ms > 0) {
    return "能连通但证书握手未完成，可能被中间设备拦截";
  }
  if (r.http_status && r.http_status >= 500) {
    return `校园网服务端异常（HTTP ${r.http_status}），稍后重试`;
  }
  if (r.error) {
    const first = r.error.split("\n")[0].trim();
    return `检测失败：${first.length > 80 ? first.slice(0, 80) + "…" : first}`;
  }
  return "正常";
}

export function probeLevel(r: ProbeResult): 0 | 1 | 2 {
  if (
    r.error ||
    (r.http_status && r.http_status >= 500) ||
    (r.tls_ms === 0 && r.tcp_ms > 0 && !r.system_dns_error && !r.vpn_dns_error)
  ) {
    return 2;
  }
  if (r.system_dns_error || r.vpn_dns_error) {
    return 1;
  }
  return 0;
}

export function probeHost(raw: string): string {
  try {
    return new URL(raw).hostname || raw;
  } catch {
    return raw;
  }
}

export function levelLabel(level: string): string {
  if (level === "warning") return "WARN";
  return level.toUpperCase();
}

export function formatLogTime(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toTimeString().slice(0, 8);
}

export function formatLogLine(entry: Entry): string {
  return `[${formatLogTime(entry.timestamp)}] [${levelLabel(entry.level)}] ${entry.message}`;
}

export const AUTH_METHODS = [
  { value: "LDAP3", label: "LDAP3（默认）" },
  { value: "LDAP2", label: "LDAP2" },
  { value: "LDAP", label: "LDAP" },
  { value: "default_method_localdb", label: "本地数据库" },
] as const;

export function methodLabel(method: string): string {
  return AUTH_METHODS.find((m) => m.value === method)?.label ?? method;
}
