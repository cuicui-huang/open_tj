import { useEffect } from "react";

export type PageTab = "overview" | "account" | "logs" | "settings";

export function useShortcuts(
  enabled: boolean,
  activePage: PageTab,
  onSelectPage: (page: PageTab) => void
) {
  useEffect(() => {
    if (!enabled) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (!e.metaKey || e.altKey || e.ctrlKey) return;
      switch (e.key.toLowerCase()) {
        case "1":
          e.preventDefault();
          onSelectPage("overview");
          break;
        case "2":
          e.preventDefault();
          onSelectPage("account");
          break;
        case "3":
          e.preventDefault();
          onSelectPage("logs");
          break;
        case "4":
          e.preventDefault();
          onSelectPage("settings");
          break;
        case "l":
          e.preventDefault();
          onSelectPage(activePage === "logs" ? "overview" : "logs");
          break;
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [enabled, activePage, onSelectPage]);
}
