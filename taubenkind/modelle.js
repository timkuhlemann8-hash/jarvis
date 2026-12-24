// Alle Figuren und Häuser. Jedes Modell schaut nach +z und besteht aus wenigen,
// zusammengefassten Netzen mit Eckfarben, damit es auch auf dem Handy flüssig läuft.
const kurve = { bx: { value: 0 }, by: { value: 0.0012 } };

// Biegt die Welt in der Ferne nach unten und zur Seite.
function biege(m) {
  m.onBeforeCompile = s => {
    s.uniforms.bx = kurve.bx; s.uniforms.by = kurve.by;
    s.vertexShader = 'uniform float bx,by;\n' + s.vertexShader.replace('#include <project_vertex>',
      `#include <project_vertex>
      mvPosition.xy += vec2(bx, -by) * mvPosition.z * mvPosition.z;
      gl_Position = projectionMatrix * mvPosition;`);
  };
  return m;
}

const M = {};
function baueMaterialien() {
  M.farbe = biege(new THREE.MeshLambertMaterial({ vertexColors: true }));
  M.licht = biege(new THREE.MeshBasicMaterial({ vertexColors: true }));
}

class Bau {
  constructor() { this.teile = []; this.leucht = []; this.ziel = this.teile; }
  get an() { this.ziel = this.leucht; return this; }
  get aus() { this.ziel = this.teile; return this; }
  teil(geo, farbe, x = 0, y = 0, z = 0, rx = 0, ry = 0, rz = 0, sx = 1, sy = 1, sz = 1) {
    const m = new THREE.Matrix4().compose(new THREE.Vector3(x, y, z),
      new THREE.Quaternion().setFromEuler(new THREE.Euler(rx, ry, rz)), new THREE.Vector3(sx, sy, sz));
    const g = geo.index ? geo.toNonIndexed() : geo.clone();
    g.applyMatrix4(m);
    this.ziel.push([g, new THREE.Color(farbe)]);
    return this;
  }
  box(w, h, d, f, x, y, z, rx, ry, rz) { return this.teil(new THREE.BoxGeometry(w, h, d), f, x, y, z, rx, ry, rz); }
  // Bau.fein: für Nahaufnahmen runder, Bau.grob: für Massen eckiger
  kug(r, f, x, y, z, sx = 1, sy = 1, sz = 1, rx, ry, rz) { return Bau.fein ? this.teil(new THREE.SphereGeometry(r, 36, 26), f, x, y, z, rx, ry, rz, sx, sy, sz) : this.teil(new THREE.SphereGeometry(r, r < .07 ? (Bau.grob ? 5 : 7) : r < .13 || Bau.grob ? 10 : 14, r < .07 ? (Bau.grob ? 4 : 5) : r < .13 || Bau.grob ? 7 : 10), f, x, y, z, rx, ry, rz, sx, sy, sz); }
  kup(r, f, x, y, z, rx, ry, rz) { return this.teil(new THREE.SphereGeometry(r, Bau.fein ? 40 : 16, Bau.fein ? 20 : 8, 0, 6.2832, 0, 1.5708), f, x, y, z, rx, ry, rz); }
  zyl(o, u, h, f, x, y, z, rx, ry, rz, n = 10) { return this.teil(new THREE.CylinderGeometry(o, u, h, Bau.fein ? 32 : n), f, x, y, z, rx, ry, rz); }
  ring(r, d, f, x, y, z, rx, ry, rz, sx, sy, sz) { return this.teil(new THREE.TorusGeometry(r, d, Bau.fein ? 18 : 8, Bau.fein ? 44 : 18), f, x, y, z, rx, ry, rz, sx, sy, sz); }
  // Rundstab von a nach b
  stab(a, b, d, f, d2 = d) {
    const A = new THREE.Vector3(...a), B = new THREE.Vector3(...b), v = B.clone().sub(A), l = v.length();
    const q = new THREE.Quaternion().setFromUnitVectors(new THREE.Vector3(0, 1, 0), v.normalize());
    const e = new THREE.Euler().setFromQuaternion(q), c = A.add(B).multiplyScalar(.5);
    return this.teil(new THREE.CylinderGeometry(d2, d, l, Bau.fein ? 26 : d < .05 ? 5 : 8), f, c.x, c.y, c.z, e.x, e.y, e.z);
  }
  dach(w, h, d, f, x, y, z) {
    const g = new THREE.BoxGeometry(w, h, d).toNonIndexed(), p = g.attributes.position;
    for (let i = 0; i < p.count; i++) if (p.getY(i) > 0) p.setZ(i, p.getZ(i) * .35);
    g.computeVertexNormals();
    return this.teil(g, f, x, y, z);
  }
  static fasse(liste) {
    let n = 0; for (const [g] of liste) n += g.attributes.position.count;
    const P = new Float32Array(n * 3), N = new Float32Array(n * 3), C = new Float32Array(n * 3);
    let o = 0;
    for (const [g, c] of liste) {
      P.set(g.attributes.position.array, o * 3); N.set(g.attributes.normal.array, o * 3);
      for (let i = 0; i < g.attributes.position.count; i++) C.set([c.r, c.g, c.b], (o + i) * 3);
      o += g.attributes.position.count;
    }
    const r = new THREE.BufferGeometry();
    r.setAttribute('position', new THREE.BufferAttribute(P, 3));
    r.setAttribute('normal', new THREE.BufferAttribute(N, 3));
    r.setAttribute('color', new THREE.BufferAttribute(C, 3));
    r.computeBoundingSphere();
    return r;
  }
  geo() { return Bau.fasse(this.teile); }
  netz() {
    const m = new THREE.Mesh(this.geo(), M.farbe); m.castShadow = true;
    if (this.leucht.length) m.add(new THREE.Mesh(Bau.fasse(this.leucht), M.licht));
    return m;
  }
}

