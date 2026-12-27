import * as THREE from "three";

/** 3D 场景句柄：卸载时释放渲染器、几何体、材质、纹理与监听。 */
export interface SceneHandle {
  dispose: () => void;
}

/** 与设计稿 design/assets/website-3d.js 同一套色板：深墨 / 松绿 / 薄荷 / 守夜灯。 */
export const PALETTE = {
  amber: 0xe7a53c,
  amberHi: 0xffe7be,
  mint: 0x8fe6cf,
  teal: 0x3fae97,
  tealDeep: 0x1f8f7a,
  red: 0xb4452f,
  redHi: 0xf08a72,
} as const;

const C_AMBER = new THREE.Color(PALETTE.amber);
const C_MINT = new THREE.Color(PALETTE.mint);

export function damp(current: number, target: number, lambda: number, dt: number): number {
  return current + (target - current) * (1 - Math.exp(-lambda * dt));
}

export function clamp(v: number, a: number, b: number): number {
  return Math.min(b, Math.max(a, v));
}

export function lerp(a: number, b: number, t: number): number {
  return a + (b - a) * t;
}

/* ---------------- 光晕 / 环 / 穹顶 / 粒子 ---------------- */

export type GlowStop = readonly [number, string];

export const AMBER_STOPS: GlowStop[] = [
  [0, "rgba(255,232,190,0.96)"],
  [0.22, "rgba(255,196,108,0.58)"],
  [0.52, "rgba(231,165,60,0.2)"],
  [1, "rgba(231,165,60,0)"],
];

export const MINT_STOPS: GlowStop[] = [
  [0, "rgba(228,255,248,0.92)"],
  [0.28, "rgba(143,230,207,0.42)"],
  [0.58, "rgba(63,174,151,0.13)"],
  [1, "rgba(63,174,151,0)"],
];

/** 每次调用创建独立纹理（随场景卸载一起 dispose，避免共享纹理被提前释放）。 */
export function makeGlowTexture(stops: GlowStop[]): THREE.CanvasTexture {
  const size = 128;
  const canvas = document.createElement("canvas");
  canvas.width = size;
  canvas.height = size;
  const ctx = canvas.getContext("2d");
  if (ctx) {
    const g = ctx.createRadialGradient(size / 2, size / 2, 0, size / 2, size / 2, size / 2);
    for (const [offset, color] of stops) g.addColorStop(offset, color);
    ctx.fillStyle = g;
    ctx.fillRect(0, 0, size, size);
  }
  const tex = new THREE.CanvasTexture(canvas);
  tex.colorSpace = THREE.SRGBColorSpace;
  tex.needsUpdate = true;
  return tex;
}

export function makeGlowSprite(stops: GlowStop[], size: number, opacity = 1): THREE.Sprite {
  const material = new THREE.SpriteMaterial({
    map: makeGlowTexture(stops),
    transparent: true,
    opacity,
    blending: THREE.AdditiveBlending,
    depthWrite: false,
  });
  const sprite = new THREE.Sprite(material);
  sprite.scale.set(size, size, 1);
  return sprite;
}

export function makeRingMesh(
  radius: number,
  tube: number,
  color: number,
  opacity: number,
  arc: number = Math.PI * 2,
): THREE.Mesh {
  const geometry = new THREE.TorusGeometry(radius, tube, 6, 128, arc);
  const material = new THREE.MeshBasicMaterial({
    color,
    transparent: true,
    opacity,
    blending: THREE.AdditiveBlending,
    depthWrite: false,
    side: THREE.DoubleSide,
  });
  return new THREE.Mesh(geometry, material);
}

export interface DomeOptions {
  radius: number;
  ribs?: number;
  latitudes?: number[];
  thetaMax?: number;
  scallop?: number;
  ribOpacity?: number;
  latOpacity?: number;
  rimOpacity?: number;
  canopyOpacity?: number;
}

