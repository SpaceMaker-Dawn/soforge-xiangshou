import * as THREE from "three";
import {
  AMBER_STOPS,
  MINT_STOPS,
  PALETTE,
  bindStagePointer,
  clamp,
  createLoop,
  createRenderer,
  damp,
  disposeScene,
  lerp,
  makeGlowSprite,
  makeRingMesh,
  observeResize,
  type SceneHandle,
} from "./sceneKit";

export interface FlowSceneHandle extends SceneHandle {
  /** 悬停 / 聚焦某张流程卡片（-1 取消）。 */
  setHover: (index: number) => void;
  /** 点按卡片或 3D 灯标：固定到该站点，再点一次取消。 */
  togglePin: (index: number) => void;
}

export interface FlowSceneOptions {
  /** 交互与尺寸基准（.flow-board） */
  stage: HTMLElement;
  /** 画布容器 .gl-canvas-host */
  host: HTMLElement;
  /** 站点编号牌（按三维投影逐帧定位） */
  tagEls: Array<HTMLElement | null>;
  /** 当前站点变化（0..3），用于同步流程卡片高亮与 HUD 读数 */
  onActive?: (index: number) => void;
  /** 流程板块容器，用于读取滚动进度 */
  flowSection?: HTMLElement | null;
  reducedMotion?: boolean;
}

interface Station {
  t: number;
  ring: THREE.Mesh<THREE.TorusGeometry, THREE.MeshBasicMaterial>;
  ringMat: THREE.MeshBasicMaterial;
  poleMat: THREE.MeshBasicMaterial;
  orbMat: THREE.MeshBasicMaterial;
  glowMint: THREE.Sprite;
  glowAmber: THREE.Sprite;
  pillarMat: THREE.MeshBasicMaterial;
  tip: THREE.Group;
}

const STATION_T = [0.07, 0.355, 0.645, 0.93];

const C_AMBER = new THREE.Color(PALETTE.amber);
const C_MINT = new THREE.Color(PALETTE.mint);

/**
 * 四站流程「同轨导视」：
 * 缓 S 轨道（双轨 + 枕木）+ 四座站点灯标 + 沿轨灯车（尾迹）。
 * 滚动进度驱动灯车从第 1 站开到第 4 站；悬停 / 点按卡片或 3D 灯标固定站点；
 * 横向拖拽旋转视角、双击回正、←/→ 方向键切站。
 */