function leinwand(w, h, malen) {
  const c = document.createElement('canvas'); c.width = w; c.height = h;
  malen(c.getContext('2d'), w, h);
  const t = new THREE.CanvasTexture(c); t.anisotropy = 8;
  return t;
}

function schriftzug(text, grund, farbe, w, h) {
  const t = leinwand(256, 64, (g, W, H) => {
    g.fillStyle = grund; g.fillRect(0, 0, W, H);
    g.fillStyle = farbe; g.textAlign = 'center'; g.textBaseline = 'middle';
    g.font = 'italic 900 46px "Barlow Semi Condensed",Arial,sans-serif';
    g.fillText(text, W / 2, H / 2 + 3, W - 20);
  });
  return new THREE.Mesh(new THREE.PlaneGeometry(w, h), biege(new THREE.MeshBasicMaterial({ map: t })));
}

// ---------- E-Scooter ----------
function scooter(b, o) {
  const { rahmen, akzent, dick = 1, stange = rahmen, licht = '#ffffff', glanz = akzent } = o;
  const r = .15 + .045 * dick, w = .06 + .06 * dick;
  for (const z of [-.56, .56]) {
    b.zyl(r, r, w, '#16181d', 0, r, z, 0, 0, Math.PI / 2, 18);
    b.zyl(r * .55, r * .55, w + .02, akzent, 0, r, z, 0, 0, Math.PI / 2, 10);
  }
  b.box(.27 + .05 * dick, .1 + .05 * dick, .92, rahmen, 0, .27, -.04);
  b.box(.22, .02, .84, '#2b2e36', 0, .345 + .02 * dick, -.04);
  for (const s of [-1, 1]) b.box(.02, .035, .8, akzent, s * (.15 + .025 * dick), .27, -.04);
  b.box(.15, .035, .34, rahmen, 0, r * 2 + .04, -.6, .25);
  b.box(.13, .035, .3, rahmen, 0, r * 2 + .04, .6, -.2);
  if (dick) {                                   // Federung und Doppelgabel
    for (const s of [-1, 1]) {
      b.stab([s * .09, r, .56], [s * .07, .56, .46], .03, akzent);
      b.stab([s * .1, r, -.56], [s * .1, .34, -.36], .035, akzent);
      b.stab([s * .055, .4, .47], [s * .055, 1.2, .3], .03, stange);
    }
  } else b.stab([0, r, .56], [0, 1.2, .32], .04, stange);
  b.stab([0, .45, .47], [0, 1.22, .3], .045, stange);
  b.stab([-.34, 1.22, .3], [.34, 1.22, .3], .024, '#1c1e24');
  for (const s of [-1, 1]) b.stab([s * .22, 1.22, .3], [s * .36, 1.22, .3], .036, akzent);
  b.box(.14, .05, .09, '#0c0d10', 0, 1.27, .3, .4);
  b.an.kug(.06 + .015 * dick, licht, 0, 1.02, .42, 1, 1, .6);
  if (dick) {
    for (const s of [-1, 1]) b.kug(.04, licht, s * .1, .52, .55);
    for (const s of [-1, 1]) b.box(.02, .02, .84, glanz, s * .17, .185, -.04);
  }
  b.box(.1, .03, .02, '#ff2a2a', 0, .3, -.52);
  b.aus;
}

const FAHRER = [
  { marke: 'KUKIRIN G4', name: 'KuKirin G4', rahmen: '#23262e', akzent: '#ff6a00', jacke: '#1f2430', hose: '#3a3f4d', haut: '#e0a47c', kopf: 'helm', helm: '#ff6a00' },
  { marke: 'KUKIRIN G2 MAX', name: 'KuKirin G2 Max', rahmen: '#30343d', akzent: '#ffc400', jacke: '#d8261c', hose: '#1d2230', haut: '#f0c09a', kopf: 'kappe', helm: '#f7f7f7' },
  { marke: 'KUKIRIN G3 PRO', name: 'KuKirin G3 Pro', rahmen: '#1b1d24', akzent: '#e5202b', jacke: '#f2f2f2', hose: '#6b7384', haut: '#8a5a3c', kopf: 'kappe', helm: '#1b1d24' },
  { marke: 'KUKIRIN G4', name: 'KuKirin G4', rahmen: '#2a2140', akzent: '#c23bff', jacke: '#6a2bd1', hose: '#15161c', haut: '#c98b62', kopf: 'helm', helm: '#15161c' },
  { marke: 'DUALTRON', name: 'Dualtron', rahmen: '#1a1c22', akzent: '#17c3ff', jacke: '#0f9ad6', hose: '#e8dcc2', haut: '#f0c09a', kopf: 'haare', helm: '#e9b640' },
];

