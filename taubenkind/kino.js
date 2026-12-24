// Stadt-Zerstörer: Das Spiel hält kurz an, ein riesiges Taubenkind legt die Stadt in Trümmer.
// Ablauf in Sekunden
const AKT = { auf: .35, oben: 1.15, schrei: 1.45, sprung: 2.45, bonk: 2.95, weg: 3.75, neu: 4, ende: 5 };
const RIESE = 28, RIESE_Z = -75, MAX_BROCKEN = 260, MAX_STAUB = 170;
let kino = null, kinoWartet = false, riesenkind, brachland, brockenNetz, staubNetz, brocken = [], staub = [], dunkel = 0;
const glatt = t => { t = Math.max(0, Math.min(1, t)); return t * t * (3 - 2 * t); };
const federnd = t => { t = Math.max(0, Math.min(1, t)) - 1; return 1 + 2.4 * t * t * t + 1.4 * t * t; };
const phase = (a, b) => Math.max(0, Math.min(1, (kino.t - a) / (b - a)));

function kinoAufbau() {
  Bau.fein = true; riesenkind = baueKind({}, false); Bau.fein = false; riesenkind.wurzel.scale.setScalar(RIESE); riesenkind.wurzel.visible = false;
  riesenkind.wurzel.traverse(o => { o.castShadow = false; o.frustumCulled = false; }); szene.add(riesenkind.wurzel);
  // Leerer Boden, der sichtbar wird, wenn die Häuser weg sind
  brachland = new THREE.Mesh(bodenGeo(420, 260, 24, 40), biege(new THREE.MeshLambertMaterial({ color: '#c9a183' }))); brachland.position.set(0, -.12, -110); brachland.visible = false; szene.add(brachland);
  const viele = (g, n) => { const m = new THREE.InstancedMesh(g, biege(new THREE.MeshLambertMaterial({ color: '#ffffff' })), n); for (let i = 0; i < n; i++) m.setColorAt(i, WEISS); m.count = 0; m.frustumCulled = false; szene.add(m); return m; };
  brockenNetz = viele(new THREE.BoxGeometry(1, 1, 1), MAX_BROCKEN); staubNetz = viele(new THREE.IcosahedronGeometry(1, 1), MAX_STAUB);
  himmelsLicht.layers.enable(1); sonne.layers.enable(1);
  // Risse im Bildschirm
  let d = ''; for (let i = 0; i < 15; i++) { let w = i * .419 + rnd(-.12, .12), r = 3, l = `M${50 + Math.cos(w) * 2} ${50 + Math.sin(w) * 2}`; while (r < 75) { r += rnd(5, 14); w += rnd(-.13, .13); l += `L${(50 + Math.cos(w) * r).toFixed(1)} ${(50 + Math.sin(w) * r).toFixed(1)}`; } d += l; }
  for (const r of [7, 15, 27]) for (let i = 0; i < 9; i++) if (Math.random() < .75) { const w = i * .7 + rnd(0, .3); d += `M${(50 + Math.cos(w) * r).toFixed(1)} ${(50 + Math.sin(w) * r).toFixed(1)}L${(50 + Math.cos(w + .5) * r * 1.08).toFixed(1)} ${(50 + Math.sin(w + .5) * r * 1.08).toFixed(1)}`; }
  $('riss').innerHTML = `<svg viewBox="0 0 100 100" preserveAspectRatio="xMidYMid slice"><path d="${d}" fill="none" stroke="#0a2f6b" stroke-opacity=".55" stroke-width=".8"/><path d="${d}" fill="none" stroke="#fff" stroke-width=".36"/></svg>`;
}
const kaputtbar = f => f.netz.visible && /^(haus|req|bahn|tafel)/.test(f.netz.userData.art);
function ebene(n) { riesenkind.wurzel.traverse(o => o.layers.set(n)); }

