import { useEffect, useRef, useState } from "react";
import { prefersReducedMotion, supportsWebGL, type GlState } from "./sceneEnv";
import type { DomeSceneHandle, DomeVisualState } from "./domeScene";

/** 边界窗读数文案（与三维状态一一对应）。 */
export const DOME_STATE_TEXT: Record<DomeVisualState, string> = {
  idle: "灯在穹顶内 · 边界守护中",
  do: "我们做的 · 写进服务清单",
  dont: "我们不做的 · 不承诺、不接单",
};

/**
 * 边界板块「守夜穹顶 · 边界窗」挂载器。
 * 状态由边界板块的左右清单（悬停 / 聚焦）驱动：idle / do / dont。
 */
export function DomeWindow3D({ state }: { state: DomeVisualState }) {
  const stageRef = useRef<HTMLDivElement>(null);
  const hostRef = useRef<HTMLDivElement>(null);
  const sceneRef = useRef<DomeSceneHandle | null>(null);
  const stateRef = useRef<DomeVisualState>(state);
  const [glState, setGlState] = useState<GlState>("loading");

  useEffect(() => {
    stateRef.current = state;
    sceneRef.current?.setState(state);
  }, [state]);

  useEffect(() => {
    const stage = stageRef.current;
    const host = hostRef.current;
    if (!stage || !host) return;
    if (!supportsWebGL()) {
      setGlState("fallback");
      return;
    }

    let disposed = false;
    let handle: DomeSceneHandle | null = null;
    const reducedMotion = prefersReducedMotion();

    import("./domeScene")
      .then(({ mountDomeScene }) => {
        if (disposed) return;
        try {
          handle = mountDomeScene({ stage, host, reducedMotion });
          handle.setState(stateRef.current);
          sceneRef.current = handle;
          setGlState("ready");
        } catch {
          setGlState("fallback");
        }
      })
      .catch(() => {
        if (!disposed) setGlState("fallback");
      });

    return () => {
      disposed = true;
      sceneRef.current = null;
      handle?.dispose();
      handle = null;
    };
  }, []);

  const stageClass = ["dome-win gl-stage", glState === "ready" ? "gl-on" : "", glState === "fallback" ? "gl-off" : ""]
    .filter(Boolean)
    .join(" ");

  return (
    <div
      ref={stageRef}
      className={stageClass}
      data-scene="dome"
      data-state={state}
      data-gl={glState}
      tabIndex={0}
      role="img"
      aria-label="守夜穹顶 3D 边界窗：拖动旋转视角，悬停或聚焦左右清单查看边界状态"
    >
      <div ref={hostRef} className="gl-canvas-host" />
      {glState === "fallback" && <div className="gl-fallback" aria-hidden="true" />}
      <span className="dome-cap">
        <i />
        守夜穹顶 · 边界示意
      </span>
      <span className="dome-state" id="domeState">
        {DOME_STATE_TEXT[state]}
      </span>
    </div>
  );
}