function fahrer(v, leiter) {
  const b = new Bau();
  scooter(b, { rahmen: v.rahmen, akzent: v.akzent, dick: 1.25 });
  // Beine
  b.stab([-.11, .4, -.25], [-.13, .98, -.12], .085, v.hose, .11);
  b.stab([.11, .4, .1], [.13, .98, -.1], .085, v.hose, .11);
  b.kug(.11, '#f4f4f4', -.11, .42, -.2, .8, .6, 1.5).kug(.11, '#f4f4f4', .11, .42, .16, .8, .6, 1.5);
  b.kug(.19, v.hose, 0, 1, -.11, 1.1, .7, .9);
  // Pufferjacke
  b.kug(.25, v.jacke, 0, 1.12, -.09, 1.06, .5, .86).kug(.28, v.jacke, 0, 1.26, -.06, 1.08, .5, .88)
    .kug(.29, v.jacke, 0, 1.4, -.03, 1.1, .5, .86).kug(.25, v.jacke, 0, 1.53, -.02, 1.1, .5, .86);
  // Umhängetasche
  b.stab([-.24, 1.55, .14], [.24, 1.12, .19], .026, '#0c0d10').box(.25, .17, .1, '#0c0d10', .1, 1.22, .24, 0, 0, -.6);
  // Arme
  for (const s of [-1, 1]) {
    if (leiter && s === leiter) {
      b.stab([s * .28, 1.48, 0], [s * .5, 1.38, .08], .1, v.jacke, .085).kug(.075, v.haut, s * .58, 1.38, .1);
      continue;
    }
    b.stab([s * .28, 1.48, -.02], [s * .4, 1.24, .08], .105, v.jacke, .1);
    b.stab([s * .4, 1.24, .08], [s * .3, 1.24, .26], .1, v.jacke, .075);
    b.kug(.07, v.haut, s * .29, 1.24, .31);
  }
  // Kopf
  b.zyl(.08, .09, .14, v.haut, 0, 1.64, 0);
  b.kug(.2, v.haut, 0, 1.82, .02, .95, 1.06, .98);
  if (v.kopf === 'helm') {
    b.kug(.245, v.helm, 0, 1.85, 0, 1, 1.05, 1.06).box(.3, .1, .16, v.helm, 0, 1.68, .15);
    b.kug(.2, '#0c0f18', 0, 1.86, .08, 1.08, .6, 1.04);
    b.box(.05, .02, .4, '#ffffff', 0, 2.1, 0);
    b.an.box(.13, .022, .01, '#9fe6ff', -.06, 1.91, .285, 0, 0, .1).aus;
  } else {
    b.kug(.035, v.haut, 0, 1.8, .22);
    b.box(.34, .075, .05, '#0a0b0e', 0, 1.87, .19).box(.09, .02, .02, '#e8485a', 0, 1.71, .2);
    b.an.box(.08, .018, .01, '#ffffff', -.09, 1.885, .22, 0, 0, .3).aus;
    if (v.kopf === 'kappe') b.kup(.215, v.helm, 0, 1.88, 0).zyl(.16, .16, .025, v.helm, 0, 1.9, .2, .1);
    else { b.kup(.215, v.helm, 0, 1.88, -.02, -.15); for (let i = 0; i < 7; i++) b.kug(.075, v.helm, Math.cos(i * .9) * .13, 2.03, Math.sin(i * .9) * .13); }
  }
  const n = b.netz(), s = schriftzug(v.marke, v.rahmen, v.akzent, .5, .125);
  s.position.set(0, .8, .5); s.rotation.x = -.1; n.add(s);
  n.scale.setScalar(1.14);
  return n;
}

function leiterNetz() {
  const b = new Bau();
  for (const y of [1.28, 1.58]) b.box(3.7, .07, .07, '#f5c21b', 0, y, .1);
  for (let x = -1.7; x <= 1.71; x += .34) b.box(.05, .3, .05, '#d99a00', x, 1.43, .1);
  b.box(.34, .3, .02, '#ff3b30', 0, 1.1, .1);
  const n = b.netz(); n.scale.setScalar(1.14); return n;
}

function scooterHaufen() {
  const lage = (o, m) => {
    const b = new Bau(); scooter(b, o);
    const g = new Bau(); for (const k of ['teile', 'leucht']) for (const [a, c] of b[k]) { a.applyMatrix4(m); g[k].push([a, c]); }
    return g;
  };
  const E = (x, y, z, rx, ry, rz) => new THREE.Matrix4().compose(new THREE.Vector3(x, y, z), new THREE.Quaternion().setFromEuler(new THREE.Euler(rx, ry, rz, 'YXZ')), new THREE.Vector3(1.15, 1.15, 1.15));
  const a = lage({ rahmen: '#30343d', akzent: '#ff6a00', dick: 1 }, E(-.55, .2, .1, 0, 1.45, 1.5));
  const c = lage({ rahmen: '#e9edf2', akzent: '#e5202b', dick: 1 }, E(.5, .32, -.25, 0, -1.75, -1.42));
  a.teile.push(...c.teile); a.leucht.push(...c.leucht);
  for (const x of [-.98, .98]) a.zyl(.03, .15, .46, '#ff5a1f', x, .25, .45).zyl(.075, .1, .1, '#ffffff', x, .28, .45).box(.36, .04, .36, '#ff5a1f', x, .02, .45);
  return a.netz();
}

function schranke() {
  const b = new Bau();
  for (const s of [-1, 1]) b.box(.09, 1.75, .09, '#f3f3f3', s * 1.02, .87, 0).box(.16, .12, .8, '#33363f', s * 1.02, .06, 0);
  for (const y of [1.3, 1.62]) {
    b.box(2.1, .24, .06, '#ffffff', 0, y, 0);
    for (let i = -3; i <= 3; i += 1) b.box(.16, .245, .07, '#e0211b', i * .3, y, 0);
  }
  b.an; for (const s of [-1, 1]) b.kug(.11, '#ffb300', s * 1.02, 1.86, 0); b.aus;
  return b.netz();
}

function limeScooter() {
  const b = new Bau();
  scooter(b, { rahmen: '#f4f7f2', akzent: '#3fd400', stange: '#3fd400', dick: .35, licht: '#f4ffe0' });
  b.box(.17, .3, .06, '#3fd400', 0, .85, .43, -.2);
  const n = b.netz();
  for (const [z, ry] of [[.475, 0], [.33, Math.PI]]) {
    const s = schriftzug('LIME', '#3fd400', '#ffffff', .3, .11); s.position.set(0, .87, z); s.rotation.y = ry; n.add(s);
  }
  return n;
}

