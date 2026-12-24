// Zerstörungskino: Das Spiel hält kurz an und eine von sechs Szenen legt die Stadt in Trümmer.
// Dieses Blatt enthält den Ablauf, der für alle gleich ist: Druckwellen, Feuer, Schutt, Kamera,
// Wiederaufbau. Die einzelnen Szenen stehen in szenen.js.
// Alle Orte sind aus Sicht des Kindes: x rechts, y hoch, die Straße läuft nach -z.
const MAX_BROCKEN = 320, MAX_STAUB = 190, MAX_FEUER = 320, MAX_STRAHL = 70;
let kino = null, kinoWartet = false, kinoBeutel = [], brachland, dunkel = 0;
let brockenNetz, staubNetz, feuerNetz, strahlNetz, kinoRinge = [];
let brocken = [], staub = [], feuer = [], strahlen = [], ringe = [];
const glatt = t => { t = Math.max(0, Math.min(1, t)); return t * t * (3 - 2 * t); };
const federnd = t => { t = Math.max(0, Math.min(1, t)) - 1; return 1 + 2.4 * t * t * t + 1.4 * t * t; };
const zwischen = (t, a, b) => Math.max(0, Math.min(1, (t - a) / (b - a)));
const FF = f => new THREE.Color(f);
const SCHUTT = ['#f2b950', '#ef8f74', '#8fc7b5', '#f6e2bd', '#d9747f', '#7fb2d6', '#b5533c', '#fff5e2'].map(FF), STAUB = FF('#ecd3b8'), RAUCH = FF('#5b5566');
const GLUT = ['#fff6c9', '#ffd23f', '#ff8a1f', '#e8401c', '#6b4a52', '#4a4552'].map(FF);

function kinoAufbau() {
  // Leerer Boden, der sichtbar wird, wenn die Häuser weg sind
  brachland = new THREE.Mesh(bodenGeo(420, 260, 24, 40), biege(new THREE.MeshLambertMaterial({ color: '#c9a183' }))); brachland.position.set(0, -.12, -110); brachland.visible = false; szene.add(brachland);
  const viele = (g, n, Stoff = THREE.MeshLambertMaterial) => { const m = new THREE.InstancedMesh(g, biege(new Stoff({ color: '#ffffff' })), n); for (let i = 0; i < n; i++) m.setColorAt(i, WEISS); m.count = 0; m.frustumCulled = false; szene.add(m); return m; };
  brockenNetz = viele(new THREE.BoxGeometry(1, 1, 1), MAX_BROCKEN); staubNetz = viele(new THREE.IcosahedronGeometry(1, 1), MAX_STAUB);
  feuerNetz = viele(new THREE.IcosahedronGeometry(1, 2), MAX_FEUER, THREE.MeshBasicMaterial); strahlNetz = viele(new THREE.BoxGeometry(1, 1, 1), MAX_STRAHL, THREE.MeshBasicMaterial);
  // Feuerbälle bekommen drei harte Farbstufen: heller Kern, Glut, dunkler Rand
  const alt = feuerNetz.material.onBeforeCompile; feuerNetz.material.onBeforeCompile = s => {
    alt(s); s.vertexShader = 'varying vec3 vBall;\n' + s.vertexShader.replace('#include <project_vertex>', 'vBall = normalize(position);\n#include <project_vertex>');
    s.fragmentShader = 'varying vec3 vBall;\n' + s.fragmentShader.replace('#include <color_fragment>', `#include <color_fragment>
      float k = dot(normalize(vBall), normalize(vec3(.32, .5, .8)));
      diffuseColor.rgb = k > .74 ? mix(diffuseColor.rgb, vec3(1., .97, .8), .55) : k > .1 ? diffuseColor.rgb : diffuseColor.rgb * vec3(.74, .56, .6);`);
  }; feuerNetz.material.customProgramCacheKey = () => 'feuer';
  for (let i = 0; i < 4; i++) { const r = new THREE.Mesh(new THREE.TorusGeometry(1, .03, 6, 72), biege(new THREE.MeshBasicMaterial({ color: '#ffffff', transparent: true, fog: false, depthWrite: false }))); r.visible = false; r.frustumCulled = false; szene.add(r); kinoRinge.push(r); }
  himmelsLicht.layers.enable(1); sonne.layers.enable(1);
  // Risse im Bildschirm
  let d = ''; for (let i = 0; i < 15; i++) { let w = i * .419 + rnd(-.12, .12), r = 3, l = `M${50 + Math.cos(w) * 2} ${50 + Math.sin(w) * 2}`; while (r < 75) { r += rnd(5, 14); w += rnd(-.13, .13); l += `L${(50 + Math.cos(w) * r).toFixed(1)} ${(50 + Math.sin(w) * r).toFixed(1)}`; } d += l; }
  for (const r of [7, 15, 27]) for (let i = 0; i < 9; i++) if (Math.random() < .75) { const w = i * .7 + rnd(0, .3); d += `M${(50 + Math.cos(w) * r).toFixed(1)} ${(50 + Math.sin(w) * r).toFixed(1)}L${(50 + Math.cos(w + .5) * r * 1.08).toFixed(1)} ${(50 + Math.sin(w + .5) * r * 1.08).toFixed(1)}`; }
  $('riss').innerHTML = `<svg viewBox="0 0 100 100" preserveAspectRatio="xMidYMid slice"><path d="${d}" fill="none" stroke="#0a2f6b" stroke-opacity=".55" stroke-width=".8"/><path d="${d}" fill="none" stroke="#fff" stroke-width=".36"/></svg>`;
  for (const s of Object.values(SZENEN)) s.bau();
}
const kaputtbar = f => f.netz.visible && /^(haus|req|bahn|tafel)/.test(f.netz.userData.art);

