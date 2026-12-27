import * as THREE from "three";
import {
  AMBER_STOPS,
  MINT_STOPS,
  PALETTE,
  bindStagePointer,
  buildDome,
  clamp,
  createLoop,
  createRenderer,
  damp,
  disposeScene,
  lerp,
  makeDustPoints,
  makeGlowSprite,
  makeOrbitPoints,
  makeRingMesh,
  observeResize,
  type SceneHandle,
} from "./sceneKit";

export interface LampSceneHandle extends SceneHandle {
  /** 点亮守夜灯（与点击 / 回车等效）。 */
  ignite: () => void;
}

export interface LampSceneOptions {
  /** 交互与尺寸基准（含覆盖层 .sign-top / 提示） */
  stage: HTMLElement;
  /** 画布容器 .gl-canvas-host */
  host: HTMLElement;
  /** 减少动态效果：只渲染一帧静态画面，不启动循环 */
  reducedMotion?: boolean;
  /** 点亮状态变化（点亮 3.2s 后复原） */
  onLitChange?: (lit: boolean) => void;
}

interface Pulse {
  mesh: THREE.Mesh<THREE.RingGeometry, THREE.MeshBasicMaterial>;
  t: number;
}

/**
 * 首屏值守牌灯窗「守夜灯 · 同轨」：
 * 伞骨穹顶 + 琥珀守夜灯（呼吸 + 向下光锥）+ 倾斜守护轨与同行星 + 轨道微粒 + 星尘。
 * 交互：指针视差、横向拖拽旋转、点击 / 回车点亮（灯芯增亮 + 三层脉冲环 + 同行星加速）。
 */