function kukiScooter() {
  const b = new Bau();
  scooter(b, { rahmen: '#23262e', akzent: '#ff6a00', dick: 1.25 });
  b.an; for (const s of [-1, 1]) b.zyl(.05, .005, .34, '#ffb300', s * .1, .3, -.92, 1.57).zyl(.028, .003, .22, '#ffffff', s * .1, .3, -.86, 1.57); b.aus;   // Turboflammen
  const n = b.netz();
  for (const [z, ry] of [[.5, 0], [.33, Math.PI]]) {
    const s = schriftzug('KUKIRIN', '#ff6a00', '#ffffff', .46, .13); s.position.set(0, .87, z); s.rotation.y = ry; n.add(s);
  }
  return n;
}

function energydose() {
  const b = new Bau();
  b.zyl(.2, .2, .74, '#12d6c9', 0, 0, 0, 0, 0, 0, 18).zyl(.165, .2, .07, '#dfe5ee', 0, .405, 0, 0, 0, 0, 18).zyl(.2, .165, .07, '#dfe5ee', 0, -.405, 0, 0, 0, 0, 18).box(.1, .015, .15, '#aab3c2', 0, .448, .02);
  b.zyl(.203, .203, .1, '#ff2f8e', 0, .24, 0, 0, 0, 0, 18).zyl(.203, .203, .1, '#ff2f8e', 0, -.24, 0, 0, 0, 0, 18);
  const n = b.netz(); n.scale.setScalar(1.45);
  for (const ry of [0, Math.PI]) { const s = schriftzug('TAURIN', '#0a2f6b', '#ffffff', .36, .3); s.position.set(0, 0, ry ? -.207 : .207); s.rotation.y = ry; n.add(s); }
  return n;
}

function broetchen() {
  const b = new Bau();
  b.kug(.34, '#d98a35', 0, 0, 0, 1.3, .72, .85).kug(.3, '#eeb264', 0, .06, 0, 1.25, .75, .8);
  for (const x of [-.2, 0, .2]) b.box(.05, .05, .4, '#fbdca0', x, .27 - Math.abs(x) * .2, 0, 0, .5);
  return b.netz();
}

function leuchtring(f) {
  const b = new Bau(); b.an.ring(.8, .045, f, 0, 0, 0, Math.PI / 2).ring(.62, .02, '#ffffff', 0, 0, 0, Math.PI / 2);
  return new THREE.Mesh(Bau.fasse(b.leucht), M.licht);
}

// ---------- Taube: Körper und Flügel einzeln, wird als Schwarm gezeichnet ----------
function taubenTeile() {
  Bau.grob = true;      // davon fliegen bis zu 200 gleichzeitig
  const k = new Bau();
  k.kug(.23, '#93a1be', 0, 0, 0, .86, .84, 1.32).kug(.18, '#7181a3', 0, -.02, .14, .92, 1, .95);
  k.zyl(.085, .15, .2, '#2aa57e', 0, .17, .25, .45).zyl(.125, .165, .09, '#9a55b8', 0, .1, .215, .45);
  k.kug(.115, '#6f7fa3', 0, .3, .32);
  k.zyl(.004, .032, .11, '#ffb02e', 0, .285, .47, 1.65).kug(.03, '#ffffff', 0, .315, .435);
  for (const s of [-1, 1]) k.kug(.03, '#ff6a1f', s * .095, .325, .36).kug(.015, '#111111', s * .118, .325, .37);
  k.box(.2, .03, .3, '#7181a3', 0, .02, -.4, .12).box(.21, .034, .08, '#2f374a', 0, .035, -.53, .12);
  for (const s of [-1, 1]) k.stab([s * .07, -.15, .02], [s * .07, -.29, .04], .016, '#ff5a4d').box(.07, .015, .12, '#ff5a4d', s * .07, -.29, .07);
  const fl = s => {
    const b = new Bau();
    b.kug(.2, '#b9c4da', s * .19, 0, 0, 1.15, .13, .9).kug(.17, '#dfe6f2', s * .4, 0, -.05, 1.15, .1, .72);
    b.box(.28, .045, .045, '#2f374a', s * .22, .01, -.09, 0, s * .12).box(.2, .04, .04, '#2f374a', s * .27, .01, .0, 0, s * .12);
    return b.geo();
  };
  const teile = [k.geo(), fl(-1), fl(1)]; Bau.grob = false; return teile;
}

