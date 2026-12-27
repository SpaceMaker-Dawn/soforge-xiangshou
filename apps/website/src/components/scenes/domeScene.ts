import * as THREE from "three";
import {
  AMBER_STOPS,
  PALETTE,
  bindStagePointer,
  buildDome,
  createLoop,
  createRenderer,
  damp,
  disposeScene,
  makeDustPoints,
  makeGlowSprite,
  makeOrbitPoints,
  observeResize,
  type SceneHandle,
} from "./sceneKit";

/** 边界窗三种状态：常态 / 悬停「我们做的」/ 悬停「我们不做的」。 */
export type DomeVisualState = "idle" | "do" | "dont";

export interface DomeSceneHandle extends SceneHandle {
  setState: (state: DomeVisualState) => void;
}

export interface DomeSceneOptions {
  /** 交互与尺寸基准（.dome-win） */
  stage: HTMLElement;
  /** 画布容器 .gl-canvas-host */
  host: HTMLElement;
  reducedMotion?: boolean;
}

/**
 * 边界板块「守夜穹顶 · 边界窗」：
 * 穹顶 + 守夜灯 + 两道护盾弧 + 轨道微粒 + 星尘 + 红色边界虚线环。
 * - do   ：护盾弧与穹顶提亮；
 * - dont ：穹顶收紧变暗、红色边界虚线环亮起；
 * - 指针视差 + 横向拖拽旋转。
 */
