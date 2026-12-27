import { useEffect, useRef, useState, type ReactNode } from "react";
import { prefersReducedMotion, supportsWebGL, type GlState } from "./sceneEnv";
import type { LampSceneHandle } from "./lampScene";

/**
 * 首屏值守牌顶部灯窗「守夜灯 · 同轨」挂载器。
 * - three.js 通过动态 import 按需加载（独立 chunk），不拖慢首屏文案与下单入口；
 * - 无 WebGL / 初始化失败 → .gl-off 显示 CSS 静态灯晕并隐藏不可用操作提示；
 * - prefers-reduced-motion → 只渲染一帧静态画面；
 * - 卸载时释放渲染器、几何体、材质、纹理与事件监听。
 */
export function LampStage3D({ children }: { children?: ReactNode }) {
  const stageRef = useRef<HTMLDivElement>(null);
  const hostRef = useRef<HTMLDivElement>(null);
  const [state, setState] = useState<GlState>("loading");
  const [lit, setLit] = useState(false);

  useEffect(() => {
    const stage = stageRef.current;
    const host = hostRef.current;
    if (!stage || !host) return;
    if (!supportsWebGL()) {
      setState("fallback");
      return;
    }

    let disposed = false;
    let handle: LampSceneHandle | null = null;
    const reducedMotion = prefersReducedMotion();

    import("./lampScene")
      .then(({ mountLampScene }) => {
        if (disposed) return;
        try {
          handle = mountLampScene({
            stage,
            host,
            reducedMotion,
            onLitChange: (next) => {
              if (!disposed) setLit(next);
            },
          });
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

  const stageClass = [
    "sign-stage gl-stage",
    state === "ready" ? "gl-on" : "",
    state === "fallback" ? "gl-off" : "",
    lit ? "is-lit" : "",
  ]
    .filter(Boolean)
    .join(" ");

  return (
    <div
      ref={stageRef}
      className={stageClass}
      data-scene="lamp"
      data-gl={state}
      tabIndex={0}
      role="img"
      aria-label="守夜灯 3D 灯窗：拖动可旋转视角，点击或按回车点亮守夜灯"
    >
      <div ref={hostRef} className="gl-canvas-host" />
      {state === "fallback" && <div className="gl-fallback" aria-hidden="true" />}
      {children}
      <span className="stage-hint">
        <span className="idle">拖动旋转 · 点击点亮</span>
        <span className="lit">已点亮 · 守夜灯在岗</span>
      </span>
    </div>
  );
}