// ---------- Das Kind ----------
// Andere Taubenkinder, die einem entgegenlaufen: Friedenstaube, Stadttaube, Ringeltaube
const TAUBENKINDER = [
  { grau: '#fbf7ee', hell: '#ffffff', dunkel: '#e58aa8', haar: '#e2b04a', jeans: '#e58aa8', rot: '#ffcf1f', schal: '#e5202b', schal2: '#ffffff' },
  { grau: '#4a4f63', hell: '#7d84a0', dunkel: '#16181f', haar: '#1d1512', jeans: '#e0a21b', rot: '#ffffff', schal: '#ffcf1f', schal2: '#e5202b', haut: '#9a6440' },
  { grau: '#b9693f', hell: '#e9b48b', dunkel: '#5a2c17', haar: '#c2461d', jeans: '#23793a', rot: '#0f55b8', schal: '#17c3ff', schal2: '#ffffff', haut: '#ffd9bd' },
];
function baueKind(farben = {}, spieler = true) {
  const k = { schal: '#2aa57e', schal2: '#9a55b8', grau: '#8d9bb8', hell: '#b9c4da', dunkel: '#2f374a', haut: '#f6c49d', haar: '#7a4322', rot: '#ff5a4d', jeans: '#2f5fb3', ...farben };
  const wurzel = new THREE.Group(), dreh = new THREE.Group(), koerper = new THREE.Group();
  wurzel.add(dreh); dreh.add(koerper);
  const gelenk = (eltern, x, y, z, bau) => { const g = new THREE.Group(); g.position.set(x, y, z); g.add(bau.netz()); eltern.add(g); return g; };

  const rumpf = new Bau();
  rumpf.kug(.235, k.grau, 0, .6, 0, 1, 1.02, .88).kug(.2, k.grau, 0, .76, 0, 1, .75, .85).kug(.16, k.hell, 0, .6, .1, .95, 1.15, .8);
  rumpf.ring(.15, .055, k.schal, 0, .87, 0, 1.57).ring(.165, .045, k.schal2, 0, .815, 0, 1.57);
  for (const [i, f] of [[-2, k.dunkel], [-1, k.hell], [0, k.dunkel], [1, k.hell], [2, k.dunkel]])      // Schwanzfedern
    rumpf.box(.085, .025, .34, f, i * .065, .47 - Math.abs(i) * .008, -.32, .35, i * .2);
  rumpf.box(.3, .035, .03, k.dunkel, 0, .66, -.19, -.1).box(.26, .035, .03, k.dunkel, 0, .58, -.205);
  koerper.add(rumpf.netz());

  const arm = s => {
    const b = new Bau();
    b.stab([0, 0, 0], [0, -.3, 0], .075, k.grau, .08).kug(.062, k.haut, 0, -.36, 0);
    for (const [i, l] of [[0, .13], [1, .17], [2, .2]]) b.box(.03, l, .09, i === 1 ? k.dunkel : k.hell, 0, -.1 - i * .085, -.1 - i * .012, .5);
    return gelenk(koerper, s * .22, .78, 0, b);
  };
  const bein = s => {
    const b = new Bau();
    b.stab([0, .02, 0], [0, -.31, 0], .075, k.jeans, .095).zyl(.085, .085, .05, '#ffffff', 0, -.31, 0);
    b.kug(.1, k.rot, 0, -.36, .045, .85, .62, 1.45).box(.14, .035, .25, '#ffffff', 0, -.405, .045);
    return gelenk(koerper, s * .105, .43, 0, b);
  };
  const kopfBau = new Bau();
  kopfBau.kug(.275, k.haut, 0, .22, 0, 1, .96, .95);
  kopfBau.kug(.27, k.haar, 0, .24, -.04, 1.04, .98, .98).kug(.09, k.haar, -.11, .32, .2, 1.3, .6, .6).kug(.09, k.haar, .07, .33, .2, 1.4, .55, .5);
  for (const s of [-1, 1]) {
    kopfBau.kug(.06, k.haut, s * .27, .2, 0, .6, 1, .8);
    kopfBau.kug(.05, '#ffffff', s * .1, .25, .235, .9, 1.15, .5).kug(.034, '#2a1a12', s * .1, .245, .257, .9, 1.2, .5).kug(.012, '#ffffff', s * .1 + .012, .262, .275);
    kopfBau.kug(.05, '#ff9d86', s * .165, .155, .19, 1, .65, .5);
  }
  kopfBau.kug(.026, '#eeaa80', 0, .19, .27);
  // Taubenmütze mit Schnabel und Augen
  kopfBau.kup(.305, k.grau, 0, .31, -.02, -.12).ring(.29, .036, k.dunkel, 0, .32, -.02, 1.45);
  kopfBau.zyl(.012, .075, .2, '#ffb02e', 0, .47, .3, 1.75).kug(.05, '#ffffff', 0, .5, .25, 1.2, .7, .8);
  for (const s of [-1, 1]) kopfBau.kug(.062, '#ff7a1f', s * .17, .5, .17, 1, 1, .7).kug(.032, '#111111', s * .18, .505, .215);
  for (const s of [-1, 0, 1]) kopfBau.box(.045, .16, .03, k.hell, s * .05, .65, -.09, -.5, 0, -s * .4);
  const kopf = gelenk(koerper, 0, .87, 0, kopfBau);
  const mund = new THREE.Mesh(new Bau().kug(.05, '#8c2f2a', 0, 0, 0, 1, 1, .4).kug(.026, '#ff8d85', 0, -.02, .012, 1, .6, .4).geo(), M.farbe);
  mund.position.set(0, .115, .243); kopf.add(mund);

  const teile = { wurzel, dreh, koerper, kopf, mund, armL: arm(-1), armR: arm(1), beinL: bein(-1), beinR: bein(1) };
  if (spieler) for (const [n, m] of [['lime', limeScooter()], ['kuki', kukiScooter()], ['dual', dualScooter()]]) { m.visible = false; dreh.add(m); teile[n] = m; }
  return teile;
}

