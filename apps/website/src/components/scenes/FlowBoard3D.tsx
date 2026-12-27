import { useEffect, useImperativeHandle, useRef, useState, type Ref, type RefObject } from "react";
import { prefersReducedMotion, supportsWebGL, type GlState } from "./sceneEnv";
import type { FlowSceneHandle } from "./flowScene";

export interface FlowBoardHandle {
  /** 悬停 / 聚焦某张流程卡片（-1 取消）。 */
  setHover: (index: number) => void;
  /** 点按卡片或 3D 灯标：固定到该站点，再点一次取消。 */
  togglePin: (index: number) => void;
}

export interface FlowBoard3DProps {
  ref?: Ref<FlowBoardHandle>;
  /** 当前站点（0..3），由流程板块统一维护 */
  activeIndex: number;
  /** HUD 右下角读数，如「第 2 站 · 派单，找对的人」 */
  readout: string;
  /** 站点变化时回调（滚动推进 / 悬停 / 点按 / 方向键） */
  onActiveChange: (index: number) => void;
  /** 流程板块容器（读取滚动进度） */
  sectionRef: RefObject<HTMLElement | null>;
}

const TAG_LABELS = ["01", "02", "03", "04"];

/**
 * 四站流程「同轨导视」面板挂载器。
 * 3D 部分（轨道 / 站点灯标 / 灯车 / 投影编号牌）按需动态加载；
 * 当前站点由流程板块统一维护，用于同步卡片高亮与读数。
 */
export function FlowBoard3D({ ref, activeIndex, readout, onActiveChange, sectionRef }: FlowBoard3DProps) {
  const stageRef = useRef<HTMLDivElement>(null);
  const hostRef = useRef<HTMLDivElement>(null);
  const tagRefs = useRef<Array<HTMLSpanElement | null>>([]);
  const sceneRef = useRef<FlowSceneHandle | null>(null);
  const activeCbRef = useRef(onActiveChange);
  const [state, setState] = useState<GlState>("loading");

  useImperativeHandle(
    ref,
    () => ({
      setHover: (index: number) => sceneRef.current?.setHover(index),
      togglePin: (index: number) => sceneRef.current?.togglePin(index),
    }),
    [],
  );

  useEffect(() => {
    activeCbRef.current = onActiveChange;
  }, [onActiveChange]);

  useEffect(() => {
    const stage = stageRef.current;
    const host = hostRef.current;
    if (!stage || !host) return;
    if (!supportsWebGL()) {
      setState("fallback");
      return;
    }

    let disposed = false;
    let handle: FlowSceneHandle | null = null;
    const reducedMotion = prefersReducedMotion();

    import("./flowScene")
      .then(({ mountFlowScene }) => {
        if (disposed) return;
        try {
          handle = mountFlowScene({
            stage,
            host,
            reducedMotion,
            tagEls: tagRefs.current,
            flowSection: sectionRef.current,
            onActive: (index) => {
              if (!disposed) activeCbRef.current(index);
            },
          });
          sceneRef.current = handle;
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
      sceneRef.current = null;
      handle?.dispose();
      handle = null;
    };
  }, [sectionRef]);

  const stageClass = ["flow-board gl-stage", state === "ready" ? "gl-on" : "", state === "fallback" ? "gl-off" : ""]
    .filter(Boolean)
    .join(" ");

  return (
    <div
      ref={stageRef}
      className={stageClass}
      data-scene="flow"
      data-gl={state}
      tabIndex={0}
      role="img"
      aria-label="四站同轨 3D 导视轨：拖动旋转视角，滚动或悬停四站查看灯车行进，左右方向键切换站点"
    >
      <div ref={hostRef} className="gl-canvas-host" />
      {state === "fallback" && <div className="gl-fallback" aria-hidden="true" />}
      <div className="flow-hud">
        <span className="flow-cap">
          <i />
          同轨导视 · 四站
        </span>
      </div>
      <span className="flow-read" id="flowRead">
        {readout}
      </span>
      <div className="flow-tags" id="flowTags" aria-hidden="true">
        {TAG_LABELS.map((label, index) => (
          <span
            key={label}
            ref={(el) => {
              tagRefs.current[index] = el;
            }}
            className={index === activeIndex ? "is-active" : undefined}
          >
            {label}
          </span>
        ))}
      </div>
      <span className="stage-hint">拖动旋转视角 · 滚动或悬停站点，灯车随行</span>
    </div>
  );
}