export interface DomeParts {
  group: THREE.Group;
  mats: {
    rib: THREE.LineBasicMaterial;
    lat: THREE.LineBasicMaterial;
    rim: THREE.LineBasicMaterial;
    canopy: THREE.MeshBasicMaterial;
  };
}

/** 伞骨穹顶：经线 + 纬线圈 + 波浪伞沿 + 极淡加色伞面（与品牌页「守夜穹顶」同一构造）。 */
export function buildDome(opts: DomeOptions): DomeParts {
  const R = opts.radius;
  const ribs = opts.ribs ?? 12;
  const latitudes = opts.latitudes ?? [0.7, 1.1];
  const thetaMax = opts.thetaMax ?? 1.7;
  const scallop = opts.scallop ?? 0.14;
  const group = new THREE.Group();
  const SEG = 26;

  // 经线（伞骨）
  const ribPos: number[] = [];
  for (let i = 0; i < ribs; i++) {
    const phi = (i / ribs) * Math.PI * 2;
    let prev: number[] | null = null;
    for (let s = 0; s <= SEG; s++) {
      const th = (s / SEG) * thetaMax;
      const p = [R * Math.sin(th) * Math.cos(phi), R * Math.cos(th), R * Math.sin(th) * Math.sin(phi)];
      if (prev) ribPos.push(prev[0], prev[1], prev[2], p[0], p[1], p[2]);
      prev = p;
    }
  }
  const ribGeo = new THREE.BufferGeometry();
  ribGeo.setAttribute("position", new THREE.Float32BufferAttribute(ribPos, 3));
  const ribMat = new THREE.LineBasicMaterial({
    color: PALETTE.mint,
    transparent: true,
    opacity: opts.ribOpacity ?? 0.3,
    blending: THREE.AdditiveBlending,
    depthWrite: false,
  });
  group.add(new THREE.LineSegments(ribGeo, ribMat));

  // 纬线圈
  const latPos: number[] = [];
  for (const th2 of latitudes) {
    const rr = R * Math.sin(th2);
    const yy = R * Math.cos(th2);
    const N = 96;
    let prev: number[] | null = null;
    for (let k = 0; k <= N; k++) {
      const a = (k / N) * Math.PI * 2;
      const p = [rr * Math.cos(a), yy, rr * Math.sin(a)];
      if (prev) latPos.push(prev[0], prev[1], prev[2], p[0], p[1], p[2]);
      prev = p;
    }
  }
  const latGeo = new THREE.BufferGeometry();
  latGeo.setAttribute("position", new THREE.Float32BufferAttribute(latPos, 3));
  const latMat = new THREE.LineBasicMaterial({
    color: PALETTE.teal,
    transparent: true,
    opacity: opts.latOpacity ?? 0.3,
    blending: THREE.AdditiveBlending,
    depthWrite: false,
  });
  group.add(new THREE.LineSegments(latGeo, latMat));

  // 波浪伞沿（每两根伞骨之间下垂）
  const rimPos: number[] = [];
  const rimR = R * Math.sin(thetaMax);
  const rimY = R * Math.cos(thetaMax);
  const RN = 240;
  const halfRibs = ribs / 2;
  let prevRim: number[] | null = null;
  for (let k = 0; k <= RN; k++) {
    const a = (k / RN) * Math.PI * 2;
    const yy = rimY - scallop * Math.abs(Math.sin(halfRibs * a));
    const p = [rimR * Math.cos(a), yy, rimR * Math.sin(a)];
    if (prevRim) rimPos.push(prevRim[0], prevRim[1], prevRim[2], p[0], p[1], p[2]);
    prevRim = p;
  }
  const rimGeo = new THREE.BufferGeometry();
  rimGeo.setAttribute("position", new THREE.Float32BufferAttribute(rimPos, 3));
  const rimMat = new THREE.LineBasicMaterial({
    color: PALETTE.mint,
    transparent: true,
    opacity: opts.rimOpacity ?? 0.55,
    blending: THREE.AdditiveBlending,
    depthWrite: false,
  });
  group.add(new THREE.LineSegments(rimGeo, rimMat));

  // 极淡加色伞面
  const canopyMat = new THREE.MeshBasicMaterial({
    color: PALETTE.tealDeep,
    transparent: true,
    opacity: opts.canopyOpacity ?? 0.08,
    blending: THREE.AdditiveBlending,
    depthWrite: false,
    side: THREE.DoubleSide,
  });
  const canopy = new THREE.Mesh(new THREE.SphereGeometry(R * 0.985, 32, 16, 0, Math.PI * 2, 0, thetaMax), canopyMat);
  group.add(canopy);

  return { group, mats: { rib: ribMat, lat: latMat, rim: rimMat, canopy: canopyMat } };
}