function kinoStart() {
  kinoWartet = false; geschosse = []; spaeter = []; zeitlupe = 0; kombo = MAX_MULTI * 4 + 12;
  kino = { t: 0, teile: [], beute: Math.round(400000 * mal()), schrei: false, bonk: false, weg: false, neu: 0 };
  // Für jedes Haus merken, wo es stand und wann die Druckwelle ankommt
  welt.updateMatrixWorld(true);
  for (const f of Weg.fest) if (kaputtbar(f)) {
    const n = f.netz, ort = n.getWorldPosition(new THREE.Vector3()), seite = Math.sign(ort.x) || wahl([-1, 1]), art = n.userData.art, haus_ = art === 'haus';
    const v = new THREE.Vector3(seite * rnd(8, 26), rnd(16, 34), rnd(2, 20)).applyAxisAngle(_hoch, blickwinkel.phi);
    kino.teile.push({ n, haus: haus_, ort, pos: n.position.clone(), dreh: n.rotation.y, v, w: [rnd(-3, 3), rnd(-3, 3), rnd(-3, 3)], ab: AKT.schrei + ort.distanceTo(_p.set(0, 0, RIESE_Z)) / 135, da: AKT.neu + Math.min(.5, Math.abs(ort.z) / 260), zustand: 0 });
  }
  document.body.classList.add('kino'); $('beute').textContent = ''; rufe('Stadt-Zerstörer!'); Ton.kinoStart(); Ton.motor(0, 0, 100); ebene(0);
}
function kinoEnde(abbruch) {
  if (!kino) return; for (const h of kino.teile) { h.n.position.copy(h.pos); h.n.rotation.set(0, h.dreh, 0); h.n.scale.set(1, 1, 1); h.n.visible = true; }
  const beute = kino.beute; kino = null; brocken = []; staub = []; brockenNetz.count = staubNetz.count = 0; ringNetz.rotation.x = Math.PI / 2; riesenkind.wurzel.visible = brachland.visible = false; $('riss').style.opacity = 0; $('beute').textContent = ''; document.body.classList.remove('kino');
  if (abbruch) return;
  punkte += beute; schutz = 2.5; komboZeit = 5; p.vy = 0; gurrIn = .3; stoss = 1; tanke(1); federWolke(p.x, 2, -2, 60, true);
  for (const l of [-1, 0, 1]) for (let s = dist + 12; s < dist + 125; s += 4) vogel.push({ s, x: l * SPUR, y: .62, ph: rnd(0, 6), los: 0 });
}
function wirfBrocken(ort, farbe, n) {
  for (let i = 0; i < n && brocken.length < MAX_BROCKEN; i++) brocken.push({ x: ort.x + rnd(-3, 3), y: rnd(1, 12), z: ort.z + rnd(-4, 4), vx: rnd(-14, 14) + Math.sign(ort.x) * 5, vy: rnd(8, 30), vz: rnd(4, 34), r: rnd(0, 6), s: rnd(.35, 1.7), f: farbe });
  if (ort.z < -20) for (let i = 0; i < 3 && staub.length < MAX_STAUB; i++) staub.push({ x: ort.x + rnd(-3, 3), y: rnd(.2, 7), z: ort.z + rnd(-5, 5), t: -rnd(0, .2), s: rnd(.9, 2.6) });
}
const SCHUTT = ['#f2b950', '#ef8f74', '#8fc7b5', '#f6e2bd', '#d9747f', '#7fb2d6', '#b5533c', '#fff5e2'].map(f => new THREE.Color(f)), STAUB = new THREE.Color('#ecd3b8');