// ---------- Anfang und Ende ----------
function kinoStart(art) {
  if (!art) { if (!kinoBeutel.length) { kinoBeutel = mische(Object.keys(SZENEN)); if (kinoBeutel[kinoBeutel.length - 1] === kinoLetzte) kinoBeutel.unshift(kinoBeutel.pop()); } art = kinoBeutel.pop(); }
  kinoLetzte = art; kinoWartet = false; geschosse = []; spaeter = []; zeitlupe = 0; kombo = MAX_MULTI * 4 + 12; besteKombo = MAX_MULTI;
  const s = SZENEN[art];
  kino = { art, s, t: 0, akt: s.akt, teile: [], war: {}, neu: 0, beute: Math.round(400000 * mal()), kp: new THREE.Vector3(0, 3.4, 7), kl: new THREE.Vector3(0, 6, -30) };
  welt.updateMatrixWorld(true);
  for (const f of Weg.fest) if (kaputtbar(f)) {
    const n = f.netz, ort = n.getWorldPosition(new THREE.Vector3());
    kino.teile.push({ n, haus: n.userData.art === 'haus', ort, pos: n.position.clone(), dreh: n.rotation.y, v: new THREE.Vector3(), w: [rnd(-3, 3), rnd(-3, 3), rnd(-3, 3)], ab: Infinity, wie: 'flug', da: s.akt.neu + Math.min(.5, Math.abs(ort.z) / 260), zustand: 0 });
  }
  for (const o of hindernisse) o.kinoAb = Infinity;
  brachland.visible = true; DUESTER.set(s.himmel); document.body.classList.add('kino'); $('beute').textContent = ''; rufe(s.name + '!'); Ton.motor(0, 0, 100); s.start(kino);
}
let kinoLetzte = '';
function kinoEnde(abbruch) {
  if (!kino) return; for (const h of kino.teile) { h.n.position.copy(h.pos); h.n.rotation.set(0, h.dreh, 0); h.n.scale.set(1, 1, 1); h.n.visible = true; }
  const { beute, s } = kino; s.ende(); kino = null; brocken = []; staub = []; feuer = []; strahlen = []; ringe = [];
  for (const n of [brockenNetz, staubNetz, feuerNetz, strahlNetz]) n.count = 0; for (const r of kinoRinge) r.visible = false;
  brachland.visible = false; for (const i of ['riss', 'reifen']) { $(i).getAnimations().forEach(a => a.cancel()); $(i).style.opacity = 0; } $('beute').textContent = ''; document.body.classList.remove('kino');
  if (abbruch) return;
  punkte += beute; schutz = 2.5; komboZeit = 5; p.vy = 0; gurrIn = .3; stoss = 1; tanke(.5); federWolke(p.x, 2, -2, 60, true);
  stadtBei = dist + grundTempo(dist) * rnd(9, 13);        // kurz spielen, dann kommt das nächste Ei
  for (const l of [-1, 0, 1]) for (let s = dist + 12; s < dist + 125; s += 4) vogel.push({ s, x: l * SPUR, y: .62, ph: rnd(0, 6), los: 0 });
  rufe('Stadt zerstört!');
}