export function mountDomeScene(options: DomeSceneOptions): DomeSceneHandle {
  const { stage, host } = options;
  const reducedMotion = Boolean(options.reducedMotion);
  const renderer = createRenderer(host);

  const scene = new THREE.Scene();
  const camera = new THREE.PerspectiveCamera(38, 1.85, 0.1, 60);
  camera.position.set(0, 0.5, 7.9);
  camera.lookAt(0, 0.08, 0);

  const rig = new THREE.Group();
  rig.position.set(0, -0.02, 0);
  scene.add(rig);

  // 穹顶
  const domeParts = buildDome({
    radius: 1.78,
    ribs: 12,
    latitudes: [0.68, 1.08],
    thetaMax: 1.72,
    scallop: 0.14,
    ribOpacity: 0.32,
    latOpacity: 0.28,
    rimOpacity: 0.55,
    canopyOpacity: 0.08,
  });
  const dome = domeParts.group;
  const domeMats = domeParts.mats;
  const domeBase = {
    rib: domeMats.rib.opacity,
    lat: domeMats.lat.opacity,
    rim: domeMats.rim.opacity,
    canopy: domeMats.canopy.opacity,
  };
  rig.add(dome);

  // 守夜灯
  const lamp = new THREE.Group();
  lamp.position.set(0, -0.15, 0);
  rig.add(lamp);
  const core = new THREE.Mesh(
    new THREE.SphereGeometry(0.29, 32, 24),
    new THREE.MeshBasicMaterial({ color: PALETTE.amberHi }),
  );
  lamp.add(core);
  const shellMat = new THREE.MeshBasicMaterial({
    color: PALETTE.amber,
    transparent: true,
    opacity: 0.18,
    blending: THREE.AdditiveBlending,
    depthWrite: false,
  });
  const shell = new THREE.Mesh(new THREE.SphereGeometry(0.5, 24, 18), shellMat);
  lamp.add(shell);
  const glow = makeGlowSprite(AMBER_STOPS, 2.7, 0.82);
  lamp.add(glow);
  const coneMat = new THREE.MeshBasicMaterial({
    color: PALETTE.amber,
    transparent: true,
    opacity: 0.05,
    blending: THREE.AdditiveBlending,
    depthWrite: false,
    side: THREE.DoubleSide,
  });
  const cone = new THREE.Mesh(new THREE.ConeGeometry(0.62, 1.7, 24, 1, true), coneMat);
  cone.position.y = -0.88;
  lamp.add(cone);

  // 护盾弧（两道，反向缓转）
  const arcWrapA = new THREE.Group();
  arcWrapA.rotation.set(1.24, 0, -0.28);
  rig.add(arcWrapA);
  const arcMatA = new THREE.MeshBasicMaterial({
    color: PALETTE.amber,
    transparent: true,
    opacity: 0.42,
    blending: THREE.AdditiveBlending,
    depthWrite: false,
    side: THREE.DoubleSide,
  });
  const arcA = new THREE.Mesh(new THREE.TorusGeometry(2.28, 0.014, 6, 110, Math.PI * 1.44), arcMatA);
  arcWrapA.add(arcA);
  const arcWrapB = new THREE.Group();
  arcWrapB.rotation.set(1.32, 0, 0.26);
  rig.add(arcWrapB);
  const arcMatB = new THREE.MeshBasicMaterial({
    color: PALETTE.mint,
    transparent: true,
    opacity: 0.24,
    blending: THREE.AdditiveBlending,
    depthWrite: false,
    side: THREE.DoubleSide,
  });
  const arcB = new THREE.Mesh(new THREE.TorusGeometry(2.55, 0.01, 6, 110, Math.PI * 1.16), arcMatB);
  arcWrapB.add(arcB);

  // 轨道微粒
  const orbitWrap = new THREE.Group();
  orbitWrap.rotation.set(1.22, 0, -0.2);
  rig.add(orbitWrap);
  const orbitSpin = new THREE.Group();
  orbitWrap.add(orbitSpin);
  const orbitPoints = makeOrbitPoints({
    count: 96,
    rMin: 1.95,
    rMax: 2.9,
    amberRatio: 0.24,
    size: 0.06,
    opacity: 0.78,
    zJitter: 0.4,
  });
  orbitSpin.add(orbitPoints);

  // 星尘
  const dust = makeDustPoints({ count: 130, rMin: 3.6, rMax: 7.2, amberRatio: 0.14, size: 0.05, opacity: 0.45 });
  rig.add(dust);

  // 红色边界虚线环（悬停「我们不做的」时亮起）
  const ringPts: THREE.Vector3[] = [];
  for (let ri = 0; ri <= 128; ri++) {
    const ra = (ri / 128) * Math.PI * 2;
    ringPts.push(new THREE.Vector3(Math.cos(ra) * 2.08, 0, Math.sin(ra) * 2.08));
  }
  const boundMat = new THREE.LineDashedMaterial({
    color: PALETTE.redHi,
    dashSize: 0.16,
    gapSize: 0.11,
    transparent: true,
    opacity: 0,
    depthWrite: false,
  });
  const boundLine = new THREE.Line(new THREE.BufferGeometry().setFromPoints(ringPts), boundMat);
  boundLine.computeLineDistances();
  boundLine.position.y = -0.72;
  rig.add(boundLine);

  let state: DomeVisualState = "idle";
  let doK = 0;
  let dontK = 0;
  let baseSpin = 0.3;
  let followY = 0;
  let followX = 0;
  let orbitA = 0;

  const pointer = bindStagePointer(stage, {
    onDrag: (dx) => {
      baseSpin += dx * 0.0085;
    },
  });

  const update = (dt: number, t: number) => {
    doK = damp(doK, state === "do" ? 1 : 0, 5, dt);
    dontK = damp(dontK, state === "dont" ? 1 : 0, 5, dt);

    if (!pointer.state.dragging) baseSpin += dt * 0.1;
    followY = damp(followY, pointer.state.dragging || !pointer.state.inside ? 0 : pointer.state.x * 0.38, 3.2, dt);
    followX = damp(followX, pointer.state.dragging || !pointer.state.inside ? 0 : pointer.state.y * 0.13, 3.2, dt);
    rig.rotation.y = baseSpin + followY;
    rig.rotation.x = -0.05 + followX;

    dome.rotation.y = t * 0.14;
    dome.position.y = Math.sin(t * 0.85) * 0.035;
    dome.scale.setScalar(1 - 0.06 * dontK);
    domeMats.rib.opacity = domeBase.rib - 0.17 * dontK + 0.08 * doK;
    domeMats.lat.opacity = domeBase.lat - 0.14 * dontK + 0.08 * doK;
    domeMats.rim.opacity = domeBase.rim - 0.2 * dontK + 0.12 * doK;
    domeMats.canopy.opacity = domeBase.canopy - 0.04 * dontK + 0.05 * doK;

    arcA.rotation.z = t * 0.24;
    arcB.rotation.z = -t * 0.17;
    arcMatA.opacity = 0.42 + 0.5 * doK - 0.26 * dontK;
    arcMatB.opacity = 0.24 + 0.56 * doK - 0.2 * dontK;

    boundMat.opacity = 0.86 * dontK;
    boundLine.scale.setScalar(1 + 0.035 * Math.sin(t * 4.2) * dontK);

    const breath = 0.5 + 0.5 * Math.sin(t * 2.3);
    core.scale.setScalar(1 + 0.05 * breath - 0.12 * dontK + 0.1 * doK);
    glow.scale.setScalar(2.65 + 0.35 * breath + 0.7 * doK - 0.7 * dontK);
    (glow.material as THREE.SpriteMaterial).opacity = 0.76 + 0.12 * breath - 0.46 * dontK + 0.1 * doK;
    shellMat.opacity = 0.14 + 0.06 * breath - 0.06 * dontK + 0.14 * doK;
    coneMat.opacity = 0.042 + 0.018 * breath - 0.02 * dontK + 0.07 * doK;

    orbitA += dt * (0.07 + 0.26 * doK);
    orbitSpin.rotation.z = orbitA;
    (orbitPoints.material as THREE.PointsMaterial).opacity = 0.7 + 0.28 * doK - 0.35 * dontK;
    dust.rotation.y = t * 0.016;
  };

  const render = () => renderer.render(scene, camera);

  const stopResize = observeResize(stage, (w, h) => {
    renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 2));
    renderer.setSize(w, h, false);
    camera.aspect = w / Math.max(1, h);
    camera.updateProjectionMatrix();
    if (reducedMotion) render();
  });

  const loop = createLoop({ stage, reducedMotion, update, render });

  return {
    setState: (next: DomeVisualState) => {
      state = next;
      if (reducedMotion) {
        doK = next === "do" ? 1 : 0;
        dontK = next === "dont" ? 1 : 0;
        update(0, 0);
        render();
      }
    },
    dispose: () => {
      loop.stop();
      stopResize();
      pointer.dispose();
      disposeScene(renderer, scene);
    },
  };
}