export interface OrbitPointsOptions {
  count?: number;
  rMin: number;
  rMax: number;
  amberRatio?: number;
  size?: number;
  opacity?: number;
  zJitter?: number;
}

/** 轨道微粒（局部 XY 平面上的椭圆环）。 */
export function makeOrbitPoints(opts: OrbitPointsOptions): THREE.Points {
  const count = opts.count ?? 120;
  const amberRatio = opts.amberRatio ?? 0.22;
  const zJitter = opts.zJitter ?? 0.45;
  const pos = new Float32Array(count * 3);
  const col = new Float32Array(count * 3);
  for (let i = 0; i < count; i++) {
    const a = Math.random() * Math.PI * 2;
    const r = opts.rMin + Math.random() * (opts.rMax - opts.rMin);
    pos[i * 3] = Math.cos(a) * r;
    pos[i * 3 + 1] = Math.sin(a) * r;
    pos[i * 3 + 2] = (Math.random() - 0.5) * zJitter;
    const c = Math.random() < amberRatio ? C_AMBER : C_MINT;
    const dim = 0.5 + Math.random() * 0.5;
    col[i * 3] = c.r * dim;
    col[i * 3 + 1] = c.g * dim;
    col[i * 3 + 2] = c.b * dim;
  }
  const geometry = new THREE.BufferGeometry();
  geometry.setAttribute("position", new THREE.BufferAttribute(pos, 3));
  geometry.setAttribute("color", new THREE.BufferAttribute(col, 3));
  const material = new THREE.PointsMaterial({
    size: opts.size ?? 0.06,
    vertexColors: true,
    transparent: true,
    opacity: opts.opacity ?? 0.85,
    blending: THREE.AdditiveBlending,
    depthWrite: false,
    sizeAttenuation: true,
  });
  return new THREE.Points(geometry, material);
}

/** 远景星尘（压扁的球壳，适配宽幅灯窗）。 */
export function makeDustPoints(opts: OrbitPointsOptions): THREE.Points {
  const count = opts.count ?? 200;
  const amberRatio = opts.amberRatio ?? 0.15;
  const pos = new Float32Array(count * 3);
  const col = new Float32Array(count * 3);
  for (let i = 0; i < count; i++) {
    const u = Math.random() * 2 - 1;
    const a = Math.random() * Math.PI * 2;
    const s = Math.sqrt(1 - u * u);
    const r = opts.rMin + Math.random() * (opts.rMax - opts.rMin);
    pos[i * 3] = Math.cos(a) * s * r;
    pos[i * 3 + 1] = u * r * 0.58;
    pos[i * 3 + 2] = Math.sin(a) * s * r * 0.5;
    const c = Math.random() < amberRatio ? C_AMBER : C_MINT;
    const dim = 0.3 + Math.random() * 0.7;
    col[i * 3] = c.r * dim;
    col[i * 3 + 1] = c.g * dim;
    col[i * 3 + 2] = c.b * dim;
  }
  const geometry = new THREE.BufferGeometry();
  geometry.setAttribute("position", new THREE.BufferAttribute(pos, 3));
  geometry.setAttribute("color", new THREE.BufferAttribute(col, 3));
  const material = new THREE.PointsMaterial({
    size: opts.size ?? 0.05,
    vertexColors: true,
    transparent: true,
    opacity: opts.opacity ?? 0.5,
    blending: THREE.AdditiveBlending,
    depthWrite: false,
    sizeAttenuation: true,
  });
  return new THREE.Points(geometry, material);
}