// ---------- Werkzeuge für die Szenen ----------
const einmal = (name, zeit, tu) => { if (!kino.war[name] && kino.t >= zeit) { kino.war[name] = true; tu(); } };
const rnd3 = (r) => rnd(-r, r);
// Druckwelle: wirft alles um, sobald sie ankommt
function druck(x, z, tempo_, kraft_ = 1) {
  for (const h of kino.teile) if (h.zustand === 0) { const ab = kino.t + Math.hypot(h.ort.x - x, h.ort.z - z) / tempo_; if (ab < h.ab) { h.ab = ab; h.wie = 'flug'; wurf(h, x, z, kraft_); } }
  for (const o of hindernisse) if (!o.weg) { const q = rel(dist + abstand(o), o.x); o.kinoAb = Math.min(o.kinoAb ?? Infinity, kino.t + Math.hypot(q.x - x, q.z - z) / tempo_); }
}
function wurf(h, x, z, kraft_ = 1) {
  const dx = h.ort.x - x, dz = h.ort.z - z, l = Math.hypot(dx, dz) || 1, s = Math.sign(h.ort.x) || 1;
  h.v.set((dx / l * 14 + s * rnd(4, 14)) * kraft_, rnd(16, 34) * kraft_, (dz / l * 14 + rnd(-2, 8)) * kraft_).applyAxisAngle(_hoch, blickwinkel.phi);
}
function schuttRegen(ort, farbe, n) {
  for (let i = 0; i < n && brocken.length < MAX_BROCKEN; i++) brocken.push({ x: ort.x + rnd3(3), y: rnd(1, 12), z: ort.z + rnd3(4), vx: rnd3(14) + Math.sign(ort.x) * 5, vy: rnd(8, 30), vz: rnd(-6, 30), r: rnd(0, 6), s: rnd(.35, 1.7), f: farbe });
  if (ort.z < -20) wolke(ort.x, 3, ort.z, 3, 4, STAUB, rnd(.9, 2.6));
}
function wolke(x, y, z, n, weit, f = STAUB, s = 2, hoch = 5) { for (let i = 0; i < n && staub.length < MAX_STAUB; i++) staub.push({ x: x + rnd3(weit), y: Math.max(.2, y + rnd3(weit * .6)), z: z + rnd3(weit), t: -rnd(0, .15), s: s * rnd(.6, 1.3), f, hoch }); }
// Comic-Explosion: heller Kern, der zu Glut und dann zu Rauch wird
function explosion(x, y, z, g = 1, n = 12) {
  n = Math.round(n * 1.7);
  for (let i = 0; i < n && feuer.length < MAX_FEUER; i++) { const w = rnd(0, 6.28), h = rnd(-.2, 1), r = g * rnd(.2, 1.15); feuer.push({ x: x + Math.cos(w) * r, y: Math.max(.3, y + h * r), z: z + Math.sin(w) * r, vx: Math.cos(w) * g * rnd(1, 3.4), vy: (h * 2.6 + 1) * g, vz: Math.sin(w) * g * rnd(1, 3.4), t: -rnd(0, .07), d: rnd(.45, .85) * (.8 + g * .05), s: g * rnd(.28, .68) }); }
  for (let i = 0; i < Math.min(14, 3 + g * 1.5) && brocken.length < MAX_BROCKEN; i++) brocken.push({ x, y: y + 1, z, vx: rnd3(9 + g * 3), vy: rnd(8, 14 + g * 3), vz: rnd3(9 + g * 3), r: rnd(0, 6), s: rnd(.15, .3 + g * .07), f: Math.random() < .5 ? GLUT[2] : RAUCH });
}
function flamme(x, y, z, s) { if (feuer.length < MAX_FEUER) feuer.push({ x: x + rnd3(s * .3), y: y + rnd3(s * .3), z: z + rnd3(s * .3), vx: rnd3(1), vy: rnd(0, 2), vz: rnd3(1), t: 0, d: rnd(.3, .6), s }); }
function strahl(a, b, dicke, f, dauer = .07) { if (strahlen.length < MAX_STRAHL) strahlen.push({ a: a.clone(), b: b.clone(), w: dicke, f, t: 0, d: dauer }); }
function schockring(x, y, z, tempo_, weit, stehend = false, farbe = '#ffffff') { ringe.push({ x, y, z, v: tempo_, weit, r: .1, stehend, farbe }); if (ringe.length > 4) ringe.shift(); }
function blitzHell(staerke = .8, dauer = 380, farbe = '#fff') { if (ruhig) staerke *= .25; $('hell').style.background = farbe; $('hell').animate([{ opacity: staerke }, { opacity: 0 }], { duration: dauer, easing: 'ease-out' }); }
function beben(n) { wackeln = Math.max(wackeln, n); }

