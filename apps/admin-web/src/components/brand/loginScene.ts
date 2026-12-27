import * as THREE from "three";

export interface LoginSceneHandle {
  dispose: () => void;
}

export interface LoginSceneOptions {
  /** 减少动态效果：只渲染一帧静态画面 */
  reducedMotion?: boolean;
}

const MINT = new THREE.Color("#8fe6cf");
const MINT_DIM = new THREE.Color("#3fae97");
const AMBER = new THREE.Color("#f2b65a");

function createGlowTexture(inner: string, outer: string): THREE.CanvasTexture {
  const size = 128;
  const canvas = document.createElement("canvas");
  canvas.width = size;
  canvas.height = size;
  const ctx = canvas.getContext("2d");
  if (ctx) {
    const g = ctx.createRadialGradient(size / 2, size / 2, 0, size / 2, size / 2, size / 2);
    g.addColorStop(0, inner);
    g.addColorStop(0.35, outer);
    g.addColorStop(1, "rgba(0,0,0,0)");
    ctx.fillStyle = g;
    ctx.fillRect(0, 0, size, size);
  }
  const tex = new THREE.CanvasTexture(canvas);
  tex.colorSpace = THREE.SRGBColorSpace;
  return tex;
}

/**
 * 登录页 3D 场景「守夜穹顶」：
 * 伞骨穹顶（守护伞）+ 琥珀灯芯（守夜灯）+ 轨道微粒与护盾弧（陪伴 / 守护）+ 星尘。
 * 纯 three.js 核心，不引 examples 附加包；透明底叠加在深墨品牌区上。
 * 视差交互只在光标位于动画区（左侧 45% 品牌区）内生效，离开即回正。
 */
