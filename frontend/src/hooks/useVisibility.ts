import { useEffect, useState } from "react";

export function useVisibility(): boolean {
  const [hidden, setHidden] = useState<boolean>(() =>
    typeof document !== "undefined" ? document.hidden : false
  );

  useEffect(() => {
    const sync = () => {
      const next = document.hidden;
      setHidden(next);
      document.documentElement.classList.toggle("paused-animations", next);
    };
    sync();
    document.addEventListener("visibilitychange", sync);
    return () => {
      document.removeEventListener("visibilitychange", sync);
      document.documentElement.classList.remove("paused-animations");
    };
  }, []);

  return hidden;
}