function kinoSchritt(dt) {
  const k = kino; k.t += dt; const t = k.t;
  // Das eigene Kind schwebt solange in der Luft
  p.y = ziehe(p.y, 1.1 + Math.sin(t * 5) * .1, 6, dt); p.vy = 0; p.rutsch = 0; p.x = ziehe(p.x, p.spur * SPUR, 15, dt); p.dx = 0; besteKombo = MAX_MULTI;
  if (t > AKT.auf && t < AKT.oben) { wackeln = Math.max(wackeln, .16); if (Math.random() < .4) staub.length < MAX_STAUB && staub.push({ x: rnd(-22, 22), y: rnd(0, 4), z: RIESE_Z + 8, t: 0, s: rnd(1.5, 4) }); }
  if (!k.schrei && t >= AKT.schrei) {
    k.schrei = true; rufe('GURRRRRR!'); Ton.kinoSchrei(); wackeln = 1; stoss = 1; navigator.vibrate && navigator.vibrate([200, 60, 300]);
    for (const v of vogel) if (!v.los) { const q = rel(v.s, v.x); if (q.z < 6 && q.z > -95) { v.los = .001; v.x = q.x; v.z = q.z; v.dir = wahl([-1, 1]); tauben++; } }
  }
  if (k.schrei && t < AKT.bonk) wackeln = Math.max(wackeln, .3);
  // Leute fliegen mit
  const front = (t - AKT.schrei) * 135;
  for (let i = hindernisse.length - 1; i >= 0; i--) {
    const o = hindernisse[i]; if (o.weg) { o.t += dt; if (o.t > 1.3) { weg(o); hindernisse.splice(i, 1); } continue; }
    const q = rel(dist + abstand(o), o.x); if (k.schrei && Math.hypot(q.x, q.z - RIESE_Z) < front) { o.weg = true; o.t = 0; o.px = q.x; o.pz = q.z; o.phi = q.phi; o.fx = rnd(-14, 14); o.vy = rnd(12, 22); o.vz = rnd(5, 25); o.dx = rnd(-9, 9); o.dy = rnd(-9, 9); o.dz = rnd(-9, 9); metzel++; federWolke(q.x, 1, q.z, 4, true); }
  }
  for (let i = vogel.length - 1; i >= 0; i--) { const v = vogel[i]; if (v.los) { v.los += dt; if (v.los > .55) vogel.splice(i, 1); } }
  for (const h of k.teile) {
    if (h.zustand === 0 && t >= h.ab) { h.zustand = 1; brachland.visible = true; wirfBrocken(h.ort, wahl(SCHUTT), h.haus ? 5 : 1); if (h.haus) Ton.einsturz(); }
    if (h.zustand === 1) {
      const u = t - h.ab, n = h.n; n.position.copy(h.pos).addScaledVector(h.v, u); n.position.y = h.pos.y + h.v.y * u - 13 * u * u; n.rotation.set(h.w[0] * u, h.dreh + h.w[1] * u, h.w[2] * u); n.scale.setScalar(Math.max(.001, 1 - Math.max(0, u - .55) * 1.6)); if (u > 1.17) { n.visible = false; h.zustand = 2; }
    }
    if (h.zustand >= 1 && t >= h.da) {        // die neue Stadt ploppt hoch
      if (h.zustand < 3) { h.zustand = 3; h.n.visible = true; h.n.position.copy(h.pos); h.n.rotation.set(0, h.dreh, 0); if (h.haus) hausWechsel(h.n, (Math.random() * hausTypen.length) | 0); if (k.neu++ % 5 === 0) Ton.plopp(k.neu); }
      const u = Math.min(1, (t - h.da) / .42), e = Math.max(.001, federnd(u)); h.n.scale.set(.6 + .4 * Math.min(1, u * 1.6), e, .6 + .4 * Math.min(1, u * 1.6));
    }
  }
  if (!k.bonk && t >= AKT.bonk) {
    k.bonk = true; Ton.kinoBonk(); wackeln = .7; $('riss').animate([{ opacity: 0, transform: 'scale(.7)' }, { opacity: 1, transform: 'scale(1)' }], { duration: 90 }); $('riss').style.opacity = 1;
    $('hell').animate([{ opacity: .85 }, { opacity: 0 }], { duration: 420, easing: 'ease-out' });
  }
  if (!k.weg && t >= AKT.weg) { k.weg = true; Ton.kinoWeg(); $('riss').animate([{ opacity: 1 }, { opacity: 0 }], { duration: 380 }); $('riss').style.opacity = 0; }
  if (t > AKT.schrei) { const q = glatt(phase(AKT.schrei, AKT.weg)); $('beute').textContent = '+' + Math.floor(k.beute * q).toLocaleString('de-DE'); if (!k.fertig && q >= 1) { k.fertig = true; hops($('beute'), 1.35); } }
  if (t >= AKT.ende) { kinoEnde(); rufe('Stadt zerstört!'); }
}