/* ---------------- 渲染器 / 指针 / 循环 / 尺寸 ---------------- */

/** 创建透明底渲染器，并把画布挂到 host（.gl-canvas-host）下。 */
export function createRenderer(host: HTMLElement): THREE.WebGLRenderer {
  const renderer = new THREE.WebGLRenderer({ antialias: true, alpha: true, powerPreference: "low-power" });
  renderer.setClearColor(0x000000, 0);
  renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 2));
  renderer.outputColorSpace = THREE.SRGBColorSpace;
  const canvas = renderer.domElement;
  canvas.className = "gl-canvas";
  canvas.setAttribute("aria-hidden", "true");
  host.appendChild(canvas);
  return renderer;
}

export interface PointerState {
  /** 指针在视窗内的归一化横坐标（-1..1） */
  x: number;
  /** 指针在视窗内的归一化纵坐标（-1..1，向上为正） */
  y: number;
  inside: boolean;
  dragging: boolean;
}

export interface PointerHandlers {
  onDrag?: (dx: number, dy: number) => void;
  onTap?: () => void;
}

export interface StagePointer {
  state: PointerState;
  dispose: () => void;
}

/** 指针视差 + 拖拽旋转公共绑定：不拦截纵向滚动（配合 CSS touch-action: pan-y）。 */
export function bindStagePointer(stage: HTMLElement, handlers: PointerHandlers): StagePointer {
  const state: PointerState = { x: 0, y: 0, inside: false, dragging: false };
  const drag = { active: false, moved: false, lastX: 0, lastY: 0, downX: 0, downY: 0 };

  const rel = (e: PointerEvent) => {
    const r = stage.getBoundingClientRect();
    state.x = clamp(((e.clientX - r.left) / Math.max(1, r.width)) * 2 - 1, -1, 1);
    state.y = clamp(-(((e.clientY - r.top) / Math.max(1, r.height)) * 2 - 1), -1, 1);
  };
  const onMove = (e: PointerEvent) => {
    rel(e);
    state.inside = true;
    if (!drag.active) return;
    const dx = e.clientX - drag.lastX;
    const dy = e.clientY - drag.lastY;
    drag.lastX = e.clientX;
    drag.lastY = e.clientY;
    if (Math.abs(e.clientX - drag.downX) + Math.abs(e.clientY - drag.downY) > 5) drag.moved = true;
    handlers.onDrag?.(dx, dy);
  };
  const onDown = (e: PointerEvent) => {
    if (e.button != null && e.button !== 0) return;
    drag.active = true;
    drag.moved = false;
    drag.lastX = drag.downX = e.clientX;
    drag.lastY = drag.downY = e.clientY;
    state.dragging = true;
    stage.classList.add("is-dragging");
    try {
      stage.setPointerCapture(e.pointerId);
    } catch {
      /* 指针捕获失败不影响拖拽 */
    }
  };
  const onUp = (e: PointerEvent) => {
    if (!drag.active) return;
    drag.active = false;
    state.dragging = false;
    stage.classList.remove("is-dragging");
    try {
      stage.releasePointerCapture(e.pointerId);
    } catch {
      /* noop */
    }
    if (e.pointerType && e.pointerType !== "mouse") {
      state.inside = false;
      state.x = 0;
      state.y = 0;
    }
    if (!drag.moved) handlers.onTap?.();
  };
  const onCancel = (e: PointerEvent) => {
    if (!drag.active) return;
    drag.active = false;
    state.dragging = false;
    stage.classList.remove("is-dragging");
    try {
      stage.releasePointerCapture(e.pointerId);
    } catch {
      /* noop */
    }
  };
  const onLeave = () => {
    if (drag.active) return;
    state.inside = false;
    state.x = 0;
    state.y = 0;
  };

  stage.addEventListener("pointermove", onMove);
  stage.addEventListener("pointerdown", onDown);
  stage.addEventListener("pointerup", onUp);
  stage.addEventListener("pointercancel", onCancel);
  stage.addEventListener("pointerleave", onLeave);

  return {
    state,
    dispose: () => {
      stage.removeEventListener("pointermove", onMove);
      stage.removeEventListener("pointerdown", onDown);
      stage.removeEventListener("pointerup", onUp);
      stage.removeEventListener("pointercancel", onCancel);
      stage.removeEventListener("pointerleave", onLeave);
      stage.classList.remove("is-dragging");
    },
  };
}