export function mountLampScene(options: LampSceneOptions): LampSceneHandle {
  const { stage, host } = options;
  const reducedMotion = Boolean(options.reducedMotion);
  const renderer = createRenderer(host);

  const scene = new THREE.Scene();
  const camera = new THREE.PerspectiveCamera(36, 2.2, 0.1, 80);
  camera.position.set(0, 0.55, 9.4);
  camera.lookAt(0, 0.12, 0);

  const rig = new THREE.Group();
  scene.add(rig);

  // 伞骨穹顶
  const dome = buildDome({
    radius: 1.95,
    ribs: 12,
    latitudes: [0.74, 1.14],
    thetaMax: 1.7,
    scallop: 0.15,
    ribOpacity: 0.3,
    latOpacity: 0.3,
    rimOpacity: 0.55,
    canopyOpacity: 0.07,
  }).group;
  dome.position.y = -0.1;
  rig.add(dome);

  // 守夜灯
  const lamp = new THREE.Group();
  lamp.position.set(0, -0.12, 0);
  rig.add(lamp);
  const core = new THREE.Mesh(
    new THREE.SphereGeometry(0.34, 32, 24),
    new THREE.MeshBasicMaterial({ color: PALETTE.amberHi }),
  );
  lamp.add(core);
  const shellMat = new THREE.MeshBasicMaterial({
    color: PALETTE.amber,
    transparent: true,
    opacity: 0.2,
    blending: THREE.AdditiveBlending,
    depthWrite: false,
  });
  const shell = new THREE.Mesh(new THREE.SphereGeometry(0.58, 24, 18), shellMat);
  lamp.add(shell);
  const glow = makeGlowSprite(AMBER_STOPS, 3.4, 0.92);
  lamp.add(glow);

  const haloWrapA = new THREE.Group();
  haloWrapA.rotation.x = 1.3;
  lamp.add(haloWrapA);
  const haloA = makeRingMesh(0.82, 0.013, PALETTE.amber, 0.55);
  haloWrapA.add(haloA);
  const haloWrapB = new THREE.Group();
  haloWrapB.rotation.set(1.12, 0.4, 0);
  lamp.add(haloWrapB);
  const haloB = makeRingMesh(1.14, 0.009, PALETTE.mint, 0.3);
  haloWrapB.add(haloB);

  const coneMat = new THREE.MeshBasicMaterial({
    color: PALETTE.amber,
    transparent: true,
    opacity: 0.05,
    blending: THREE.AdditiveBlending,
    depthWrite: false,
    side: THREE.DoubleSide,
  });
  const cone = new THREE.Mesh(new THREE.ConeGeometry(0.7, 1.8, 24, 1, true), coneMat);
  cone.position.y = -0.92;
  lamp.add(cone);

  // 守护轨 A + 同行星
  const railA = new THREE.Group();
  railA.rotation.set(1.18, 0, -0.22);
  rig.add(railA);
  railA.add(makeRingMesh(2.72, 0.011, PALETTE.amber, 0.42));
  const star = new THREE.Mesh(
    new THREE.SphereGeometry(0.1, 16, 12),
    new THREE.MeshBasicMaterial({ color: 0xfff4dc }),
  );
  star.add(makeGlowSprite(AMBER_STOPS, 1.05, 0.75));
  star.position.set(2.72, 0, 0);
  const starPivot = new THREE.Group();
  starPivot.rotation.z = 0.85;
  starPivot.add(star);
  railA.add(starPivot);

  // 守护轨 B
  const railB = new THREE.Group();
  railB.rotation.set(1.3, 0, 0.2);
  rig.add(railB);
  railB.add(makeRingMesh(3.04, 0.008, PALETTE.mint, 0.2));

  // 轨道微粒
  const orbitWrap = new THREE.Group();
  orbitWrap.rotation.set(1.18, 0, -0.22);
  rig.add(orbitWrap);
  const orbitSpin = new THREE.Group();
  orbitWrap.add(orbitSpin);
  orbitSpin.add(
    makeOrbitPoints({ count: 130, rMin: 2.25, rMax: 3.25, amberRatio: 0.22, size: 0.055, opacity: 0.8, zJitter: 0.4 }),
  );

  // 星尘
  const dust = makeDustPoints({ count: 240, rMin: 4.6, rMax: 8.6, amberRatio: 0.14, size: 0.05, opacity: 0.5 });
  rig.add(dust);

  // 点亮脉冲环
  const pulses: Pulse[] = [];
  for (let i = 0; i < 3; i++) {
    const pMat = new THREE.MeshBasicMaterial({
      color: PALETTE.amber,
      transparent: true,
      opacity: 0,
      blending: THREE.AdditiveBlending,
      depthWrite: false,
      side: THREE.DoubleSide,
    });
    const pMesh = new THREE.Mesh(new THREE.RingGeometry(0.86, 0.905, 96), pMat);
    pMesh.rotation.x = -1.15;
    pMesh.position.y = -0.62;
    pMesh.visible = false;
    rig.add(pMesh);
    pulses.push({ mesh: pMesh, t: 1 });
  }
  const pulseQueue: number[] = [];

  let baseSpin = 0.32;
  let followY = 0;
  let followX = 0;
  let boost = 0;
  let starA = 0.85;
  let orbitA = 0;
  let litT = 0;
  let litState = false;

  const setLit = (next: boolean) => {
    if (litState === next) return;
    litState = next;
    options.onLitChange?.(next);
  };

  const ignite = () => {
    if (reducedMotion) return;
    boost = 1;
    pulses[0].t = 0;
    pulses[0].mesh.visible = true;
    pulseQueue.length = 0;
    pulseQueue.push(0.16, 0.32);
    litT = 3.2;
    setLit(true);
  };

  const pointer = bindStagePointer(stage, {
    onDrag: (dx) => {
      baseSpin += dx * 0.0085;
    },
    onTap: ignite,
  });
  const ptr = pointer.state;

  const onKeyDown = (e: KeyboardEvent) => {
    if (e.key === "Enter" || e.key === " ") {
      e.preventDefault();
      ignite();
    }
  };
  stage.addEventListener("keydown", onKeyDown);

  const update = (dt: number, t: number) => {
    if (!ptr.dragging) baseSpin += dt * (0.1 + boost * 0.85);
    followY = damp(followY, ptr.dragging || !ptr.inside ? 0 : ptr.x * 0.42, 3.2, dt);
    followX = damp(followX, ptr.dragging || !ptr.inside ? 0 : ptr.y * 0.14, 3.2, dt);
    rig.rotation.y = baseSpin + followY;
    rig.rotation.x = -0.06 + followX;

    boost = damp(boost, 0, 1.7, dt);

    const breath = 0.5 + 0.5 * Math.sin(t * 2.3);
    const k = boost;
    core.scale.setScalar(1 + 0.05 * breath + 0.32 * k);
    glow.scale.setScalar(3.3 + 0.4 * breath + 1.9 * k);
    (glow.material as THREE.SpriteMaterial).opacity = 0.78 + 0.14 * breath + 0.12 * k;
    shellMat.opacity = 0.15 + 0.07 * breath + 0.24 * k;
    shell.scale.setScalar(1 + 0.05 * breath + 0.25 * k);
    coneMat.opacity = 0.042 + 0.018 * breath + 0.1 * k;

    haloA.rotation.z = t * 0.35;
    haloB.rotation.z = -t * 0.26;
    starA += dt * (0.46 + 2.2 * k);
    starPivot.rotation.z = starA;
    star.scale.setScalar(1 + 0.25 * k);
    orbitA += dt * (0.07 + 0.3 * k);
    orbitSpin.rotation.z = orbitA;
    dome.rotation.y = t * 0.12;
    dome.position.y = -0.1 + Math.sin(t * 0.9) * 0.035;
    dust.rotation.y = t * 0.016;
    dust.rotation.x = Math.sin(t * 0.2) * 0.05;

    if (pulseQueue.length) {
      pulseQueue[0] -= dt;
      if (pulseQueue[0] <= 0) {
        pulseQueue.shift();
        for (const p of pulses) {
          if (p.t >= 1) {
            p.t = 0;
            p.mesh.visible = true;
            break;
          }
        }
      }
    }
    for (const p of pulses) {
      if (p.t >= 1) continue;
      p.t += dt / 1.5;
      const q = clamp(p.t, 0, 1);
      const e = 1 - Math.pow(1 - q, 2.2);
      p.mesh.scale.setScalar(lerp(0.75, 4.6, e));
      p.mesh.material.opacity = 0.7 * Math.pow(1 - q, 1.6);
      if (q >= 1) p.mesh.visible = false;
    }

    if (litT > 0) {
      litT -= dt;
      if (litT <= 0) setLit(false);
    }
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
    ignite,
    dispose: () => {
      loop.stop();
      stopResize();
      stage.removeEventListener("keydown", onKeyDown);
      pointer.dispose();
      disposeScene(renderer, scene);
    },
  };
}