// ---------- Ein Rechenschritt ----------
function kinoSchritt(dt) {
  const k = kino; k.t += dt; const t = k.t, A = k.akt;
  p.y = ziehe(p.y, 1.1 + Math.sin(t * 5) * .1, 6, dt); p.vy = 0; p.rutsch = 0; p.x = ziehe(p.x, p.spur * SPUR, 15, dt); p.dx = 0;      // das Kind schwebt solange
  einmal('tauben', A.schlag, () => { for (const v of vogel) if (!v.los) { const q = rel(v.s, v.x); if (q.z < 6 && q.z > -95) { v.los = .001; v.x = q.x; v.z = q.z; v.dir = wahl([-1, 1]); tauben++; } } });
  k.s.schritt(k, t, dt);
  for (let i = hindernisse.length - 1; i >= 0; i--) {
    const o = hindernisse[i]; if (o.weg) { o.t += dt; if (o.t > 1.3) { weg(o); hindernisse.splice(i, 1); } continue; }
    if (t >= o.kinoAb) { const q = rel(dist + abstand(o), o.x); Object.assign(o, { weg: true, t: 0, px: q.x, pz: q.z, phi: q.phi, fx: rnd3(14), vy: rnd(12, 22), vz: rnd(5, 25), dx: rnd3(9), dy: rnd3(9), dz: rnd3(9) }); metzel++; federWolke(q.x, 1, q.z, 4, true); }
  }
  for (let i = vogel.length - 1; i >= 0; i--) { const v = vogel[i]; if (v.los) { v.los += dt; if (v.los > .55) vogel.splice(i, 1); } }
  for (const h of k.teile) teilSchritt(h, k, t);
  if (t > A.schlag) { const q = glatt(zwischen(t, A.schlag, A.neu - .25)); $('beute').textContent = '+' + Math.floor(k.beute * q).toLocaleString('de-DE'); if (q >= 1) einmal('fertig', 0, () => hops($('beute'), 1.35)); }
  if (t >= A.neu + 1) kinoEnde();
}
function teilSchritt(h, k, t) {
  const n = h.n;
  if (h.zustand === 0 && t >= h.ab) { h.zustand = 1; if (h.wie !== 'sog') { schuttRegen(h.ort, wahl(SCHUTT), h.haus ? 5 : 1); if (h.haus) Ton.einsturz(); } }
  if (h.zustand === 1) {
    const u = t - h.ab;
    if (h.wie === 'platt') {            // zu Pfannkuchen gewalzt
      const q = Math.min(1, u / .13), w = Math.exp(-u * 9) * Math.sin(u * 45) * .12; n.scale.set(1 + q * .22, Math.max(.03, 1 - q * .96 + w), 1 + q * .15);
    } else if (h.wie === 'sog') {       // ins UFO gesaugt
      const q = Math.min(1, u / 1.05), e = q * q * (2.2 - 1.2 * q), dreh = q * 5; _a.copy(h.ort).lerp(k.sog, e); const r = (1 - q) * Math.min(1, q * 4) * 5; _a.x += Math.cos(dreh * 2) * r; _a.y += Math.sin(q * 9) * (1 - q) * 1.5;
      n.position.copy(welt.worldToLocal(_a)); n.rotation.set(Math.sin(u * 5) * .5 * q, h.dreh + dreh * .8, h.w[2] * q); n.scale.setScalar(Math.max(.001, 1 - q * .93)); if (q >= 1) { n.visible = false; h.zustand = 2; k.satt = .16; }
    } else {
      n.position.copy(h.pos).addScaledVector(h.v, u); n.position.y = h.pos.y + h.v.y * u - 13 * u * u; n.rotation.set(h.w[0] * u, h.dreh + h.w[1] * u, h.w[2] * u); n.scale.setScalar(Math.max(.001, 1 - Math.max(0, u - .55) * 1.6)); if (u > 1.17) { n.visible = false; h.zustand = 2; }
    }
  }
  if (h.zustand >= 1 && t >= h.da) {        // die neue Stadt ploppt hoch
    if (h.zustand < 3) { h.zustand = 3; n.visible = true; n.position.copy(h.pos); n.rotation.set(0, h.dreh, 0); if (h.haus) hausWechsel(n, (Math.random() * hausTypen.length) | 0); if (k.neu++ % 5 === 0) Ton.plopp(k.neu); }
    const u = Math.min(1, (t - h.da) / .42), b = .6 + .4 * Math.min(1, u * 1.6); n.scale.set(b, Math.max(.001, federnd(u)), b);
  }
}