// ---------- Straße und Häuser ----------
function radweg() {
  return leinwand(512, 1024, (g, W, H) => {
    g.fillStyle = '#c4523f'; g.fillRect(0, 0, W, H);
    for (let y = 0, r = 0; y < H; y += 32, r++) for (let x = -32; x < W; x += 64) {
      g.fillStyle = ['#c9584499', '#bd4c3a99', '#d0624c99', '#b8483899'][(Math.random() * 4) | 0];
      g.fillRect(x + (r % 2) * 32 + 1, y + 1, 62, 30);
    }
    g.fillStyle = '#fff6ea';
    const spur = 2.3 / 7.4 * W, mitte = W / 2;
    for (const s of [-.5, .5]) for (let y = 40; y < H; y += 256) g.fillRect(mitte + s * spur - 5, y, 10, 130);
    g.fillRect(4, 0, 9, H); g.fillRect(W - 13, 0, 9, H);
    // Fahrrad auf dem Boden
    g.strokeStyle = '#fff6ea'; g.lineWidth = 8; g.lineCap = 'round'; g.lineJoin = 'round';
    g.save(); g.translate(mitte, 560); g.scale(.86, 1.9);
    g.beginPath(); g.arc(-38, 20, 25, 0, 7); g.stroke(); g.beginPath(); g.arc(38, 20, 25, 0, 7); g.stroke();
    g.beginPath(); g.moveTo(-38, 20); g.lineTo(-16, -22); g.lineTo(24, -22); g.lineTo(0, 20); g.lineTo(-38, 20); g.moveTo(0, 20); g.lineTo(-20, -34); g.moveTo(-30, -34); g.lineTo(-10, -34); g.moveTo(38, 20); g.lineTo(20, -40); g.lineTo(34, -42); g.stroke();
    g.restore();
  });
}

function gehweg() {
  return leinwand(256, 256, (g, W) => {
    g.fillStyle = '#cfc6b8'; g.fillRect(0, 0, W, W);
    for (let y = 0; y < 4; y++) for (let x = 0; x < 4; x++) { g.fillStyle = ['#d8cfc1', '#d2c8b9', '#dcd4c7', '#cbc1b1'][(Math.random() * 4) | 0]; g.fillRect(x * 64 + 2, y * 64 + 2, 60, 60); }
  });
}

const HAEUSER = [
  ['#f2b950', 'SPÄTI', '#d8261c', '#fff', 4], ['#ef8f74', 'BÄCKEREI', '#7a3d14', '#ffe3a8', 4], ['#8fc7b5', 'DÖNER', '#ffcf1f', '#c8171d', 3],
  ['#f6e2bd', 'APOTHEKE', '#ffffff', '#d3141b', 4], ['#d9747f', 'EISDIELE', '#ff86b0', '#fff', 3], ['#7fb2d6', 'FAHRRAD', '#0f55b8', '#fff', 4],
  ['#f0a35a', 'BLUMEN', '#23793a', '#fff', 3], ['#e9d3ea', 'CAFÉ GURR', '#4b2a5a', '#ffd98a', 4],
];
function haus([wand, schild, sg, sf, etagen]) {
  const B = 10, H = 4 + etagen * 3.1, px = 44;
  const dunkler = (f, a) => { const c = new THREE.Color(f); return '#' + c.multiplyScalar(a).getHexString(); };
  const tex = leinwand(B * px, Math.round(H * px), (g, W, HH) => {
    const m = v => v * px, Y = v => HH - v * px;
    g.fillStyle = wand; g.fillRect(0, 0, W, HH);
    g.fillStyle = dunkler(wand, .82); g.fillRect(0, Y(3.9), W, m(3.9));
    for (let y = .5; y < 3.8; y += .5) { g.fillStyle = dunkler(wand, .74); g.fillRect(0, Y(y), W, 2); }
    // Laden
    g.fillStyle = '#26303f'; g.fillRect(m(.7), Y(2.75), m(5.4), m(2.4));
    const gl = g.createLinearGradient(m(.7), 0, m(6.1), 0); gl.addColorStop(0, '#ffe6a6'); gl.addColorStop(1, '#ffc56b');
    g.fillStyle = gl; for (let i = 0; i < 3; i++) g.fillRect(m(.8 + i * 1.78), Y(2.65), m(1.68), m(2.05));
    for (let i = 0; i < 14; i++) { g.fillStyle = ['#e0483a', '#4d9e5b', '#3d78c9', '#f7f1e0', '#b0692d'][i % 5]; g.fillRect(m(.95 + i * .37), Y(1.25 + (i % 3) * .1), m(.27), m(.6 + (i % 3) * .1)); }
    g.fillStyle = dunkler(sg === '#ffffff' ? '#c8171d' : sg, .7); g.fillRect(m(7.2), Y(2.75), m(1.7), m(2.75));
    g.fillStyle = '#ffdf9e'; g.fillRect(m(7.45), Y(2.5), m(1.2), m(1.1)); g.fillStyle = '#f2c14b'; g.fillRect(m(8.55), Y(1.2), m(.12), m(.3));
    // Fenster
    for (let e = 0; e < etagen; e++) for (let i = 0; i < 4; i++) {
      const x = 1 + i * 2.25, y = 4.65 + e * 3.1;
      g.fillStyle = dunkler(wand, .78); g.fillRect(m(x - .14), Y(y + 2) + 6, m(1.53), m(2.05));
      g.fillStyle = '#fffaf0'; g.fillRect(m(x - .14), Y(y + 2.05), m(1.53), m(2.15)); g.fillRect(m(x - .25), Y(y + 2.27), m(1.75), m(.2)); g.fillRect(m(x - .22), Y(y), m(1.7), m(.14));
      const warm = (i * 7 + e * 5) % 4 === 0, v = g.createLinearGradient(0, Y(y + 2), 0, Y(y));
      v.addColorStop(0, warm ? '#ffe39a' : '#4f7fa3'); v.addColorStop(1, warm ? '#ffbf5e' : '#a9d6e6');
      g.fillStyle = v; g.fillRect(m(x), Y(y + 1.92), m(1.25), m(1.85));
      if ((i + e) % 3 === 0) { g.fillStyle = '#fff8'; g.fillRect(m(x), Y(y + 1.92), m(.3), m(1.85)); g.fillRect(m(x + .95), Y(y + 1.92), m(.3), m(1.85)); }
      g.fillStyle = '#fffaf0'; g.fillRect(m(x + .59), Y(y + 1.95), m(.08), m(1.9)); g.fillRect(m(x), Y(y + 1.35), m(1.25), m(.07));
    }
    g.fillStyle = '#fff5e2'; g.fillRect(0, Y(4.05), W, m(.2)); g.fillStyle = '#0002'; g.fillRect(0, Y(3.85), W, m(.1));
    g.fillStyle = '#fff5e2'; g.fillRect(0, 0, W, m(.3)); g.fillStyle = '#0002'; g.fillRect(0, m(.3), W, m(.14)); g.fillStyle = '#0001'; g.fillRect(0, 0, 5, HH);
  });
  const vorn = new THREE.PlaneGeometry(B, H); vorn.translate(0, H / 2, 0);
  const d = new Bau();
  d.box(B, H, 5, dunkler(wand, .86), 0, H / 2, -2.52);
  d.dach(B + .1, 2.6, 5.4, '#b5533c', 0, H + 1.3, -2.4).box(B + .1, .28, .5, '#fff5e2', 0, H, .12);
  for (const x of [-2.8, 0, 2.8]) d.box(1.1, 1.2, 1, dunkler(wand, 1), x, H + .85, -.5).box(1.35, .16, 1.2, '#8f3f2d', x, H + 1.5, -.45).box(.7, .75, .05, '#cfeaf2', x, H + .85, .02);
  d.box(.7, 1.6, .7, '#8f4433', 3.6, H + 2.7, -2.4).box(.7, 1.3, .7, '#8f4433', -3.9, H + 2.6, -2.4);
  // Markise
  for (let i = 0; i < 9; i++) d.box(.62, .06, 1.3, i % 2 ? '#ffffff' : (sg === '#ffffff' ? '#d3141b' : sg), -4 + i * .62, 2.95, .6, .38);
  // Balkone
  for (let e = 1; e < etagen; e++) for (const x of (e % 2 ? [-3.4, 3.35] : [-1.12])) {
    const y = 4.45 + e * 3.1;
    d.box(1.9, .14, .85, '#fff5e2', x, y, .42);
    d.box(1.9, .05, .05, '#2b3140', x, y + .82, .82);
    for (let i = 0; i < 8; i++) d.box(.035, .8, .035, '#2b3140', x - .92 + i * .262, y + .42, .82);
    d.box(1.5, .22, .2, '#8b4a2b', x, y + .62, .93); for (let i = 0; i < 6; i++) d.kug(.13, ['#ff4f6d', '#fff', '#ffcf3f'][(i + e) % 3], x - .62 + i * .25, y + .8, .95);
  }
  const st = schriftzug(schild, sg, sf, 3.9, .72); st.position.set(-1.6, 3.42, .08);
  return { vorn, tex: biege(new THREE.MeshLambertMaterial({ map: tex })), detail: d.geo(), schild: st, breite: B };
}