export function mountLoginScene(container: HTMLElement, options: LoginSceneOptions = {}): LoginSceneHandle {
  const reducedMotion = Boolean(options.reducedMotion);
  const renderer = new THREE.WebGLRenderer({
    antialias: true,
    alpha: true,
    powerPreference: "low-power",
  });
  renderer.setClearColor(0x000000, 0);
  renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 2));
  renderer.outputColorSpace = THREE.SRGBColorSpace;

  const canvas = renderer.domElement;
  canvas.className = "auth-scene-canvas";
  canvas.setAttribute("aria-hidden", "true");
  container.appendChild(canvas);

  const scene = new THREE.Scene();
  const camera = new THREE.PerspectiveCamera(40, 1, 0.1, 60);
  camera.position.set(0, 0.2, 12.4);

  const disposables: Array<{ dispose: () => void }> = [];
  const track = <T extends { dispose: () => void }>(item: T): T => {
    disposables.push(item);
    return item;
  };

  const glowTexture = track(createGlowTexture("rgba(255, 214, 140, 1)", "rgba(231, 165, 60, 0.55)"));
  const dotTexture = track(createGlowTexture("rgba(255, 255, 255, 1)", "rgba(255, 255, 255, 0.35)"));

  const tilt = new THREE.Group();
  // 场景整体下沉到品牌区下半部，给上方标题与规则文案留出干净底色
  tilt.position.y = -0.85;
  scene.add(tilt);

  /* ---------------- 伞骨穹顶（守护伞） ---------------- */
  const dome = new THREE.Group();
  dome.position.y = -0.15;
  tilt.add(dome);

  const DOME_R = 3.05;
  const DOME_APEX_Y = 1.55; // 穹顶顶点高度（相对 dome 原点）
  const RIM_POLAR = 1.36; // 伞沿极角（约 78°）
  const DOME_CENTER_Y = DOME_APEX_Y - DOME_R;
  const RIBS = 12;
  const ribColor = new THREE.Color("#a9ecdb");

  function domePoint(theta: number, phi: number, rimDip = 0): THREE.Vector3 {
    const sinPhi = Math.sin(phi);
    const y = Math.cos(phi) * DOME_R + DOME_CENTER_Y + rimDip;
    return new THREE.Vector3(Math.cos(theta) * sinPhi * DOME_R, y, Math.sin(theta) * sinPhi * DOME_R);
  }

  // 伞面（极淡的加色壳，给穹顶一点体积感）
  const canopyGeo = track(new THREE.SphereGeometry(DOME_R, 48, 18, 0, Math.PI * 2, 0, RIM_POLAR));
  const canopyMat = track(
    new THREE.MeshBasicMaterial({
      color: new THREE.Color("#1f8f7a"),
      transparent: true,
      opacity: 0.14,
      side: THREE.DoubleSide,
      depthWrite: false,
      blending: THREE.AdditiveBlending,
    }),
  );
  const canopy = new THREE.Mesh(canopyGeo, canopyMat);
  canopy.position.y = DOME_CENTER_Y;
  dome.add(canopy);

  // 伞骨：从顶点到伞沿的 12 根经线
  {
    const ribPositions: number[] = [];
    const steps = 26;
    for (let r = 0; r < RIBS; r += 1) {
      const theta = (r / RIBS) * Math.PI * 2;
      for (let i = 0; i < steps; i += 1) {
        const p0 = domePoint(theta, (i / steps) * RIM_POLAR);
        const p1 = domePoint(theta, ((i + 1) / steps) * RIM_POLAR);
        ribPositions.push(p0.x, p0.y, p0.z, p1.x, p1.y, p1.z);
      }
    }
    const ribGeo = track(new THREE.BufferGeometry());
    ribGeo.setAttribute("position", new THREE.Float32BufferAttribute(ribPositions, 3));
    const ribMat = track(
      new THREE.LineBasicMaterial({ color: ribColor, transparent: true, opacity: 0.27, depthWrite: false }),
    );
    dome.add(new THREE.LineSegments(ribGeo, ribMat));
  }

  // 伞沿：波浪形（每两根伞骨之间下垂，形成伞的扇贝边）
  {
    const rimPoints: number[] = [];
    const segments = 240;
    for (let i = 0; i < segments; i += 1) {
      const a0 = (i / segments) * Math.PI * 2;
      const a1 = ((i + 1) / segments) * Math.PI * 2;
      const dip = (a: number) => -0.34 * Math.pow(Math.sin((a * RIBS) / 2), 2);
      const p0 = domePoint(a0, RIM_POLAR, dip(a0));
      const p1 = domePoint(a1, RIM_POLAR, dip(a1));
      rimPoints.push(p0.x, p0.y, p0.z, p1.x, p1.y, p1.z);
    }
    const rimGeo = track(new THREE.BufferGeometry());
    rimGeo.setAttribute("position", new THREE.Float32BufferAttribute(rimPoints, 3));
    const rimMat = track(
      new THREE.LineBasicMaterial({ color: MINT, transparent: true, opacity: 0.55, depthWrite: false }),
    );
    dome.add(new THREE.LineSegments(rimGeo, rimMat));
  }

  // 纬线圈（两道细环，强化穹顶结构）
  {
    const ringPositions: number[] = [];
    const segments = 120;
    for (const phi of [0.62, 1.0]) {
      for (let i = 0; i < segments; i += 1) {
        const a0 = (i / segments) * Math.PI * 2;
        const a1 = ((i + 1) / segments) * Math.PI * 2;
        const p0 = domePoint(a0, phi);
        const p1 = domePoint(a1, phi);
        ringPositions.push(p0.x, p0.y, p0.z, p1.x, p1.y, p1.z);
      }
    }
    const ringGeo = track(new THREE.BufferGeometry());
    ringGeo.setAttribute("position", new THREE.Float32BufferAttribute(ringPositions, 3));
    const ringMat = track(
      new THREE.LineBasicMaterial({ color: MINT_DIM, transparent: true, opacity: 0.22, depthWrite: false }),
    );
    dome.add(new THREE.LineSegments(ringGeo, ringMat));
  }

  /* ---------------- 守夜灯（琥珀灯芯 + 光晕） ---------------- */
  const lamp = new THREE.Group();
  lamp.position.set(0, -0.42, 0);
  tilt.add(lamp);

  const coreGeo = track(new THREE.SphereGeometry(0.3, 28, 28));
  const coreMat = track(new THREE.MeshBasicMaterial({ color: new THREE.Color("#ffd89a") }));
  const core = new THREE.Mesh(coreGeo, coreMat);
  lamp.add(core);

  const haloMat = track(
    new THREE.SpriteMaterial({
      map: glowTexture,
      color: new THREE.Color("#ffb95a"),
      transparent: true,
      opacity: 0.85,
      depthWrite: false,
      blending: THREE.AdditiveBlending,
    }),
  );
  const halo = new THREE.Sprite(haloMat);
  halo.scale.set(3.4, 3.4, 1);
  lamp.add(halo);

  const haloWideMat = track(
    new THREE.SpriteMaterial({
      map: glowTexture,
      color: new THREE.Color("#e7a53c"),
      transparent: true,
      opacity: 0.28,
      depthWrite: false,
      blending: THREE.AdditiveBlending,
    }),
  );
  const haloWide = new THREE.Sprite(haloWideMat);
  haloWide.scale.set(7.2, 7.2, 1);
  lamp.add(haloWide);

  // 灯下光柱（极淡的加色圆锥，暗示守夜灯向下照看）
  const beamGeo = track(new THREE.ConeGeometry(1.15, 2.6, 32, 1, true));
  const beamMat = track(
    new THREE.MeshBasicMaterial({
      color: new THREE.Color("#e7a53c"),
      transparent: true,
      opacity: 0.05,
      side: THREE.DoubleSide,
      depthWrite: false,
      blending: THREE.AdditiveBlending,
    }),
  );
  const beam = new THREE.Mesh(beamGeo, beamMat);
  beam.position.set(0, -1.75, 0);
  lamp.add(beam);

  /* ---------------- 轨道微粒（陪伴） ---------------- */
  const orbit = new THREE.Group();
  orbit.position.y = -0.15;
  orbit.rotation.x = 0.46;
  orbit.rotation.z = -0.22;
  tilt.add(orbit);

  const ORBIT_COUNT = 150;
  {
    const positions = new Float32Array(ORBIT_COUNT * 3);
    const colors = new Float32Array(ORBIT_COUNT * 3);
    for (let i = 0; i < ORBIT_COUNT; i += 1) {
      const angle = (i / ORBIT_COUNT) * Math.PI * 2 + (Math.random() - 0.5) * 0.12;
      const radius = 4.15 + (Math.random() - 0.5) * 0.5;
      const y = (Math.random() - 0.5) * 0.26;
      positions[i * 3] = Math.cos(angle) * radius;
      positions[i * 3 + 1] = y;
      positions[i * 3 + 2] = Math.sin(angle) * radius;
      const c = Math.random() < 0.22 ? AMBER : Math.random() < 0.5 ? MINT : MINT_DIM;
      colors[i * 3] = c.r;
      colors[i * 3 + 1] = c.g;
      colors[i * 3 + 2] = c.b;
    }
    const orbitGeo = track(new THREE.BufferGeometry());
    orbitGeo.setAttribute("position", new THREE.BufferAttribute(positions, 3));
    orbitGeo.setAttribute("color", new THREE.BufferAttribute(colors, 3));
    const orbitMat = track(
      new THREE.PointsMaterial({
        size: 0.11,
        map: dotTexture,
        vertexColors: true,
        transparent: true,
        opacity: 0.9,
        depthWrite: false,
        blending: THREE.AdditiveBlending,
        sizeAttenuation: true,
      }),
    );
    orbit.add(new THREE.Points(orbitGeo, orbitMat));
  }

  /* ---------------- 守护弧（两道反向缓转的护盾弧） ---------------- */
  const arcs = new THREE.Group();
  arcs.position.y = -0.15;
  tilt.add(arcs);

  const arcSpecs = [
    { radius: 4.75, tube: 0.016, arc: Math.PI * 0.72, color: "#e7a53c", opacity: 0.5, rot: [0.32, 0.2, -0.5] },
    { radius: 5.15, tube: 0.012, arc: Math.PI * 0.58, color: "#8fe6cf", opacity: 0.36, rot: [-0.4, -0.5, 0.62] },
  ];
  const arcMeshes: THREE.Mesh[] = [];
  for (const spec of arcSpecs) {
    const geo = track(new THREE.TorusGeometry(spec.radius, spec.tube, 8, 140, spec.arc));
    const mat = track(
      new THREE.MeshBasicMaterial({
        color: new THREE.Color(spec.color),
        transparent: true,
        opacity: spec.opacity,
        depthWrite: false,
        blending: THREE.AdditiveBlending,
      }),
    );
    const mesh = new THREE.Mesh(geo, mat);
    mesh.rotation.set(spec.rot[0], spec.rot[1], spec.rot[2]);
    arcs.add(mesh);
    arcMeshes.push(mesh);
  }

  /* ---------------- 星尘 ---------------- */
  const dust = new THREE.Group();
  tilt.add(dust);
  {
    const DUST_COUNT = 420;
    const positions = new Float32Array(DUST_COUNT * 3);
    const colors = new Float32Array(DUST_COUNT * 3);
    for (let i = 0; i < DUST_COUNT; i += 1) {
      const r = 8 + Math.random() * 9;
      const theta = Math.random() * Math.PI * 2;
      const phi = Math.acos(2 * Math.random() - 1);
      positions[i * 3] = r * Math.sin(phi) * Math.cos(theta);
      positions[i * 3 + 1] = r * Math.cos(phi) * 0.7;
      positions[i * 3 + 2] = r * Math.sin(phi) * Math.sin(theta) - 6;
      const c = Math.random() < 0.18 ? AMBER : MINT;
      const dim = 0.45 + Math.random() * 0.55;
      colors[i * 3] = c.r * dim;
      colors[i * 3 + 1] = c.g * dim;
      colors[i * 3 + 2] = c.b * dim;
    }
    const dustGeo = track(new THREE.BufferGeometry());
    dustGeo.setAttribute("position", new THREE.BufferAttribute(positions, 3));
    dustGeo.setAttribute("color", new THREE.BufferAttribute(colors, 3));
    const dustMat = track(
      new THREE.PointsMaterial({
        size: 0.14,
        map: dotTexture,
        vertexColors: true,
        transparent: true,
        opacity: 0.62,
        depthWrite: false,
        blending: THREE.AdditiveBlending,
        sizeAttenuation: true,
      }),
    );
    dust.add(new THREE.Points(dustGeo, dustMat));
  }

  /* ---------------- 尺寸 / 交互 / 循环 ---------------- */
  function resize() {
    const width = container.clientWidth || 1;
    const height = container.clientHeight || 1;
    renderer.setSize(width, height, false);
    camera.aspect = width / height;
    // 窄屏时相机后退一点，保证穹顶完整入画
    camera.position.z = width < 460 ? 15.6 : 12.4;
    camera.updateProjectionMatrix();
  }

  const pointer = { x: 0, y: 0 };
  const pointerTarget = { x: 0, y: 0 };
  let pointerInside = false;

  function setPointerInside(next: boolean) {
    if (pointerInside === next) return;
    pointerInside = next;
    container.classList.toggle("is-pointer-inside", next);
  }

  /** 光标离开动画区：视差目标回正，场景恢复自然状态 */
  function resetPointer() {
    pointerTarget.x = 0;
    pointerTarget.y = 0;
    setPointerInside(false);
  }

  function handlePointerMove(event: PointerEvent) {
    const rect = container.getBoundingClientRect();
    if (rect.width === 0 || rect.height === 0) {
      resetPointer();
      return;
    }
    // 只有光标位于 3D 动画区域（左侧 45% 品牌区）内才驱动视差；
    // 右侧白色表单区及区域外移动一律视为「不在场」，视差缓慢回正
    const inside =
      event.clientX >= rect.left &&
      event.clientX <= rect.right &&
      event.clientY >= rect.top &&
      event.clientY <= rect.bottom;
    if (!inside) {
      resetPointer();
      return;
    }
    setPointerInside(true);
    const nx = (event.clientX - rect.left) / rect.width;
    const ny = (event.clientY - rect.top) / rect.height;
    pointerTarget.x = Math.max(-1, Math.min(1, (nx - 0.5) * 2));
    pointerTarget.y = Math.max(-1, Math.min(1, (ny - 0.5) * 2));
  }

  function handlePointerLeave() {
    resetPointer();
  }

  let rafId = 0;
  let running = false;
  let visible = true;
  let lastTime = 0;
  let elapsed = 0;

  function renderFrame(dt: number) {
    elapsed += dt;

    // 指针视差（平滑跟随）
    const ease = 1 - Math.pow(0.001, dt);
    pointer.x += (pointerTarget.x - pointer.x) * ease;
    pointer.y += (pointerTarget.y - pointer.y) * ease;
    tilt.rotation.y = pointer.x * 0.26;
    tilt.rotation.x = pointer.y * 0.16 + Math.sin(elapsed * 0.28) * 0.03;
    tilt.position.x = -pointer.x * 0.18;
    tilt.position.y = -0.85 + pointer.y * -0.08;

    dome.rotation.y = elapsed * 0.16;
    dome.position.y = -0.15 + Math.sin(elapsed * 0.5) * 0.06;

    orbit.rotation.y = -elapsed * 0.1;

    arcs.rotation.y = elapsed * 0.08;
    arcs.rotation.x = Math.sin(elapsed * 0.22) * 0.06;

    dust.rotation.y = elapsed * 0.012;

    // 守夜灯呼吸
    const breath = 0.5 + 0.5 * Math.sin(elapsed * 1.45);
    const pulse = 1 + breath * 0.1;
    core.scale.setScalar(pulse);
    halo.scale.setScalar(3.2 + breath * 0.55);
    haloMat.opacity = 0.72 + breath * 0.22;
    haloWide.scale.setScalar(6.8 + breath * 1.1);
    haloWideMat.opacity = 0.2 + breath * 0.12;
    lamp.position.y = -0.42 + Math.sin(elapsed * 0.9) * 0.08;
    beamMat.opacity = 0.032 + breath * 0.028;

    renderer.render(scene, camera);
  }

  function tick(now: number) {
    if (!running) return;
    rafId = window.requestAnimationFrame(tick);
    const dt = lastTime === 0 ? 0.016 : Math.min(0.05, (now - lastTime) / 1000);
    lastTime = now;
    renderFrame(dt);
  }

  function start() {
    if (running || reducedMotion) return;
    running = true;
    lastTime = 0;
    rafId = window.requestAnimationFrame(tick);
  }

  function stop() {
    running = false;
    if (rafId) {
      window.cancelAnimationFrame(rafId);
      rafId = 0;
    }
  }

  function syncLoopState() {
    if (reducedMotion) {
      stop();
      renderFrame(0);
      return;
    }
    if (visible && !document.hidden) start();
    else stop();
  }

  function handleVisibility() {
    syncLoopState();
  }

  const resizeObserver = new ResizeObserver(() => {
    resize();
    if (!running) renderFrame(0);
  });
  resizeObserver.observe(container);

  const intersectionObserver = new IntersectionObserver(
    (entries) => {
      visible = entries.some((entry) => entry.isIntersecting);
      syncLoopState();
    },
    { threshold: 0.01 },
  );
  intersectionObserver.observe(container);

  function handleContextLost(event: Event) {
    event.preventDefault();
    stop();
    container.classList.add("is-lost");
  }

  window.addEventListener("pointermove", handlePointerMove, { passive: true });
  document.documentElement.addEventListener("pointerleave", handlePointerLeave);
  window.addEventListener("blur", handlePointerLeave);
  document.addEventListener("visibilitychange", handleVisibility);
  canvas.addEventListener("webglcontextlost", handleContextLost);

  resize();
  renderFrame(0);
  syncLoopState();
  // 入场淡入由 CSS 过渡接管
  requestAnimationFrame(() => canvas.classList.add("is-ready"));

  return {
    dispose() {
      stop();
      window.removeEventListener("pointermove", handlePointerMove);
      document.documentElement.removeEventListener("pointerleave", handlePointerLeave);
      window.removeEventListener("blur", handlePointerLeave);
      document.removeEventListener("visibilitychange", handleVisibility);
      canvas.removeEventListener("webglcontextlost", handleContextLost);
      container.classList.remove("is-pointer-inside");
      resizeObserver.disconnect();
      intersectionObserver.disconnect();
      for (const item of disposables) item.dispose();
      renderer.dispose();
      renderer.forceContextLoss();
      if (canvas.parentElement === container) container.removeChild(canvas);
    },
  };
}