export interface LoopOptions {
  stage: HTMLElement;
  reducedMotion: boolean;
  update: (dt: number, t: number) => void;
  render: () => void;
}

export interface SceneLoop {
  stop: () => void;
}

/**
 * 单一 rAF 循环：容器不可见（IntersectionObserver）或标签页隐藏（visibilitychange）即停；
 * reducedMotion 时不启动循环（由调用方渲染静态帧）。
 */
export function createLoop(opts: LoopOptions): SceneLoop {
  let rafId = 0;
  let running = false;
  let visible = false;
  let lastTs = 0;
  let clock = 0;

  const tick = (ts: number) => {
    if (!running) return;
    let dt = (ts - lastTs) / 1000;
    lastTs = ts;
    if (!Number.isFinite(dt) || dt < 0) dt = 0.016;
    dt = Math.min(dt, 0.05);
    clock += dt;
    opts.update(dt, clock);
    opts.render();
    rafId = requestAnimationFrame(tick);
  };

  const sync = () => {
    const need = !opts.reducedMotion && !document.hidden && visible;
    if (need && !running) {
      running = true;
      lastTs = performance.now();
      rafId = requestAnimationFrame(tick);
    } else if (!need && running) {
      running = false;
      cancelAnimationFrame(rafId);
    }
  };

  let io: IntersectionObserver | null = null;
  if ("IntersectionObserver" in window) {
    io = new IntersectionObserver(
      (entries) => {
        for (const entry of entries) visible = entry.isIntersecting;
        sync();
      },
      { threshold: 0.01 },
    );
    io.observe(opts.stage);
  } else {
    visible = true;
  }
  document.addEventListener("visibilitychange", sync);

  opts.update(0, 0);
  opts.render();
  sync();

  return {
    stop: () => {
      running = false;
      cancelAnimationFrame(rafId);
      io?.disconnect();
      document.removeEventListener("visibilitychange", sync);
    },
  };
}

/** 容器尺寸同步：初始立即回调一次，之后随容器变化（桌面 ↔ H5 断点切换）重排。 */
export function observeResize(el: HTMLElement, cb: (w: number, h: number) => void): () => void {
  const fire = () => {
    const w = el.clientWidth;
    const h = el.clientHeight;
    if (w > 0 && h > 0) cb(w, h);
  };
  fire();
  if (typeof ResizeObserver !== "undefined") {
    const ro = new ResizeObserver(fire);
    ro.observe(el);
    return () => ro.disconnect();
  }
  window.addEventListener("resize", fire);
  return () => window.removeEventListener("resize", fire);
}

/** 释放场景内全部几何体 / 材质 / 纹理与渲染器。 */
export function disposeScene(renderer: THREE.WebGLRenderer, root: THREE.Object3D): void {
  root.traverse((obj) => {
    const node = obj as THREE.Mesh & {
      geometry?: THREE.BufferGeometry;
      material?: THREE.Material | THREE.Material[];
    };
    node.geometry?.dispose();
    const mats = Array.isArray(node.material) ? node.material : node.material ? [node.material] : [];
    for (const mat of mats) {
      const map = (mat as THREE.MeshBasicMaterial).map;
      map?.dispose();
      mat.dispose();
    }
  });
  renderer.dispose();
  renderer.forceContextLoss();
  renderer.domElement.remove();
}