const _steh = new THREE.Vector3(), _nah = new THREE.Vector3(), _oben = new THREE.Vector3(), _vorn = new THREE.Vector3(), _q0 = new THREE.Quaternion(), _q1 = new THREE.Quaternion();
function kinoBild(dt) {      // nach dem Setzen der Kamera aufrufen
  if (kino) spiesse.visible = false;
  dunkel = ziehe(dunkel, kino && kino.t < AKT.weg ? 1 : 0, 6, dt); if (!kino) return;
  const k = kino, t = k.t, R = riesenkind, W = R.wurzel;
  W.visible = t > AKT.auf && t < AKT.weg + .75;
  const auf = federnd(phase(AKT.auf, AKT.oben)), hin = glatt(phase(AKT.sprung, AKT.bonk)), fort = phase(AKT.weg, AKT.weg + .7) ** 2;
  _steh.set(0, -50 * (1 - auf), RIESE_Z);
  const tan = Math.tan(kamera.fov * Math.PI / 360), D = Math.max(.45 * RIESE / tan, .37 * RIESE / (tan * kamera.aspect));
  _oben.set(0, 1, 0).applyQuaternion(kamera.quaternion); _vorn.set(0, 0, -1).applyQuaternion(kamera.quaternion);
  _nah.copy(kamera.position).addScaledVector(_vorn, D).addScaledVector(_oben, -1.17 * RIESE + fort * 75);
  W.position.lerpVectors(_steh, _nah, hin); W.position.y += Math.sin(hin * Math.PI) * 16; W.quaternion.slerpQuaternions ? W.quaternion.slerpQuaternions(_q0, kamera.quaternion, hin) : W.quaternion.copy(_q0).slerp(kamera.quaternion, hin);
  if (t >= AKT.sprung) ebene(1);
  // Haltung
  const holt = glatt(phase(AKT.oben, AKT.schrei)), bruellt = t > AKT.schrei && t < AKT.sprung ? 1 : 0, klebt = t > AKT.bonk && t < AKT.weg, quetsch = klebt ? Math.exp(-(t - AKT.bonk) * 7) : 0, flatter = Math.sin(t * 26) * .5;
  const arme = t < AKT.oben ? .5 : t < AKT.schrei ? .5 + holt * .9 : t < AKT.sprung ? 1.5 + flatter * .5 : 1.7 + flatter;
  R.armL.rotation.set(.1, 0, -arme); R.armR.rotation.set(.1, 0, arme); R.beinL.rotation.x = hin * -.5; R.beinR.rotation.x = hin * .4;
  const zitter = bruellt * Math.sin(t * 60) * .03; R.koerper.scale.set(1 - holt * .06 * (1 - bruellt), 1 + holt * .08 * (1 - bruellt), 1); R.koerper.rotation.x = bruellt * .18 - holt * (1 - bruellt) * (1 - hin) * .14;
  R.kopf.rotation.set(-bruellt * .1, 0, klebt ? Math.sin((t - AKT.bonk) * 5) * .16 : 0); R.kopf.scale.set(1 + quetsch * .22 + zitter, 1 - quetsch * .12, 1 - quetsch * .25);
  const m = bruellt ? 1 : klebt ? .55 + Math.sin(t * 22) * .25 : hin > 0 && t < AKT.bonk ? .7 : .1; R.mund.scale.set(1 + m * .9, .35 + m * 2.3, 1);
  ringNetz.visible = t > AKT.schrei && t < AKT.schrei + .95; if (ringNetz.visible) { const r = (t - AKT.schrei) * 135; ringNetz.rotation.x = 0; ringNetz.position.set(0, 1 * RIESE - 6, RIESE_Z + 9); ringNetz.scale.setScalar(Math.max(.1, r)); ringNetz.material.opacity = .85 * (1 - r / 130); }
  let n = 0;
  for (const b of brocken) { b.vy -= 30 * dt; b.x += b.vx * dt; b.y += b.vy * dt; b.z += b.vz * dt; b.r += dt * 6; if (b.y < .2) { b.y = .2; b.vy *= -.35; b.vx *= .6; b.vz *= .6; } const s = b.s * (1 - phase(AKT.weg - .3, AKT.neu + .2)); if (s <= .01) continue; _m.compose(_p.set(b.x, b.y, b.z), _q.setFromEuler(_e.set(b.r, b.r * .6, b.r * 1.2)), _s.set(s, s * .7, s * 1.2)); brockenNetz.setMatrixAt(n, _m); brockenNetz.setColorAt(n++, b.f); }
  brockenNetz.count = n; brockenNetz.instanceMatrix.needsUpdate = brockenNetz.instanceColor.needsUpdate = true; n = 0;
  for (let i = staub.length - 1; i >= 0; i--) { const b = staub[i]; b.t += dt; if (b.t > 1.3) { staub.splice(i, 1); continue; } if (b.t < 0) continue; const u = b.t / 1.3, s = b.s * Math.sin(Math.min(1, u * 1.1) * Math.PI * .95) * 1.1; _m.compose(_p.set(b.x, b.y + u * 5, b.z), _q.setFromEuler(_e.set(u, b.x, u)), _s.setScalar(Math.max(.01, s))); staubNetz.setMatrixAt(n, _m); staubNetz.setColorAt(n++, STAUB); }
  staubNetz.count = n; staubNetz.instanceMatrix.needsUpdate = staubNetz.instanceColor.needsUpdate = true;
}
// Ab dem Sprung wird das Riesenkind über alles andere gezeichnet, also wirklich vor dem Bild
function kinoVordergrund() {
  if (!kino || kino.t < AKT.sprung || !riesenkind.wurzel.visible) return;
  const h = szene.background; szene.background = null; maler.autoClear = false; maler.shadowMap.autoUpdate = false; kamera.layers.set(1); maler.clearDepth(); maler.render(szene, kamera);
  kamera.layers.set(0); maler.autoClear = true; maler.shadowMap.autoUpdate = true; szene.background = h;
}
function goldenesEi() {
  const b = new Bau(); b.kug(.42, '#ffc21f', 0, 0, 0, 1, 1.3, 1).kug(.12, '#fff3b8', -.17, .28, .3, 1, 1.4, .5); b.kup(.4, '#8d9bb8', 0, .24, 0).zyl(.01, .07, .2, '#ff8a2b', 0, .42, .42, 1.6); for (const s of [-1, 1]) b.kug(.07, '#ff5a1f', s * .18, .48, .28).kug(.035, '#111', s * .19, .49, .335); return b.netz();
}
