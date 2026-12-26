import { useEffect, useRef, useState } from "react";
import type { LoginSceneHandle } from "./loginScene";

function prefersReducedMotion(): boolean {
  if (typeof window === "undefined" || !window.matchMedia) return false;
  return window.matchMedia("(prefers-reduced-motion: reduce)").matches;
}

function supportsWebGL(): boolean {
  try {
    const canvas = document.createElement("canvas");
    return Boolean(
      window.WebGLRenderingContext && (canvas.getContext("webgl2") || canvas.getContext("webgl")),
    );
  } catch {
    return false;
  }
}

type SceneState = "loading" | "ready" | "fallback";

/**
 * 登录页品牌区 3D 场景挂载器。
 * - three.js 通过动态 import 按需加载（单独 chunk），不拖慢登录表单首屏；
 * - 不支持 WebGL / 初始化失败时退回 CSS 静态星空底（.auth-scene-fallback）；
 * - prefers-reduced-motion 时只渲染一帧静态画面；
 * - 卸载时彻底释放几何体 / 材质 / 纹理 / 渲染上下文。
 */
export function LoginScene3D() {
  const hostRef = useRef<HTMLDivElement>(null);
  const [state, setState] = useState<SceneState>("loading");

  useEffect(() => {
    const host = hostRef.current;
    if (!host) return;
    if (!supportsWebGL()) {
      setState("fallback");
      return;
    }

    let disposed = false;
    let handle: LoginSceneHandle | null = null;
    const reducedMotion = prefersReducedMotion();

    import("./loginScene")
      .then(({ mountLoginScene }) => {
        if (disposed) return;
        try {
          handle = mountLoginScene(host, { reducedMotion });
          setState("ready");
        } catch {
          setState("fallback");
        }
      })
      .catch(() => {
        if (!disposed) setState("fallback");
      });

    return () => {
      disposed = true;
      handle?.dispose();
      handle = null;
    };
  }, []);

  return (
    <div ref={hostRef} className={`auth-scene-host${state === "fallback" ? " is-fallback" : ""}`} data-scene-state={state}>
      {state === "fallback" && <div className="auth-scene-fallback" aria-hidden="true" />}
    </div>
  );
}