function requisiten() {
  const L = [];
  const baum = (f1, f2) => { const b = new Bau(); b.stab([0, 0, 0], [.05, 2.4, 0], .17, '#7b5a45', .11).stab([.05, 2, 0], [.6, 3, .2], .07, '#7b5a45'); b.kug(1.15, f1, 0, 3.5, 0, 1, .92, 1).kug(.85, f2, .65, 3.95, .3).kug(.8, f2, -.6, 3.9, -.2).kug(.75, f1, .1, 4.5, 0).box(1.3, .05, 1.3, '#7a5f48', 0, .02, 0); return b.netz(); };
  L.push(baum('#5fa84e', '#82c35d'), baum('#d98f2b', '#f0b544'));
  { const b = new Bau(); b.zyl(.05, .08, 5, '#2f4a45', 0, 2.5, 0).zyl(.16, .2, .4, '#2f4a45', 0, .2, 0).stab([0, 4.9, 0], [0, 5.05, 1.2], .045, '#2f4a45').zyl(.12, .3, .22, '#2f4a45', 0, 4.95, 1.25); b.an.kug(.2, '#fff1c4', 0, 4.82, 1.25, 1, .6, 1).aus; L.push(b.netz()); }
  { const b = new Bau(); b.zyl(.62, .62, 2.6, '#f7efe0', 0, 1.4, 0, 0, 0, 0, 20).zyl(.72, .72, .3, '#2f6a58', 0, .15, 0).zyl(.75, .68, .22, '#2f6a58', 0, 2.75, 0).kup(.62, '#3f8570', 0, 2.85, 0);   // Litfaßsäule
    [['#e0483a', 0, 1.7], ['#0f55b8', .9, 1.3], ['#ffcf1f', 1.8, 1.8], ['#9a55b8', 2.8, 1.4], ['#2aa57e', 3.8, 1.7], ['#ff86b0', 4.9, 1.35]].forEach(([f, a, y]) => b.box(.52, .8, .06, f, Math.sin(a) * .6, y, Math.cos(a) * .6, 0, a)); L.push(b.netz()); }
  { const b = new Bau(); b.box(.5, .85, .4, '#ffcc00', 0, 1.05, 0).box(.52, .1, .44, '#e0b000', 0, 1.5, 0).box(.3, .04, .02, '#222', 0, 1.3, .21).box(.09, .7, .09, '#555', 0, .35, 0); L.push(b.netz()); }   // Briefkasten
  { const b = new Bau(); b.zyl(.04, .04, 2.4, '#ddd', 0, 1.2, 0).zyl(.1, 1.5, .55, '#e0483a', 0, 2.5, 0, 0, 0, 0, 8).zyl(.55, .55, .06, '#fff', 0, .8, 0); for (const s of [-1, 1]) b.box(.4, .05, .4, '#c98b4a', s * .95, .48, 0).box(.05, .5, .4, '#c98b4a', s * 1.15, .72, 0).box(.3, .46, .3, '#8f5f30', s * .95, .23, 0); L.push(b.netz()); }
  { const b = new Bau(); b.zyl(.3, .25, .85, '#ff7a1a', 0, .5, 0).zyl(.32, .32, .08, '#d95f08', 0, .95, 0).box(.3, .06, .02, '#fff', 0, .75, .29); L.push(b.netz()); }   // Mülleimer
  L.forEach(n => n.castShadow = false);
  return L;
}