// ---------- Bild ----------
// Vor kamera.lookAt: Szene stellt ihre Figuren auf und wünscht sich Kameraort (kp) und Blickziel (kl)
function kinoKamera(dt) {
  const k = kino, t = k.t; if (k.s.vor) k.s.vor(k, t, dt); if (k.s.eigeneKamera === false) return;
  const g = glatt(t / .5) * (1 - glatt((t - k.akt.neu - .45) / .5)); kamera.position.lerp(k.kp, g); _l.lerp(k.kl, g);
  if (wackeln > 0 && !ruhig) { const w = wackeln * .55 * g; kamera.position.x += rnd3(w); kamera.position.y += rnd3(w); }
}
function kinoBild(dt) {
  if (kino) spiesse.visible = false;
  dunkel = ziehe(dunkel, kino && kino.t < kino.akt.neu - .25 ? 1 : 0, 6, dt); if (!kino) return;
  const t = kino.t; if (kino.s.nach) kino.s.nach(kino, t, dt);
  let n = 0; const weg_ = zwischen(t, kino.akt.neu - .5, kino.akt.neu + .2);
  for (const b of brocken) { b.vy -= 30 * dt; b.x += b.vx * dt; b.y += b.vy * dt; b.z += b.vz * dt; b.r += dt * 6; if (b.y < .2) { b.y = .2; b.vy *= -.35; b.vx *= .6; b.vz *= .6; } const s = b.s * (1 - weg_); if (s <= .01) continue; _m.compose(_p.set(b.x, b.y, b.z), _q.setFromEuler(_e.set(b.r, b.r * .6, b.r * 1.2)), _s.set(s, s * .7, s * 1.2)); brockenNetz.setMatrixAt(n, _m); brockenNetz.setColorAt(n++, b.f); }
  fertig(brockenNetz, n); n = 0;
  for (let i = staub.length - 1; i >= 0; i--) { const b = staub[i]; b.t += dt; if (b.t > 1.3) { staub.splice(i, 1); continue; } if (b.t < 0) continue; const u = b.t / 1.3, s = b.s * Math.sin(Math.min(1, u * 1.1) * Math.PI * .95) * 1.1; _m.compose(_p.set(b.x, b.y + u * b.hoch, b.z), _q.setFromEuler(_e.set(u, b.x, u)), _s.setScalar(Math.max(.01, s))); staubNetz.setMatrixAt(n, _m); staubNetz.setColorAt(n++, b.f); }
  fertig(staubNetz, n); n = 0;
  for (let i = feuer.length - 1; i >= 0; i--) {
    const b = feuer[i]; b.t += dt; if (b.t > b.d) { feuer.splice(i, 1); continue; } if (b.t < 0) continue; const u = b.t / b.d, br = Math.exp(-dt * 3.2); b.vx *= br; b.vy *= br; b.vz *= br; b.x += b.vx * dt * 2; b.y += b.vy * dt * 2; b.z += b.vz * dt * 2;
    const s = b.s * (u < .22 ? .35 + u / .22 * .75 : 1.1 * (1 - ((u - .22) / .78) ** 2)), c = u * 4.99, j = c | 0; _h.copy(GLUT[j]).lerp(GLUT[Math.min(5, j + 1)], c - j); _m.compose(_p.set(b.x, b.y, b.z), _q.set(0, 0, 0, 1), _s.setScalar(Math.max(.01, s))); feuerNetz.setMatrixAt(n, _m); feuerNetz.setColorAt(n++, _h);
  }
  fertig(feuerNetz, n); n = 0;
  for (let i = strahlen.length - 1; i >= 0; i--) { const b = strahlen[i]; b.t += dt; if (b.t > b.d) { strahlen.splice(i, 1); continue; } _m.lookAt(b.a, b.b, _hoch); _q.setFromRotationMatrix(_m); _p.copy(b.a).add(b.b).multiplyScalar(.5); _m.compose(_p, _q, _s.set(b.w, b.w, b.a.distanceTo(b.b))); strahlNetz.setMatrixAt(n, _m); strahlNetz.setColorAt(n++, b.f); }
  fertig(strahlNetz, n);
  ringNetz.visible = false;
  kinoRinge.forEach((m, i) => { const r = ringe[i]; m.visible = !!r; if (!r) return; r.r += r.v * dt; m.visible = r.r < r.weit; m.position.set(r.x, r.y, r.z); m.rotation.x = r.stehend ? 0 : Math.PI / 2; m.scale.setScalar(r.r); m.material.color.set(r.farbe); m.material.opacity = .85 * Math.max(0, 1 - r.r / r.weit); });
}
function fertig(netz, n) { netz.count = n; netz.instanceMatrix.needsUpdate = netz.instanceColor.needsUpdate = true; }
// Zeichnet Ebene 1 über alles andere, also wirklich vor den Bildschirm
function kinoVordergrund() {
  if (!kino || !kino.vorn) return;
  const h = szene.background; szene.background = null; maler.autoClear = false; maler.shadowMap.autoUpdate = false; kamera.layers.set(1); maler.clearDepth(); maler.render(szene, kamera);
  kamera.layers.set(0); maler.autoClear = true; maler.shadowMap.autoUpdate = true; szene.background = h;
}
function goldenesEi() {
  const b = new Bau(); b.kug(.42, '#ffc21f', 0, 0, 0, 1, 1.3, 1).kug(.12, '#fff3b8', -.17, .28, .3, 1, 1.4, .5); b.kup(.4, '#8d9bb8', 0, .24, 0).zyl(.01, .07, .2, '#ff8a2b', 0, .42, .42, 1.6); for (const s of [-1, 1]) b.kug(.07, '#ff5a1f', s * .18, .48, .28).kug(.035, '#111', s * .19, .49, .335); return b.netz();
}
