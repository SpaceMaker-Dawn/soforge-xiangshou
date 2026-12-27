/* ============================================================
   守伴 GuardCare · 官网 / H5 官网 3D 交互场景（设计稿）
   three.js r188 —— 全局 THREE 由 design/assets/vendor/three.r188.iife.js 提供（本地文件，无外链）
   三个场景（与 design/website/index.html 的 .gl-stage[data-scene] 一一对应）：
     lamp 首屏值守牌「灯窗」   守夜灯 · 同轨（伞骨穹顶 + 守护轨 + 同行星 + 点亮脉冲）
     flow 四站流程「同轨导视」  轨道 + 四座站点灯标 + 随行的灯车
     dome 边界板块「守夜穹顶」  穹顶 + 守夜灯 + 护盾弧 + 红色边界虚线环
   工程口径：
     - 不可见（IntersectionObserver）/ 标签页隐藏（visibilitychange）即停 rAF；
     - devicePixelRatio ≤ 2；ResizeObserver 同步尺寸；
     - 无 WebGL / three 缺失 / 初始化失败 → .gl-off 显示 CSS 静态降级；
     - prefers-reduced-motion: reduce → 只渲染一帧静态画面，不启动循环。
   ============================================================ */
(function () {
  'use strict';

  var T = window.THREE;
  var stages = Array.prototype.slice.call(document.querySelectorAll('.gl-stage[data-scene]'));
  if (!stages.length) return;

  function markFallback(stage) {
    stage.classList.remove('gl-on');
    stage.classList.add('gl-off');
    stage.setAttribute('data-gl', 'fallback');
  }
  function markReady(stage) {
    stage.setAttribute('data-gl', 'ready');
    stage.classList.add('gl-on');
  }
  function webglOK() {
    try {
      var c = document.createElement('canvas');
      return !!(c.getContext('webgl2') || c.getContext('webgl') || c.getContext('experimental-webgl'));
    } catch (e) { return false; }
  }

  if (!T || !webglOK()) { stages.forEach(markFallback); return; }

  var reduceMotion = !!(window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches);

  var PALETTE = {
    amber: 0xE7A53C, amberHi: 0xFFE7BE, mint: 0x8FE6CF, teal: 0x3FAE97, tealDeep: 0x1F8F7A,
    paper: 0xF3F7F4, red: 0xB4452F, redHi: 0xF08A72
  };
  var C_AMBER = new T.Color(PALETTE.amber);
  var C_MINT = new T.Color(PALETTE.mint);

  /* ---------------- 通用数学 / 纹理 ---------------- */
  function damp(cur, target, lambda, dt) {
    return cur + (target - cur) * (1 - Math.exp(-lambda * dt));
  }
  function clamp(v, a, b) { return Math.min(b, Math.max(a, v)); }
  function lerp(a, b, t) { return a + (b - a) * t; }

  var glowCache = {};
  function glowTexture(key, stops) {
    if (glowCache[key]) return glowCache[key];
    var c = document.createElement('canvas');
    c.width = 128; c.height = 128;
    var g = c.getContext('2d');
    var grd = g.createRadialGradient(64, 64, 0, 64, 64, 64);
    stops.forEach(function (s) { grd.addColorStop(s[0], s[1]); });
    g.fillStyle = grd;
    g.fillRect(0, 0, 128, 128);
    var tex = new T.CanvasTexture(c);
    tex.colorSpace = T.SRGBColorSpace;
    tex.needsUpdate = true;
    glowCache[key] = tex;
    return tex;
  }
  var AMBER_STOPS = [[0, 'rgba(255,232,190,0.96)'], [0.22, 'rgba(255,196,108,0.58)'], [0.52, 'rgba(231,165,60,0.2)'], [1, 'rgba(231,165,60,0)']];
  var MINT_STOPS = [[0, 'rgba(228,255,248,0.92)'], [0.28, 'rgba(143,230,207,0.42)'], [0.58, 'rgba(63,174,151,0.13)'], [1, 'rgba(63,174,151,0)']];

  function makeGlowSprite(texKey, stops, size, opacity) {
    var mat = new T.SpriteMaterial({
      map: glowTexture(texKey, stops), transparent: true, opacity: opacity == null ? 1 : opacity,
      blending: T.AdditiveBlending, depthWrite: false
    });
    var sp = new T.Sprite(mat);
    sp.scale.set(size, size, 1);
    return sp;
  }

  function makeRingMesh(radius, tube, color, opacity, arc) {
    var geo = new T.TorusGeometry(radius, tube, 6, 128, arc == null ? Math.PI * 2 : arc);
    var mat = new T.MeshBasicMaterial({ color: color, transparent: true, opacity: opacity, blending: T.AdditiveBlending, depthWrite: false });
    return new T.Mesh(geo, mat);
  }

  /* 伞骨穹顶：12 根经线 + 2 道纬线圈 + 波浪伞沿 + 极淡加色伞面（与品牌页「守夜穹顶」同一构造） */
  function buildDome(opts) {
    var R = opts.radius, ribs = opts.ribs || 12, lat = opts.latitudes || [0.7, 1.1];
    var thetaMax = opts.thetaMax || 1.7, scallop = opts.scallop == null ? 0.14 : opts.scallop;
    var group = new T.Group();
    var SEG = 26, i, s, k, a, prev, p;

    // 经线（伞骨）
    var ribPos = [];
    for (i = 0; i < ribs; i++) {
      var phi = (i / ribs) * Math.PI * 2;
      prev = null;
      for (s = 0; s <= SEG; s++) {
        var th = (s / SEG) * thetaMax;
        p = [R * Math.sin(th) * Math.cos(phi), R * Math.cos(th), R * Math.sin(th) * Math.sin(phi)];
        if (prev) ribPos.push(prev[0], prev[1], prev[2], p[0], p[1], p[2]);
        prev = p;
      }
    }
    var ribGeo = new T.BufferGeometry();
    ribGeo.setAttribute('position', new T.Float32BufferAttribute(ribPos, 3));
    var ribMat = new T.LineBasicMaterial({ color: PALETTE.mint, transparent: true, opacity: opts.ribOpacity == null ? 0.3 : opts.ribOpacity, blending: T.AdditiveBlending, depthWrite: false });
    group.add(new T.LineSegments(ribGeo, ribMat));

    // 纬线圈
    var latPos = [];
    lat.forEach(function (th2) {
      var rr = R * Math.sin(th2), yy = R * Math.cos(th2), N = 96;
      prev = null;
      for (k = 0; k <= N; k++) {
        a = (k / N) * Math.PI * 2;
        p = [rr * Math.cos(a), yy, rr * Math.sin(a)];
        if (prev) latPos.push(prev[0], prev[1], prev[2], p[0], p[1], p[2]);
        prev = p;
      }
    });
    var latGeo = new T.BufferGeometry();
    latGeo.setAttribute('position', new T.Float32BufferAttribute(latPos, 3));
    var latMat = new T.LineBasicMaterial({ color: PALETTE.teal, transparent: true, opacity: opts.latOpacity == null ? 0.3 : opts.latOpacity, blending: T.AdditiveBlending, depthWrite: false });
    group.add(new T.LineSegments(latGeo, latMat));

    // 波浪伞沿（每两根伞骨之间下垂）
    var rimPos = [];
    var rimR = R * Math.sin(thetaMax), rimY = R * Math.cos(thetaMax), RN = 240, halfRibs = ribs / 2;
    prev = null;
    for (k = 0; k <= RN; k++) {
      a = (k / RN) * Math.PI * 2;
      var yy2 = rimY - scallop * Math.abs(Math.sin(halfRibs * a));
      p = [rimR * Math.cos(a), yy2, rimR * Math.sin(a)];
      if (prev) rimPos.push(prev[0], prev[1], prev[2], p[0], p[1], p[2]);
      prev = p;
    }
    var rimGeo = new T.BufferGeometry();
    rimGeo.setAttribute('position', new T.Float32BufferAttribute(rimPos, 3));
    var rimMat = new T.LineBasicMaterial({ color: PALETTE.mint, transparent: true, opacity: opts.rimOpacity == null ? 0.55 : opts.rimOpacity, blending: T.AdditiveBlending, depthWrite: false });
    group.add(new T.LineSegments(rimGeo, rimMat));

    // 极淡加色伞面
    var canopyMat = new T.MeshBasicMaterial({ color: PALETTE.tealDeep, transparent: true, opacity: opts.canopyOpacity == null ? 0.08 : opts.canopyOpacity, blending: T.AdditiveBlending, depthWrite: false, side: T.DoubleSide });
    var canopy = new T.Mesh(new T.SphereGeometry(R * 0.985, 32, 16, 0, Math.PI * 2, 0, thetaMax), canopyMat);
    group.add(canopy);

    group.userData.mats = { rib: ribMat, lat: latMat, rim: rimMat, canopy: canopyMat };
    return group;
  }

  /* 轨道微粒（局部 XY 平面上的椭圆环） */
  function makeOrbitPoints(opts) {
    var count = opts.count || 120, rMin = opts.rMin, rMax = opts.rMax;
    var amberRatio = opts.amberRatio == null ? 0.22 : opts.amberRatio;
    var pos = new Float32Array(count * 3), col = new Float32Array(count * 3);
    for (var i = 0; i < count; i++) {
      var a = Math.random() * Math.PI * 2;
      var r = rMin + Math.random() * (rMax - rMin);
      pos[i * 3] = Math.cos(a) * r;
      pos[i * 3 + 1] = Math.sin(a) * r;
      pos[i * 3 + 2] = (Math.random() - 0.5) * (opts.zJitter == null ? 0.45 : opts.zJitter);
      var c = Math.random() < amberRatio ? C_AMBER : C_MINT;
      var dim = 0.5 + Math.random() * 0.5;
      col[i * 3] = c.r * dim; col[i * 3 + 1] = c.g * dim; col[i * 3 + 2] = c.b * dim;
    }
    var geo = new T.BufferGeometry();
    geo.setAttribute('position', new T.BufferAttribute(pos, 3));
    geo.setAttribute('color', new T.BufferAttribute(col, 3));
    var mat = new T.PointsMaterial({
      size: opts.size || 0.06, vertexColors: true, transparent: true,
      opacity: opts.opacity == null ? 0.85 : opts.opacity, blending: T.AdditiveBlending, depthWrite: false, sizeAttenuation: true
    });
    return new T.Points(geo, mat);
  }

  /* 远景星尘（压扁的球壳，适配宽幅灯窗） */
  function makeDustPoints(opts) {
    var count = opts.count || 200;
    var pos = new Float32Array(count * 3), col = new Float32Array(count * 3);
    var amberRatio = opts.amberRatio == null ? 0.15 : opts.amberRatio;
    for (var i = 0; i < count; i++) {
      var u = Math.random() * 2 - 1, a = Math.random() * Math.PI * 2;
      var s = Math.sqrt(1 - u * u);
      var r = opts.rMin + Math.random() * (opts.rMax - opts.rMin);
      pos[i * 3] = Math.cos(a) * s * r;
      pos[i * 3 + 1] = u * r * 0.58;
      pos[i * 3 + 2] = Math.sin(a) * s * r * 0.5;
      var c = Math.random() < amberRatio ? C_AMBER : C_MINT;
      var dim = 0.3 + Math.random() * 0.7;
      col[i * 3] = c.r * dim; col[i * 3 + 1] = c.g * dim; col[i * 3 + 2] = c.b * dim;
    }
    var geo = new T.BufferGeometry();
    geo.setAttribute('position', new T.BufferAttribute(pos, 3));
    geo.setAttribute('color', new T.BufferAttribute(col, 3));
    var mat = new T.PointsMaterial({
      size: opts.size || 0.05, vertexColors: true, transparent: true,
      opacity: opts.opacity == null ? 0.5 : opts.opacity, blending: T.AdditiveBlending, depthWrite: false, sizeAttenuation: true
    });
    return new T.Points(geo, mat);
  }

  /* 指针视差 + 拖拽旋转的公共绑定（不拦截纵向滚动，横向拖拽旋转） */
  function bindStagePointer(stage, handlers) {
    var drag = { active: false, moved: false, lastX: 0, lastY: 0, downX: 0, downY: 0 };
    var state = { x: 0, y: 0, inside: false, dragging: false };

    function rel(e) {
      var r = stage.getBoundingClientRect();
      state.x = clamp(((e.clientX - r.left) / r.width) * 2 - 1, -1, 1);
      state.y = clamp(-(((e.clientY - r.top) / r.height) * 2 - 1), -1, 1);
    }
    stage.addEventListener('pointermove', function (e) {
      rel(e);
      state.inside = true;
      if (!drag.active) return;
      var dx = e.clientX - drag.lastX, dy = e.clientY - drag.lastY;
      drag.lastX = e.clientX; drag.lastY = e.clientY;
      if (Math.abs(e.clientX - drag.downX) + Math.abs(e.clientY - drag.downY) > 5) drag.moved = true;
      if (handlers.onDrag) handlers.onDrag(dx, dy);
    });
    stage.addEventListener('pointerdown', function (e) {
      if (e.button != null && e.button !== 0) return;
      drag.active = true; drag.moved = false;
      drag.lastX = drag.downX = e.clientX; drag.lastY = drag.downY = e.clientY;
      state.dragging = true;
      stage.classList.add('is-dragging');
      try { stage.setPointerCapture(e.pointerId); } catch (err) { /* noop */ }
    });
    function end(e) {
      if (!drag.active) return;
      drag.active = false; state.dragging = false;
      stage.classList.remove('is-dragging');
      try { stage.releasePointerCapture(e.pointerId); } catch (err) { /* noop */ }
      if (e.pointerType && e.pointerType !== 'mouse') { state.inside = false; state.x = 0; state.y = 0; }
      if (!drag.moved && handlers.onTap) handlers.onTap();
    }
    stage.addEventListener('pointerup', end);
    stage.addEventListener('pointercancel', function (e) {
      if (!drag.active) return;
      drag.active = false; state.dragging = false;
      stage.classList.remove('is-dragging');
      try { stage.releasePointerCapture(e.pointerId); } catch (err) { /* noop */ }
    });
    stage.addEventListener('pointerleave', function () {
      if (drag.active) return;
      state.inside = false; state.x = 0; state.y = 0;
    });
    return state;
  }

  /* ============================================================
     场景一 · 首屏值守牌灯窗「守夜灯 · 同轨」
     ============================================================ */
  function createLampScene(stage) {
    var canvas = stage.querySelector('canvas');
    var renderer = new T.WebGLRenderer({ canvas: canvas, antialias: true, alpha: true, powerPreference: 'low-power' });
    renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 2));
    renderer.setClearColor(0x000000, 0);

    var scene = new T.Scene();
    var camera = new T.PerspectiveCamera(36, 2.2, 0.1, 80);
    camera.position.set(0, 0.55, 9.4);
    camera.lookAt(0, 0.12, 0);

    var rig = new T.Group();
    scene.add(rig);

    // 伞骨穹顶
    var dome = buildDome({ radius: 1.95, ribs: 12, latitudes: [0.74, 1.14], thetaMax: 1.7, scallop: 0.15, ribOpacity: 0.3, latOpacity: 0.3, rimOpacity: 0.55, canopyOpacity: 0.07 });
    dome.position.y = -0.1;
    rig.add(dome);

    // 守夜灯
    var lamp = new T.Group();
    lamp.position.set(0, -0.12, 0);
    rig.add(lamp);
    var core = new T.Mesh(new T.SphereGeometry(0.34, 32, 24), new T.MeshBasicMaterial({ color: PALETTE.amberHi }));
    lamp.add(core);
    var shellMat = new T.MeshBasicMaterial({ color: PALETTE.amber, transparent: true, opacity: 0.2, blending: T.AdditiveBlending, depthWrite: false });
    var shell = new T.Mesh(new T.SphereGeometry(0.58, 24, 18), shellMat);
    lamp.add(shell);
    var glow = makeGlowSprite('amber', AMBER_STOPS, 3.4, 0.92);
    lamp.add(glow);

    var haloWrapA = new T.Group(); haloWrapA.rotation.x = 1.3; lamp.add(haloWrapA);
    var haloA = makeRingMesh(0.82, 0.013, PALETTE.amber, 0.55); haloWrapA.add(haloA);
    var haloWrapB = new T.Group(); haloWrapB.rotation.set(1.12, 0.4, 0); lamp.add(haloWrapB);
    var haloB = makeRingMesh(1.14, 0.009, PALETTE.mint, 0.3); haloWrapB.add(haloB);

    var coneMat = new T.MeshBasicMaterial({ color: PALETTE.amber, transparent: true, opacity: 0.05, blending: T.AdditiveBlending, depthWrite: false, side: T.DoubleSide });
    var cone = new T.Mesh(new T.ConeGeometry(0.7, 1.8, 24, 1, true), coneMat);
    cone.position.y = -0.92;
    lamp.add(cone);

    // 守护轨 A + 同行星
    var railA = new T.Group(); railA.rotation.set(1.18, 0, -0.22); rig.add(railA);
    railA.add(makeRingMesh(2.72, 0.011, PALETTE.amber, 0.42));
    var star = new T.Mesh(new T.SphereGeometry(0.1, 16, 12), new T.MeshBasicMaterial({ color: 0xFFF4DC }));
    star.add(makeGlowSprite('amberSoft', AMBER_STOPS, 1.05, 0.75));
    star.position.set(2.72, 0, 0);
    var starPivot = new T.Group();
    starPivot.rotation.z = 0.85;
    starPivot.add(star);
    railA.add(starPivot);

    // 守护轨 B
    var railB = new T.Group(); railB.rotation.set(1.3, 0, 0.2); rig.add(railB);
    railB.add(makeRingMesh(3.04, 0.008, PALETTE.mint, 0.2));

    // 轨道微粒
    var orbitWrap = new T.Group(); orbitWrap.rotation.set(1.18, 0, -0.22); rig.add(orbitWrap);
    var orbitSpin = new T.Group(); orbitWrap.add(orbitSpin);
    orbitSpin.add(makeOrbitPoints({ count: 130, rMin: 2.25, rMax: 3.25, amberRatio: 0.22, size: 0.055, opacity: 0.8, zJitter: 0.4 }));

    // 星尘
    var dust = makeDustPoints({ count: 240, rMin: 4.6, rMax: 8.6, amberRatio: 0.14, size: 0.05, opacity: 0.5 });
    rig.add(dust);

    // 点亮脉冲环
    var pulses = [];
    for (var i = 0; i < 3; i++) {
      var pMat = new T.MeshBasicMaterial({ color: PALETTE.amber, transparent: true, opacity: 0, blending: T.AdditiveBlending, depthWrite: false, side: T.DoubleSide });
      var pMesh = new T.Mesh(new T.RingGeometry(0.86, 0.905, 96), pMat);
      pMesh.rotation.x = -1.15;
      pMesh.position.y = -0.62;
      pMesh.visible = false;
      rig.add(pMesh);
      pulses.push({ mesh: pMesh, t: 1 });
    }
    var pulseQueue = [];

    var baseSpin = 0.32, followY = 0, followX = 0, boost = 0, starA = 0.85, orbitA = 0, litT = 0;
    var hintEl = stage.querySelector('.stage-hint');

    function ignite() {
      if (reduceMotion) return;
      boost = 1;
      pulses[0].t = 0; pulses[0].mesh.visible = true;
      pulseQueue.length = 0; pulseQueue.push(0.16, 0.32);
      litT = 3.2;
      stage.classList.add('is-lit');
      if (hintEl) hintEl.setAttribute('aria-live', 'polite');
    }

    var ptr = bindStagePointer(stage, {
      onDrag: function (dx) { baseSpin += dx * 0.0085; },
      onTap: ignite
    });

    stage.addEventListener('keydown', function (e) {
      if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); ignite(); }
    });

    function update(dt, t) {
      if (!ptr.dragging) baseSpin += dt * (0.1 + boost * 0.85);
      followY = damp(followY, (ptr.dragging || !ptr.inside) ? 0 : ptr.x * 0.42, 3.2, dt);
      followX = damp(followX, (ptr.dragging || !ptr.inside) ? 0 : ptr.y * 0.14, 3.2, dt);
      rig.rotation.y = baseSpin + followY;
      rig.rotation.x = -0.06 + followX;

      boost = damp(boost, 0, 1.7, dt);

      var breath = 0.5 + 0.5 * Math.sin(t * 2.3);
      var k = boost;
      core.scale.setScalar(1 + 0.05 * breath + 0.32 * k);
      glow.scale.setScalar(3.3 + 0.4 * breath + 1.9 * k);
      glow.material.opacity = 0.78 + 0.14 * breath + 0.12 * k;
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
          for (var j = 0; j < pulses.length; j++) {
            if (pulses[j].t >= 1) { pulses[j].t = 0; pulses[j].mesh.visible = true; break; }
          }
        }
      }
      for (var n = 0; n < pulses.length; n++) {
        var p = pulses[n];
        if (p.t >= 1) continue;
        p.t += dt / 1.5;
        var q = clamp(p.t, 0, 1);
        var e = 1 - Math.pow(1 - q, 2.2);
        p.mesh.scale.setScalar(lerp(0.75, 4.6, e));
        p.mesh.material.opacity = 0.7 * Math.pow(1 - q, 1.6);
        if (q >= 1) p.mesh.visible = false;
      }

      if (litT > 0) {
        litT -= dt;
        if (litT <= 0) stage.classList.remove('is-lit');
      }
    }

    return {
      stage: stage, visible: false,
      update: update,
      render: function () { renderer.render(scene, camera); },
      resize: function (w, h) {
        renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 2));
        renderer.setSize(w, h, false);
        camera.aspect = w / Math.max(1, h);
        camera.updateProjectionMatrix();
      }
    };
  }

  /* ============================================================
     场景二 · 四站流程「同轨导视」
     ============================================================ */
  function createFlowScene(stage) {
    var canvas = stage.querySelector('canvas');
    var renderer = new T.WebGLRenderer({ canvas: canvas, antialias: true, alpha: true, powerPreference: 'low-power' });
    renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 2));
    renderer.setClearColor(0x000000, 0);

    var scene = new T.Scene();
    var camera = new T.PerspectiveCamera(30, 5.8, 0.1, 80);
    camera.position.set(0, 1.72, 6.7);
    camera.lookAt(0, 0.2, 0);

    var rig = new T.Group();
    scene.add(rig);

    // 轨道曲线（XZ 平面上的缓 S 形）
    var SPAN = 8.9;
    var pts = [];
    for (var i = 0; i <= 24; i++) {
      var x = -SPAN + (i / 24) * SPAN * 2;
      pts.push(new T.Vector3(x, 0, 0.92 * Math.sin(x * 0.42)));
    }
    var curve = new T.CatmullRomCurve3(pts);

    function offsetCurve(offset) {
      var list = [];
      for (var j = 0; j <= 44; j++) {
        var t = j / 44;
        var p = curve.getPointAt(t);
        var tg = curve.getTangentAt(t);
        var len = Math.hypot(tg.x, tg.z) || 1;
        var nx = -tg.z / len, nz = tg.x / len;
        list.push(new T.Vector3(p.x + nx * offset, 0.02, p.z + nz * offset));
      }
      return new T.CatmullRomCurve3(list);
    }

    // 双轨 + 枕木
    var railMat = new T.MeshBasicMaterial({ color: PALETTE.mint, transparent: true, opacity: 0.5 });
    rig.add(new T.Mesh(new T.TubeGeometry(offsetCurve(0.17), 180, 0.03, 6, false), railMat));
    rig.add(new T.Mesh(new T.TubeGeometry(offsetCurve(-0.17), 180, 0.03, 6, false), railMat));

    var sleeperGeo = new T.BoxGeometry(0.64, 0.03, 0.085);
    var sleeperMat = new T.MeshBasicMaterial({ color: PALETTE.teal, transparent: true, opacity: 0.42 });
    var pTmp = new T.Vector3(), tTmp = new T.Vector3();
    for (var s = 0; s < 40; s++) {
      var st = 0.015 + (s / 39) * 0.97;
      curve.getPointAt(st, pTmp); curve.getTangentAt(st, tTmp);
      var slen = Math.hypot(tTmp.x, tTmp.z) || 1;
      var snx = -tTmp.z / slen, snz = tTmp.x / slen;
      var sleeper = new T.Mesh(sleeperGeo, sleeperMat);
      sleeper.position.set(pTmp.x, 0, pTmp.z);
      sleeper.rotation.y = Math.atan2(-snz, snx);
      rig.add(sleeper);
    }

    // 四座站点灯标
    var STATION_T = [0.07, 0.355, 0.645, 0.93];
    var stations = STATION_T.map(function (t) {
      var g = new T.Group();
      var p = curve.getPointAt(t);
      g.position.set(p.x, 0, p.z);

      var ringMat = new T.MeshBasicMaterial({ color: PALETTE.mint, transparent: true, opacity: 0.5, side: T.DoubleSide });
      var ring = new T.Mesh(new T.TorusGeometry(0.3, 0.02, 8, 56), ringMat);
      ring.rotation.x = Math.PI / 2;
      ring.position.y = 0.03;
      g.add(ring);

      var poleMat = new T.MeshBasicMaterial({ color: PALETTE.mint, transparent: true, opacity: 0.35 });
      var pole = new T.Mesh(new T.CylinderGeometry(0.012, 0.012, 0.58, 8), poleMat);
      pole.position.y = 0.32;
      g.add(pole);

      var tip = new T.Group();
      tip.position.set(0, 0.64, 0);
      g.add(tip);

      var orbMat = new T.MeshBasicMaterial({ color: PALETTE.mint });
      var orb = new T.Mesh(new T.SphereGeometry(0.07, 16, 12), orbMat);
      tip.add(orb);

      var glowMint = makeGlowSprite('mint', MINT_STOPS, 1.0, 0.4);
      tip.add(glowMint);
      var glowAmber = makeGlowSprite('amber', AMBER_STOPS, 1.55, 0);
      tip.add(glowAmber);

      var pillarMat = new T.MeshBasicMaterial({ color: PALETTE.amber, transparent: true, opacity: 0.04, blending: T.AdditiveBlending, depthWrite: false, side: T.DoubleSide });
      var pillar = new T.Mesh(new T.CylinderGeometry(0.24, 0.03, 1.05, 20, 1, true), pillarMat);
      pillar.position.y = 0.55;
      tip.add(pillar);

      rig.add(g);
      return { t: t, group: g, ring: ring, ringMat: ringMat, poleMat: poleMat, orbMat: orbMat, glowMint: glowMint, glowAmber: glowAmber, pillarMat: pillarMat, tip: tip };
    });

    // 灯车（沿轨行进）
    var car = new T.Group();
    rig.add(car);
    car.add(new T.Mesh(new T.SphereGeometry(0.115, 20, 14), new T.MeshBasicMaterial({ color: PALETTE.amberHi })));
    car.add(makeGlowSprite('amber', AMBER_STOPS, 1.35, 0.95));
    var carRingWrap = new T.Group();
    carRingWrap.rotation.x = Math.PI / 2;
    car.add(carRingWrap);
    carRingWrap.add(makeRingMesh(0.2, 0.012, PALETTE.amber, 0.7));
    var trail = [];
    for (var tr = 1; tr <= 3; tr++) {
      var tsp = makeGlowSprite('amber', AMBER_STOPS, 0.92 - tr * 0.18, 0.34 / tr);
      rig.add(tsp);
      trail.push(tsp);
    }

    // 轨道上方的浮尘
    var dustPos = new Float32Array(110 * 3), dustCol = new Float32Array(110 * 3);
    for (var d = 0; d < 110; d++) {
      dustPos[d * 3] = (Math.random() * 2 - 1) * 9.6;
      dustPos[d * 3 + 1] = 0.3 + Math.random() * 2.2;
      dustPos[d * 3 + 2] = (Math.random() * 2 - 1) * 2.2;
      var dc = Math.random() < 0.18 ? C_AMBER : C_MINT;
      var dd = 0.3 + Math.random() * 0.7;
      dustCol[d * 3] = dc.r * dd; dustCol[d * 3 + 1] = dc.g * dd; dustCol[d * 3 + 2] = dc.b * dd;
    }
    var dustGeo = new T.BufferGeometry();
    dustGeo.setAttribute('position', new T.BufferAttribute(dustPos, 3));
    dustGeo.setAttribute('color', new T.BufferAttribute(dustCol, 3));
    var dust = new T.Points(dustGeo, new T.PointsMaterial({ size: 0.055, vertexColors: true, transparent: true, opacity: 0.5, blending: T.AdditiveBlending, depthWrite: false, sizeAttenuation: true }));
    rig.add(dust);

    // DOM 关联
    var stops = Array.prototype.slice.call(document.querySelectorAll('#flow .flow-stop'));
    var tags = Array.prototype.slice.call(document.querySelectorAll('#flowTags span'));
    var readEl = stage.querySelector('.flow-read');
    var titles = stops.map(function (el) { var h = el.querySelector('h3'); return h ? h.textContent.trim() : ''; });
    var flowSection = document.getElementById('flow') || stage.parentElement;

    var yaw = 0, scrollP = 0, lampT = STATION_T[0], hoverIdx = -1, pinIdx = -1, activeIdx = -1;
    var sizeW = 600, sizeH = 190;
    var worldV = new T.Vector3();
    var projX = STATION_T.map(function () { return 0; });

    var ptr = bindStagePointer(stage, {
      onDrag: function (dx) { yaw = clamp(yaw + dx * 0.005, -0.62, 0.62); },
      onTap: function () {
        // 直接点按导视轨上的某座站点：灯车开过去（再点一次取消固定）
        if (reduceMotion) return;
        var px = (ptr.x * 0.5 + 0.5) * sizeW;
        var best = -1, bd = 1e9;
        for (var j = 0; j < projX.length; j++) {
          var d = Math.abs(projX[j] - px);
          if (d < bd) { bd = d; best = j; }
        }
        if (best >= 0 && bd < Math.max(56, sizeW * 0.075)) pinIdx = pinIdx === best ? -1 : best;
      }
    });
    stage.addEventListener('dblclick', function () { yaw = 0; });

    stops.forEach(function (el, idx) {
      el.addEventListener('pointerenter', function () { hoverIdx = idx; });
      el.addEventListener('pointerleave', function () { if (hoverIdx === idx) hoverIdx = -1; });
      el.addEventListener('focus', function () { hoverIdx = idx; });
      el.addEventListener('blur', function () { if (hoverIdx === idx) hoverIdx = -1; });
      el.addEventListener('click', function () { pinIdx = pinIdx === idx ? -1 : idx; });
    });
    stage.addEventListener('keydown', function (e) {
      if (e.key === 'ArrowRight' || e.key === 'ArrowLeft') {
        e.preventDefault();
        var cur = pinIdx >= 0 ? pinIdx : (activeIdx >= 0 ? activeIdx : 0);
        pinIdx = (cur + (e.key === 'ArrowRight' ? 1 : 3)) % 4;
      }
    });

    function setActive(idx) {
      if (idx === activeIdx) return;
      activeIdx = idx;
      stops.forEach(function (el, j) {
        el.classList.toggle('is-active', j === idx);
        if (j === idx) el.setAttribute('data-active', 'true'); else el.removeAttribute('data-active');
      });
      tags.forEach(function (el, j) { el.classList.toggle('is-active', j === idx); });
      if (readEl) readEl.textContent = '第 ' + (idx + 1) + ' 站 · ' + (titles[idx] || '');
    }

    function update(dt, t) {
      // 滚动进度 → 灯车行进
      var rect = flowSection.getBoundingClientRect();
      var vh = window.innerHeight || 800;
      // 导视轨从视口下方进入（≈92% vh）到接近顶部（≈12% vh）走完四站
      var raw = clamp((vh * 0.92 - rect.top) / (vh * 0.8), 0, 1);
      scrollP = damp(scrollP, raw, 5, dt);

      var effIdx = hoverIdx >= 0 ? hoverIdx : pinIdx;
      var targetT = effIdx >= 0 ? STATION_T[effIdx] : lerp(STATION_T[0], STATION_T[3], scrollP);
      lampT = damp(lampT, targetT, 3.4, dt);

      var idx = effIdx >= 0 ? effIdx : clamp(Math.round(scrollP * 3), 0, 3);
      setActive(idx);

      // 视角：拖拽偏航 + 指针轻微视差
      rig.rotation.y = damp(rig.rotation.y, yaw + (ptr.dragging ? 0 : ptr.x * 0.16), 6, dt);
      rig.rotation.x = damp(rig.rotation.x, ptr.dragging ? 0 : ptr.y * 0.035, 4, dt);

      // 站点亮度随灯车靠近而点亮
      for (var j = 0; j < stations.length; j++) {
        var st = stations[j];
        var k = clamp(1 - Math.abs(lampT - st.t) / 0.085, 0, 1);
        k = k * k * (3 - 2 * k);
        st.ringMat.color.copy(C_MINT).lerp(C_AMBER, k);
        st.ringMat.opacity = 0.45 + 0.45 * k;
        st.ring.scale.setScalar(1 + 0.28 * k);
        st.poleMat.color.copy(C_MINT).lerp(C_AMBER, k);
        st.poleMat.opacity = 0.32 + 0.38 * k;
        st.orbMat.color.copy(C_MINT).lerp(C_AMBER, k);
        st.orbMat.opacity = 1;
        st.glowMint.material.opacity = 0.4 * (1 - k);
        st.glowAmber.material.opacity = 0.95 * k;
        st.glowAmber.scale.setScalar(1.4 + 0.35 * Math.sin(t * 3.2 + j) * k + 0.5 * k);
        st.pillarMat.opacity = 0.04 + 0.26 * k;
      }

      // 灯车位置与尾迹
      var ct = clamp(lampT, 0, 1);
      curve.getPointAt(ct, pTmp);
      car.position.set(pTmp.x, 0.16 + Math.sin(t * 3.1) * 0.02, pTmp.z);
      car.scale.setScalar(1 + 0.08 * Math.sin(t * 4.2));
      for (var q = 0; q < trail.length; q++) {
        curve.getPointAt(clamp(ct - (q + 1) * 0.013, 0, 1), pTmp);
        trail[q].position.set(pTmp.x, 0.16, pTmp.z);
      }

      dust.rotation.y = Math.sin(t * 0.18) * 0.04;

      // 站点编号标签跟随三维投影
      for (var g = 0; g < stations.length; g++) {
        var tag = tags[g];
        if (!tag) continue;
        stations[g].tip.getWorldPosition(worldV);
        worldV.project(camera);
        var sx = (worldV.x * 0.5 + 0.5) * sizeW;
        projX[g] = sx;
        // 编号牌挂在灯标下方（避开顶部 HUD 与底部提示）
        var sy = (-worldV.y * 0.5 + 0.5) * sizeH + sizeH * 0.135;
        tag.style.transform = 'translate3d(' + sx.toFixed(1) + 'px,' + sy.toFixed(1) + 'px,0) translate(-50%,-50%)';
        tag.style.opacity = worldV.z > 1 ? '0' : '';
      }
    }

    return {
      stage: stage, visible: false,
      update: update,
      render: function () { renderer.render(scene, camera); },
      resize: function (w, h) {
        sizeW = w; sizeH = h;
        renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 2));
        renderer.setSize(w, h, false);
        camera.aspect = w / Math.max(1, h);
        camera.updateProjectionMatrix();
      }
    };
  }

  /* ============================================================
     场景三 · 边界板块「守夜穹顶 · 边界」
     ============================================================ */
  function createDomeScene(stage) {
    var canvas = stage.querySelector('canvas');
    var renderer = new T.WebGLRenderer({ canvas: canvas, antialias: true, alpha: true, powerPreference: 'low-power' });
    renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 2));
    renderer.setClearColor(0x000000, 0);

    var scene = new T.Scene();
    var camera = new T.PerspectiveCamera(38, 1.85, 0.1, 60);
    camera.position.set(0, 0.5, 7.9);
    camera.lookAt(0, 0.08, 0);

    var rig = new T.Group();
    rig.position.set(0, -0.02, 0);
    scene.add(rig);

    // 穹顶
    var dome = buildDome({ radius: 1.78, ribs: 12, latitudes: [0.68, 1.08], thetaMax: 1.72, scallop: 0.14, ribOpacity: 0.32, latOpacity: 0.28, rimOpacity: 0.55, canopyOpacity: 0.08 });
    rig.add(dome);
    var domeMats = dome.userData.mats;
    var domeBase = { rib: domeMats.rib.opacity, lat: domeMats.lat.opacity, rim: domeMats.rim.opacity, canopy: domeMats.canopy.opacity };

    // 守夜灯
    var lamp = new T.Group();
    lamp.position.set(0, -0.15, 0);
    rig.add(lamp);
    var core = new T.Mesh(new T.SphereGeometry(0.29, 32, 24), new T.MeshBasicMaterial({ color: PALETTE.amberHi }));
    lamp.add(core);
    var shellMat = new T.MeshBasicMaterial({ color: PALETTE.amber, transparent: true, opacity: 0.18, blending: T.AdditiveBlending, depthWrite: false });
    var shell = new T.Mesh(new T.SphereGeometry(0.5, 24, 18), shellMat);
    lamp.add(shell);
    var glow = makeGlowSprite('amber', AMBER_STOPS, 2.7, 0.82);
    lamp.add(glow);
    var coneMat = new T.MeshBasicMaterial({ color: PALETTE.amber, transparent: true, opacity: 0.05, blending: T.AdditiveBlending, depthWrite: false, side: T.DoubleSide });
    var cone = new T.Mesh(new T.ConeGeometry(0.62, 1.7, 24, 1, true), coneMat);
    cone.position.y = -0.88;
    lamp.add(cone);

    // 护盾弧（两道，反向缓转）
    var arcWrapA = new T.Group(); arcWrapA.rotation.set(1.24, 0, -0.28); rig.add(arcWrapA);
    var arcMatA = new T.MeshBasicMaterial({ color: PALETTE.amber, transparent: true, opacity: 0.42, blending: T.AdditiveBlending, depthWrite: false, side: T.DoubleSide });
    var arcA = new T.Mesh(new T.TorusGeometry(2.28, 0.014, 6, 110, Math.PI * 1.44), arcMatA);
    arcWrapA.add(arcA);
    var arcWrapB = new T.Group(); arcWrapB.rotation.set(1.32, 0, 0.26); rig.add(arcWrapB);
    var arcMatB = new T.MeshBasicMaterial({ color: PALETTE.mint, transparent: true, opacity: 0.24, blending: T.AdditiveBlending, depthWrite: false, side: T.DoubleSide });
    var arcB = new T.Mesh(new T.TorusGeometry(2.55, 0.01, 6, 110, Math.PI * 1.16), arcMatB);
    arcWrapB.add(arcB);

    // 轨道微粒
    var orbitWrap = new T.Group(); orbitWrap.rotation.set(1.22, 0, -0.2); rig.add(orbitWrap);
    var orbitSpin = new T.Group(); orbitWrap.add(orbitSpin);
    var orbitPoints = makeOrbitPoints({ count: 96, rMin: 1.95, rMax: 2.9, amberRatio: 0.24, size: 0.06, opacity: 0.78, zJitter: 0.4 });
    orbitSpin.add(orbitPoints);

    // 星尘
    var dust = makeDustPoints({ count: 130, rMin: 3.6, rMax: 7.2, amberRatio: 0.14, size: 0.05, opacity: 0.45 });
    rig.add(dust);

    // 红色边界虚线环（悬停「我们不做的」时亮起）
    var ringPts = [];
    for (var ri = 0; ri <= 128; ri++) {
      var ra = (ri / 128) * Math.PI * 2;
      ringPts.push(new T.Vector3(Math.cos(ra) * 2.08, 0, Math.sin(ra) * 2.08));
    }
    var boundMat = new T.LineDashedMaterial({ color: PALETTE.redHi, dashSize: 0.16, gapSize: 0.11, transparent: true, opacity: 0, depthWrite: false });
    var boundLine = new T.Line(new T.BufferGeometry().setFromPoints(ringPts), boundMat);
    boundLine.computeLineDistances();
    boundLine.position.y = -0.72;
    rig.add(boundLine);

    var state = 'idle', doK = 0, dontK = 0;
    var baseSpin = 0.3, followY = 0, followX = 0, orbitA = 0;
    var stateEl = stage.querySelector('.dome-state');

    var ptr = bindStagePointer(stage, {
      onDrag: function (dx) { baseSpin += dx * 0.0085; }
    });

    function setState(next) {
      if (state === next) return;
      state = next;
      stage.setAttribute('data-state', state);
      if (stateEl) {
        stateEl.textContent = state === 'do' ? '我们做的 · 写进服务清单'
          : state === 'dont' ? '我们不做的 · 不承诺、不接单'
            : '灯在穹顶内 · 边界守护中';
      }
      if (reduceMotion) {
        doK = state === 'do' ? 1 : 0;
        dontK = state === 'dont' ? 1 : 0;
        update(0, 0);
        renderer.render(scene, camera);
      }
    }

    function bindCol(el, key) {
      if (!el) return;
      el.addEventListener('pointerenter', function () { setState(key); });
      el.addEventListener('pointerleave', function () { setState('idle'); });
      el.addEventListener('focusin', function () { setState(key); });
      el.addEventListener('focusout', function () { setState('idle'); });
    }
    bindCol(document.querySelector('#boundary .b-col.do'), 'do');
    bindCol(document.querySelector('#boundary .b-col.dont'), 'dont');

    function update(dt, t) {
      doK = damp(doK, state === 'do' ? 1 : 0, 5, dt);
      dontK = damp(dontK, state === 'dont' ? 1 : 0, 5, dt);

      if (!ptr.dragging) baseSpin += dt * 0.1;
      followY = damp(followY, (ptr.dragging || !ptr.inside) ? 0 : ptr.x * 0.38, 3.2, dt);
      followX = damp(followX, (ptr.dragging || !ptr.inside) ? 0 : ptr.y * 0.13, 3.2, dt);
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

      var breath = 0.5 + 0.5 * Math.sin(t * 2.3);
      core.scale.setScalar(1 + 0.05 * breath - 0.12 * dontK + 0.1 * doK);
      glow.scale.setScalar(2.65 + 0.35 * breath + 0.7 * doK - 0.7 * dontK);
      glow.material.opacity = 0.76 + 0.12 * breath - 0.46 * dontK + 0.1 * doK;
      shellMat.opacity = 0.14 + 0.06 * breath - 0.06 * dontK + 0.14 * doK;
      coneMat.opacity = 0.042 + 0.018 * breath - 0.02 * dontK + 0.07 * doK;

      orbitA += dt * (0.07 + 0.26 * doK);
      orbitSpin.rotation.z = orbitA;
      orbitPoints.material.opacity = 0.7 + 0.28 * doK - 0.35 * dontK;
      dust.rotation.y = t * 0.016;
    }

    return {
      stage: stage, visible: false,
      update: update,
      render: function () { renderer.render(scene, camera); },
      resize: function (w, h) {
        renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 2));
        renderer.setSize(w, h, false);
        camera.aspect = w / Math.max(1, h);
        camera.updateProjectionMatrix();
      }
    };
  }

  /* ============================================================
     注册 / 生命周期 / 单一渲染循环
     ============================================================ */
  var scenes = [];
  function register(scene) {
    scenes.push(scene);
    var w = scene.stage.clientWidth || 300, h = scene.stage.clientHeight || 180;
    scene.resize(w, h);

    if ('ResizeObserver' in window) {
      var ro = new ResizeObserver(function () {
        var ww = scene.stage.clientWidth, hh = scene.stage.clientHeight;
        if (ww > 0 && hh > 0) {
          scene.resize(ww, hh);
          if (reduceMotion || !scene.visible) { scene.update(0, 0); scene.render(); }
        }
      });
      ro.observe(scene.stage);
    } else {
      window.addEventListener('resize', function () {
        scene.resize(scene.stage.clientWidth, scene.stage.clientHeight);
        if (reduceMotion || !scene.visible) { scene.update(0, 0); scene.render(); }
      });
    }

    if ('IntersectionObserver' in window) {
      var io = new IntersectionObserver(function (entries) {
        entries.forEach(function (e) { scene.visible = e.isIntersecting; });
        syncLoop();
      }, { threshold: 0.01 });
      io.observe(scene.stage);
    } else {
      scene.visible = true;
    }

    scene.update(0, 0);
    scene.render();
    markReady(scene.stage);
  }

  var rafId = 0, running = false, lastTs = 0, clockT = 0;
  function tick(ts) {
    if (!running) return;
    var dt = (ts - lastTs) / 1000;
    lastTs = ts;
    if (!isFinite(dt) || dt < 0) dt = 0.016;
    dt = Math.min(dt, 0.05);
    clockT += dt;
    for (var i = 0; i < scenes.length; i++) {
      var sc = scenes[i];
      if (!sc.visible) continue;
      sc.update(dt, clockT);
      sc.render();
    }
    rafId = requestAnimationFrame(tick);
  }
  function syncLoop() {
    var need = !reduceMotion && !document.hidden && scenes.some(function (s) { return s.visible; });
    if (need && !running) {
      running = true;
      lastTs = performance.now();
      rafId = requestAnimationFrame(tick);
    } else if (!need && running) {
      running = false;
      cancelAnimationFrame(rafId);
    }
  }
  document.addEventListener('visibilitychange', syncLoop);

  var factories = { lamp: createLampScene, flow: createFlowScene, dome: createDomeScene };
  stages.forEach(function (stage) {
    var kind = stage.getAttribute('data-scene');
    var factory = factories[kind];
    if (!factory) { markFallback(stage); return; }
    try {
      var sc = factory(stage);
      if (!sc) { markFallback(stage); return; }
      register(sc);
    } catch (err) {
      if (window.console && console.warn) console.warn('[guardcare-3d] scene fallback:', kind, err);
      markFallback(stage);
    }
  });

  if (scenes.length) syncLoop();
})();