export function mountFlowScene(options: FlowSceneOptions): FlowSceneHandle {
  const { stage, host } = options;
  const reducedMotion = Boolean(options.reducedMotion);
  const tagEls = options.tagEls;
  const renderer = createRenderer(host);

  const scene = new THREE.Scene();
  const camera = new THREE.PerspectiveCamera(30, 5.8, 0.1, 80);
  camera.position.set(0, 1.72, 6.7);
  camera.lookAt(0, 0.2, 0);

  const rig = new THREE.Group();
  scene.add(rig);

  // 轨道曲线（XZ 平面上的缓 S 形）
  const SPAN = 8.9;
  const pts: THREE.Vector3[] = [];
  for (let i = 0; i <= 24; i++) {
    const x = -SPAN + (i / 24) * SPAN * 2;
    pts.push(new THREE.Vector3(x, 0, 0.92 * Math.sin(x * 0.42)));
  }
  const curve = new THREE.CatmullRomCurve3(pts);

  const offsetCurve = (offset: number) => {
    const list: THREE.Vector3[] = [];
    for (let j = 0; j <= 44; j++) {
      const t = j / 44;
      const p = curve.getPointAt(t);
      const tg = curve.getTangentAt(t);
      const len = Math.hypot(tg.x, tg.z) || 1;
      const nx = -tg.z / len;
      const nz = tg.x / len;
      list.push(new THREE.Vector3(p.x + nx * offset, 0.02, p.z + nz * offset));
    }
    return new THREE.CatmullRomCurve3(list);
  };

  // 双轨 + 枕木
  const railMat = new THREE.MeshBasicMaterial({ color: PALETTE.mint, transparent: true, opacity: 0.5 });
  rig.add(new THREE.Mesh(new THREE.TubeGeometry(offsetCurve(0.17), 180, 0.03, 6, false), railMat));
  rig.add(new THREE.Mesh(new THREE.TubeGeometry(offsetCurve(-0.17), 180, 0.03, 6, false), railMat));

  const sleeperGeo = new THREE.BoxGeometry(0.64, 0.03, 0.085);
  const sleeperMat = new THREE.MeshBasicMaterial({ color: PALETTE.teal, transparent: true, opacity: 0.42 });
  const pTmp = new THREE.Vector3();
  const tTmp = new THREE.Vector3();
  for (let s = 0; s < 40; s++) {
    const st = 0.015 + (s / 39) * 0.97;
    curve.getPointAt(st, pTmp);
    curve.getTangentAt(st, tTmp);
    const slen = Math.hypot(tTmp.x, tTmp.z) || 1;
    const snx = -tTmp.z / slen;
    const snz = tTmp.x / slen;
    const sleeper = new THREE.Mesh(sleeperGeo, sleeperMat);
    sleeper.position.set(pTmp.x, 0, pTmp.z);
    sleeper.rotation.y = Math.atan2(-snz, snx);
    rig.add(sleeper);
  }

  // 四座站点灯标
  const stations: Station[] = STATION_T.map((t) => {
    const g = new THREE.Group();
    const p = curve.getPointAt(t);
    g.position.set(p.x, 0, p.z);

    const ringMat = new THREE.MeshBasicMaterial({
      color: PALETTE.mint,
      transparent: true,
      opacity: 0.5,
      side: THREE.DoubleSide,
    });
    const ring = new THREE.Mesh(new THREE.TorusGeometry(0.3, 0.02, 8, 56), ringMat);
    ring.rotation.x = Math.PI / 2;
    ring.position.y = 0.03;
    g.add(ring);

    const poleMat = new THREE.MeshBasicMaterial({ color: PALETTE.mint, transparent: true, opacity: 0.35 });
    const pole = new THREE.Mesh(new THREE.CylinderGeometry(0.012, 0.012, 0.58, 8), poleMat);
    pole.position.y = 0.32;
    g.add(pole);

    const tip = new THREE.Group();
    tip.position.set(0, 0.64, 0);
    g.add(tip);

    const orbMat = new THREE.MeshBasicMaterial({ color: PALETTE.mint });
    const orb = new THREE.Mesh(new THREE.SphereGeometry(0.07, 16, 12), orbMat);
    tip.add(orb);

    const glowMint = makeGlowSprite(MINT_STOPS, 1.0, 0.4);
    tip.add(glowMint);
    const glowAmber = makeGlowSprite(AMBER_STOPS, 1.55, 0);
    tip.add(glowAmber);

    const pillarMat = new THREE.MeshBasicMaterial({
      color: PALETTE.amber,
      transparent: true,
      opacity: 0.04,
      blending: THREE.AdditiveBlending,
      depthWrite: false,
      side: THREE.DoubleSide,
    });
    const pillar = new THREE.Mesh(new THREE.CylinderGeometry(0.24, 0.03, 1.05, 20, 1, true), pillarMat);
    pillar.position.y = 0.55;
    tip.add(pillar);

    rig.add(g);
    return { t, ring, ringMat, poleMat, orbMat, glowMint, glowAmber, pillarMat, tip };
  });

  // 灯车（沿轨行进）
  const car = new THREE.Group();
  rig.add(car);
  car.add(
    new THREE.Mesh(new THREE.SphereGeometry(0.115, 20, 14), new THREE.MeshBasicMaterial({ color: PALETTE.amberHi })),
  );
  car.add(makeGlowSprite(AMBER_STOPS, 1.35, 0.95));
  const carRingWrap = new THREE.Group();
  carRingWrap.rotation.x = Math.PI / 2;
  car.add(carRingWrap);
  carRingWrap.add(makeRingMesh(0.2, 0.012, PALETTE.amber, 0.7));
  const trail: THREE.Sprite[] = [];
  for (let tr = 1; tr <= 3; tr++) {
    const tsp = makeGlowSprite(AMBER_STOPS, 0.92 - tr * 0.18, 0.34 / tr);
    rig.add(tsp);
    trail.push(tsp);
  }

  // 轨道上方的浮尘
  const dustPos = new Float32Array(110 * 3);
  const dustCol = new Float32Array(110 * 3);
  for (let d = 0; d < 110; d++) {
    dustPos[d * 3] = (Math.random() * 2 - 1) * 9.6;
    dustPos[d * 3 + 1] = 0.3 + Math.random() * 2.2;
    dustPos[d * 3 + 2] = (Math.random() * 2 - 1) * 2.2;
    const dc = Math.random() < 0.18 ? C_AMBER : C_MINT;
    const dd = 0.3 + Math.random() * 0.7;
    dustCol[d * 3] = dc.r * dd;
    dustCol[d * 3 + 1] = dc.g * dd;
    dustCol[d * 3 + 2] = dc.b * dd;
  }
  const dustGeo = new THREE.BufferGeometry();
  dustGeo.setAttribute("position", new THREE.BufferAttribute(dustPos, 3));
  dustGeo.setAttribute("color", new THREE.BufferAttribute(dustCol, 3));
  const dust = new THREE.Points(
    dustGeo,
    new THREE.PointsMaterial({
      size: 0.055,
      vertexColors: true,
      transparent: true,
      opacity: 0.5,
      blending: THREE.AdditiveBlending,
      depthWrite: false,
      sizeAttenuation: true,
    }),
  );
  rig.add(dust);

  const flowSection = options.flowSection ?? stage.parentElement ?? stage;

  let yaw = 0;
  let scrollP = 0;
  let lampT = STATION_T[0];
  let hoverIdx = -1;
  let pinIdx = -1;
  let activeIdx = -1;
  let sizeW = 600;
  let sizeH = 190;
  const worldV = new THREE.Vector3();
  const projX = STATION_T.map(() => 0);

  const pointer = bindStagePointer(stage, {
    onDrag: (dx) => {
      yaw = clamp(yaw + dx * 0.005, -0.62, 0.62);
    },
    onTap: () => {
      // 直接点按导视轨上的某座站点：灯车开过去（再点一次取消固定）
      if (reducedMotion) return;
      const px = (pointer.state.x * 0.5 + 0.5) * sizeW;
      let best = -1;
      let bd = Number.POSITIVE_INFINITY;
      for (let j = 0; j < projX.length; j++) {
        const d = Math.abs(projX[j] - px);
        if (d < bd) {
          bd = d;
          best = j;
        }
      }
      if (best >= 0 && bd < Math.max(56, sizeW * 0.075)) pinIdx = pinIdx === best ? -1 : best;
    },
  });

  const onDoubleClick = () => {
    yaw = 0;
  };
  const onKeyDown = (e: KeyboardEvent) => {
    if (e.key === "ArrowRight" || e.key === "ArrowLeft") {
      e.preventDefault();
      const cur = pinIdx >= 0 ? pinIdx : activeIdx >= 0 ? activeIdx : 0;
      pinIdx = (cur + (e.key === "ArrowRight" ? 1 : 3)) % 4;
    }
  };
  stage.addEventListener("dblclick", onDoubleClick);
  stage.addEventListener("keydown", onKeyDown);

  const update = (dt: number, t: number) => {
    // 导视轨从视口下方进入（≈92% vh）到接近顶部（≈12% vh）走完四站
    const rect = flowSection.getBoundingClientRect();
    const vh = window.innerHeight || 800;
    const raw = clamp((vh * 0.92 - rect.top) / (vh * 0.8), 0, 1);
    scrollP = damp(scrollP, raw, 5, dt);

    const effIdx = hoverIdx >= 0 ? hoverIdx : pinIdx;
    const targetT = effIdx >= 0 ? STATION_T[effIdx] : lerp(STATION_T[0], STATION_T[3], scrollP);
    lampT = damp(lampT, targetT, 3.4, dt);

    const idx = effIdx >= 0 ? effIdx : clamp(Math.round(scrollP * 3), 0, 3);
    if (idx !== activeIdx) {
      activeIdx = idx;
      options.onActive?.(idx);
    }

    // 视角：拖拽偏航 + 指针轻微视差
    rig.rotation.y = damp(rig.rotation.y, yaw + (pointer.state.dragging ? 0 : pointer.state.x * 0.16), 6, dt);
    rig.rotation.x = damp(rig.rotation.x, pointer.state.dragging ? 0 : pointer.state.y * 0.035, 4, dt);

    // 站点亮度随灯车靠近而点亮
    for (let j = 0; j < stations.length; j++) {
      const st = stations[j];
      let k = clamp(1 - Math.abs(lampT - st.t) / 0.085, 0, 1);
      k = k * k * (3 - 2 * k);
      st.ringMat.color.copy(C_MINT).lerp(C_AMBER, k);
      st.ringMat.opacity = 0.45 + 0.45 * k;
      st.ring.scale.setScalar(1 + 0.28 * k);
      st.poleMat.color.copy(C_MINT).lerp(C_AMBER, k);
      st.poleMat.opacity = 0.32 + 0.38 * k;
      st.orbMat.color.copy(C_MINT).lerp(C_AMBER, k);
      st.glowMint.material.opacity = 0.4 * (1 - k);
      st.glowAmber.material.opacity = 0.95 * k;
      st.glowAmber.scale.setScalar(1.4 + 0.35 * Math.sin(t * 3.2 + j) * k + 0.5 * k);
      st.pillarMat.opacity = 0.04 + 0.26 * k;
    }

    // 灯车位置与尾迹
    const ct = clamp(lampT, 0, 1);
    curve.getPointAt(ct, pTmp);
    car.position.set(pTmp.x, 0.16 + Math.sin(t * 3.1) * 0.02, pTmp.z);
    car.scale.setScalar(1 + 0.08 * Math.sin(t * 4.2));
    for (let q = 0; q < trail.length; q++) {
      curve.getPointAt(clamp(ct - (q + 1) * 0.013, 0, 1), pTmp);
      trail[q].position.set(pTmp.x, 0.16, pTmp.z);
    }

    dust.rotation.y = Math.sin(t * 0.18) * 0.04;

    // 站点编号牌跟随三维投影
    for (let g = 0; g < stations.length; g++) {
      const tag = tagEls[g];
      if (!tag) continue;
      stations[g].tip.getWorldPosition(worldV);
      worldV.project(camera);
      const sx = (worldV.x * 0.5 + 0.5) * sizeW;
      projX[g] = sx;
      // 编号牌挂在灯标下方（避开顶部 HUD 与底部提示）
      const sy = (-worldV.y * 0.5 + 0.5) * sizeH + sizeH * 0.135;
      tag.style.transform = `translate3d(${sx.toFixed(1)}px,${sy.toFixed(1)}px,0) translate(-50%,-50%)`;
      tag.style.opacity = worldV.z > 1 ? "0" : "";
    }
  };

  const render = () => renderer.render(scene, camera);

  const stopResize = observeResize(stage, (w, h) => {
    sizeW = w;
    sizeH = h;
    renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 2));
    renderer.setSize(w, h, false);
    camera.aspect = w / Math.max(1, h);
    camera.updateProjectionMatrix();
    if (reducedMotion) {
      update(0, 0);
      render();
    }
  });

  const loop = createLoop({ stage, reducedMotion, update, render });

  return {
    setHover: (index: number) => {
      hoverIdx = index;
    },
    togglePin: (index: number) => {
      pinIdx = pinIdx === index ? -1 : index;
    },
    dispose: () => {
      loop.stop();
      stopResize();
      stage.removeEventListener("dblclick", onDoubleClick);
      stage.removeEventListener("keydown", onKeyDown);
      pointer.dispose();
      disposeScene(renderer, scene);
    },
  };
}
