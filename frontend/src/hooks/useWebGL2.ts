import { useEffect, useState } from "react";

export function detectWebGL2Support(): boolean {
  if (typeof document === "undefined") return false;
  try {
    const canvas = document.createElement("canvas");
    const gl = canvas.getContext("webgl2");
    return Boolean(gl);
  } catch {
    return false;
  }
}

export function useWebGL2(): boolean {
  const [supported, setSupported] = useState<boolean>(() => detectWebGL2Support());

  useEffect(() => {
    const root = document.documentElement;
    root.dataset.webgl2 = supported ? "on" : "off";

    const onContextLost = () => {
      setSupported(false);
      root.dataset.webgl2 = "off";
    };
    const onContextRestored = () => {
      const ok = detectWebGL2Support();
      setSupported(ok);
      root.dataset.webgl2 = ok ? "on" : "off";
    };

    window.addEventListener("webglcontextlost", onContextLost);
    window.addEventListener("webglcontextrestored", onContextRestored);
    return () => {
      window.removeEventListener("webglcontextlost", onContextLost);
      window.removeEventListener("webglcontextrestored", onContextRestored);
    };
  }, [supported]);

  return supported;
}