function hochbahn() {
  const b = new Bau();
  for (const s of [-1, 1]) for (const z of [-1.1, 1.1]) b.box(.4, 7, .4, '#3f7a68', s * 5.2, 3.5, z).box(.7, .5, .7, '#9a9184', s * 5.2, .25, z);
  b.box(40, .7, 3.4, '#4c8a76', 0, 7.2, 0).box(40, .16, 3.8, '#2f5d50', 0, 7.6, 0);
  for (let x = -19; x < 20; x += 1.4) b.box(.1, .7, .06, '#2f5d50', x, 7.95, 1.8);
  b.box(40, .07, .07, '#2f5d50', 0, 8.3, 1.8);
  for (let x = -18; x < 19; x += 2) b.box(.12, .6, .05, '#76b39f', x, 7.2, 1.72);
  const n = b.netz(); n.castShadow = false;
  const z = new Bau();
  z.box(16, 2.3, 2.3, '#ffcf1f', 0, 9.1, 0).box(16, .2, 2, '#6d7480', 0, 10.3, 0).box(16.02, .3, 2.34, '#2b2e36', 0, 8.1, 0);
  z.an; for (let x = -7; x < 8; x += 1.75) z.box(1.2, .85, .03, '#d9f3ff', x, 9.4, 1.17); z.aus;
  n.zug = z.netz(); n.zug.castShadow = false; n.add(n.zug);
  return n;
}

function himmel() {
  const t = leinwand(1024, 512, (g, W, H) => {
    const v = g.createLinearGradient(0, 0, 0, H);
    v.addColorStop(0, '#2ea3dc'); v.addColorStop(.42, '#7fd0ea'); v.addColorStop(.7, '#ffe9c4'); v.addColorStop(1, '#ffdcae');
    g.fillStyle = v; g.fillRect(0, 0, W, H);
    const s = g.createRadialGradient(660, 285, 8, 660, 285, 190); s.addColorStop(0, '#fffbe6'); s.addColorStop(.16, '#fff3c4e0'); s.addColorStop(1, '#fff0c000');
    g.fillStyle = s; g.fillRect(0, 0, W, H);
    for (const [x, y, k] of [[250, 175, 1], [760, 130, 1.25], [470, 90, .7], [930, 225, .8], [90, 110, .8], [590, 215, .5]]) {
      for (const [f, dy] of [['#f6cfae', 7], ['#fffdf6', 0]]) { g.fillStyle = f; g.beginPath(); for (const [a, b, r] of [[-46, 6, 17], [-22, -7, 25], [8, -13, 30], [36, 0, 21], [58, 8, 13]]) { g.moveTo(x + a * k + r * k, y + b * k + dy); g.arc(x + a * k, y + b * k + dy, r * k, 0, 7); } g.fill(); }
    }
    // Skyline mit Fernsehturm
    g.fillStyle = '#e8bfa3'; let x = 0, i = 0; while (x < W) { const w = 26 + (i * 37) % 38, h = 34 + (i * 53) % 46; g.fillRect(x, H * .8 - h, w, H); x += w; i++; }
    g.fillStyle = '#c99a93'; g.beginPath(); g.moveTo(503, 420); g.lineTo(509, 250); g.lineTo(515, 250); g.lineTo(521, 420); g.fill(); g.beginPath(); g.arc(512, 246, 17, 0, 7); g.fill();
    g.fillRect(509, 185, 6, 50); g.fillRect(511, 145, 2, 50); g.fillStyle = '#fff3d6'; g.fillRect(496, 243, 32, 4);
  });
  // Rundum, vier Bilder nebeneinander, damit sich der Himmel in Kurven mitdreht
  t.wrapS = THREE.RepeatWrapping; t.repeat.set(4, 1); t.offset.x = .5;
  const m = new THREE.Mesh(new THREE.CylinderGeometry(190, 190, 149, 48, 1, true), new THREE.MeshBasicMaterial({ map: t, fog: false, depthWrite: false, side: THREE.BackSide }));
  m.renderOrder = -10; return m;
}

function sprechblasen(texte) {
  return texte.map(t => leinwand(384, 192, (g, W) => {
    g.fillStyle = '#fff'; g.strokeStyle = '#0a2f6b'; g.lineWidth = 9; g.lineJoin = 'round';
    g.beginPath(); g.moveTo(52, 14); g.lineTo(W - 52, 14); g.quadraticCurveTo(W - 14, 14, W - 14, 52); g.lineTo(W - 14, 96); g.quadraticCurveTo(W - 14, 134, W - 52, 134);
    g.lineTo(150, 134); g.lineTo(84, 180); g.lineTo(96, 134); g.lineTo(52, 134); g.quadraticCurveTo(14, 134, 14, 96); g.lineTo(14, 52); g.quadraticCurveTo(14, 14, 52, 14); g.closePath(); g.fill(); g.stroke();
    g.fillStyle = '#0a2f6b'; g.textAlign = 'center'; g.textBaseline = 'middle'; g.font = '62px "Bowlby One",Impact,sans-serif'; g.fillText(t, W / 2, 78, W - 56);
  }));
}
