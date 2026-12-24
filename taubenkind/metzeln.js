// Alles, was Hindernisse wegfegt: Kick, Stampfer, Rempler, Superkräfte und Kettenreaktionen.
// Comic-Regel: Scooterfahrer fliegen im hohen Bogen weg, Taubenkinder flattern davon.
const KRAEFTE = {
  kanone: { name: 'Taubenkanone', dauer: 9, farbe: '#9fc0ff' },
  doener: { name: 'Dönerwirbel', dauer: 10, farbe: '#ffb066' },
  riese: { name: 'Riesenkind', dauer: 8, farbe: '#ff9ad0' },
};
const MAX_HERZEN = 5;
const SERIEN = { 3: 'Triple-Metzel!', 6: 'Metzelmaschine!', 10: 'Massenkarambolage!', 16: 'Radweg-Räumung!', 25: 'Taubengott!', 40: 'Totale Eskalation!', 60: 'Unaufhaltsam!' };
let kraft = {}, herzen, metzel, serie, serieZeit, spaeter = [], geschosse = [], schussIn, zapIn, welle, trittIn, gross = 1;
let knalle = [], knallTex, knallNr = 0, blitzNetz, blitze = [], ringNetz, spiesse;

const abstand = o => (o.s - dist) * o.k;
function metzelStart() {
  kraft = { kanone: 0, doener: 0, riese: 0 }; herzen = 3; metzel = serie = serieZeit = 0; spaeter = []; geschosse = []; blitze = [];
  schussIn = zapIn = trittIn = 0; welle = -1; gross = 1; for (const k of knalle) k.visible = false;
}
function metzelAufbau() {
  knallTex = [['BÄM!', '#ffe14d', '#e0211b'], ['KRACH!', '#ff8a2b', '#fff'], ['ZACK!', '#12d6c9', '#0a2f6b'], ['BONK!', '#ff5fa8', '#fff'], ['WUMMS!', '#ffe14d', '#0a2f6b']].map(([t, f, s]) => leinwand(256, 256, (g, W) => {
    g.translate(W / 2, W / 2); g.beginPath(); for (let i = 0; i < 24; i++) { const r = i % 2 ? 78 : 118 + (i * 37 % 9); g.lineTo(Math.cos(i * Math.PI / 12) * r, Math.sin(i * Math.PI / 12) * r); } g.closePath();
    g.fillStyle = f; g.strokeStyle = '#0a2f6b'; g.lineWidth = 9; g.lineJoin = 'round'; g.fill(); g.stroke();
    g.rotate(-.12); g.textAlign = 'center'; g.textBaseline = 'middle'; g.font = '50px "Bowlby One",Impact,sans-serif'; g.lineWidth = 10; if (s === '#fff') g.strokeText(t, 0, 4, 176); g.fillStyle = s; g.fillText(t, 0, 4, 176);
  }));
  knalle = Array.from({ length: 10 }, () => { const s = new THREE.Sprite(new THREE.SpriteMaterial({ map: knallTex[0], depthTest: false, fog: false, transparent: true })); s.visible = false; s.renderOrder = 15; s.userData.t = 9; szene.add(s); return s; });
  blitzNetz = new THREE.InstancedMesh(new THREE.BoxGeometry(.1, .1, 1), biege(new THREE.MeshBasicMaterial({ color: '#c9f6ff', fog: false })), 60); blitzNetz.frustumCulled = false; blitzNetz.count = 0; szene.add(blitzNetz);
  ringNetz = new THREE.Mesh(new THREE.TorusGeometry(1, .035, 6, 56), new THREE.MeshBasicMaterial({ color: '#ffffff', transparent: true, opacity: .7, fog: false, depthWrite: false })); ringNetz.rotation.x = Math.PI / 2; ringNetz.visible = false; szene.add(ringNetz);
  spiesse = new THREE.Group(); const d = doenerspiess(); for (let i = 0; i < 3; i++) { const s = d.clone(); s.position.set(Math.cos(i * 2.094) * 2.5, .95, Math.sin(i * 2.094) * 2.1); spiesse.add(s); } spiesse.visible = false; szene.add(spiesse);
}
function knall(x, y, z) {
  const k = knalle[knallNr++ % knalle.length]; k.material.map = wahl(knallTex); k.position.set(x + rnd(-.5, .5), y + rnd(.4, 1.2), Math.min(z, -1.2)); k.userData.t = 0; k.userData.g = rnd(1.15, 1.65) * (1 + Math.max(0, -z) * .03); k.visible = true;
}

// Ein Hindernis wegfegen
function ramme(o, kette = 0) {
  if (o.weg) return; o.weg = true; o.t = 0;
  const r = abstand(o), q = rel(dist + r, o.leiter ? 0 : o.x), seite = Math.abs(o.x - p.x) < .5 ? wahl([-1, 1]) : Math.sign(o.x - p.x), nah = r < 10;
  o.px = q.x; o.pz = q.z; o.phi = q.phi; o.fx = seite * rnd(4, 13); o.vy = rnd(8, 14); o.vz = nah ? -rnd(3, 18) : tempo * .55; o.dx = rnd(-9, 9); o.dy = rnd(-9, 9); o.dz = rnd(-9, 9);
  metzel++; serie++; serieZeit = 1.5; steigere(4); tanke(.012); gib(500 + Math.min(serie, 40) * 50, '');
  if (o.typ === 'kind') { Ton.gurr(.6, 1.3); federWolke(q.x, 1, q.z, 10); }
  else { Ton.ramm(serie); federWolke(q.x, 1, q.z, 7, true); }
  knall(q.x, 1.2, q.z);
  if (nah) { stoss = Math.max(stoss, .4); wackeln = Math.max(wackeln, .13); if (serie === 1) zeitlupe = Math.max(zeitlupe, .04); navigator.vibrate && navigator.vibrate(18); }
  if (SERIEN[serie]) { rufe(SERIEN[serie]); Ton.stufe(Math.min(12, serie / 3)); stoss = Math.max(stoss, .8); federWolke(p.x, p.y + 1, -1, 26, true); }
  // Wer wegfliegt, nimmt den Nächsten in der Spur mit; Leiterträger hängen zusammen
  if (o.traegt || o.leiter) { for (const n of hindernisse) if (!n.weg && n.s === o.s) spaeter.push({ t: .03, o: n, kette: 9 }); }
  else if (kette < 5) { const n = hindernisse.find(n => !n.weg && n.spur === o.spur && abstand(n) > r && abstand(n) - r < 6.5); if (n) spaeter.push({ t: .06, o: n, kette: kette + 1 }); }
}
// Ohne Kick reingerannt: kostet ein Herz, aber der andere fliegt trotzdem
function treffer(o) {
  if (schutz > 0) return;
  if (herzen <= 1) { herzen = 0; return crash(o); }
  herzen--; schutz = 1.7; kombo = kombo / 2 | 0; wackeln = .4; zeitlupe = .22; stoss = 1; Ton.rempler(); Ton.gurr(.9, 1.5); rufe('Autsch!'); federWolke(p.x, p.y + .8, 0, 20);
  $('aua').animate([{ opacity: .75 }, { opacity: 0 }], { duration: 500, easing: 'ease-out' }); navigator.vibrate && navigator.vibrate(70);
  if (o.typ !== 'kurve') ramme(o, 9);
}
function zuender(art) {     // eine Superkraft einsammeln
  if (KRAEFTE[art]) { kraft[art] = KRAEFTE[art].dauer; rufe(KRAEFTE[art].name + '!'); }
  else if (art === 'schrei') { welle = 0; rufe('Mega-Gurr!'); Ton.schrei(); gurrT = 0; gurrIn = 2; stoss = 1; wackeln = .45; blaseTex(schreiTex, null, 0, 0, 1.1); }
  else if (art === 'herz') { herzen = Math.min(MAX_HERZEN, herzen + 1); rufe('Extraherz!'); hops($('herzen'), 1.5); }
}
const naechstes = (von, bis, nur = () => true) => { let b = null, br = bis; for (const o of hindernisse) { if (o.weg || !nur(o)) continue; const r = abstand(o); if (r > von && r < br) { br = r; b = o; } } return b; };
function metzelSchritt(dt) {
  serieZeit -= dt; if (serieZeit < 0) serie = 0;
  for (const k in kraft) if (kraft[k] > 0) { kraft[k] = Math.max(0, kraft[k] - dt); if (!kraft[k] && k === 'riese') schutz = Math.max(schutz, 1.5); }
  for (let i = spaeter.length - 1; i >= 0; i--) { const n = spaeter[i]; n.t -= dt; if (n.t <= 0) { spaeter.splice(i, 1); if (hindernisse.includes(n.o)) ramme(n.o, n.kette); } }
  // Taubenkanone: zielsuchende Tauben
  schussIn -= dt; if (kraft.kanone > 0 && schussIn <= 0) { const o = naechstes(2, 62, o => !o.ziel); if (o) { schussIn = .12; o.ziel = true; geschosse.push({ o, t: 0, d: .09 + abstand(o) / 190, seite: geschosse.length % 2 ? 1 : -1 }); Ton.schuss(); } }
  for (let i = geschosse.length - 1; i >= 0; i--) { const g = geschosse[i]; g.t += dt; if (g.t >= g.d) { geschosse.splice(i, 1); if (hindernisse.includes(g.o)) ramme(g.o, 3); } }
  // Dualtron: Blitze
  zapIn -= dt; if (limeZeit > 0 && fahrt === 'dual' && zapIn <= 0) { const o = naechstes(1, 34); if (o) { zapIn = .15; const q = rel(dist + abstand(o), o.x); blitze.push({ x: q.x, z: q.z, t: 0 }); Ton.blitz(); ramme(o, 4); } }
  // Dönerwirbel: trifft auch die Nachbarspuren
  if (kraft.doener > 0) for (const o of hindernisse) if (!o.weg) { const r = abstand(o); if (r > -1.5 && r < 3.4 && Math.abs(o.x - p.x) < 3.4) ramme(o, 4); }
  // Mega-Gurr: Druckwelle
  if (welle >= 0) { welle += 150 * dt; for (const o of hindernisse) if (!o.weg) { const r = abstand(o); if (r > -4 && r < welle) ramme(o, 9); } if (welle > 95) welle = -1; }
  if (kraft.riese > 0) { trittIn -= dt; if (trittIn <= 0 && p.y <= 0) { trittIn = .26; wackeln = Math.max(wackeln, .12); Ton.stampf(); federWolke(p.x + rnd(-1, 1), .1, 0, 2); } }
}
const _a = new THREE.Vector3(), _b = new THREE.Vector3(), _hoch = new THREE.Vector3(0, 1, 0);
function metzelBild(dt) {
  gross = ziehe(gross, kraft.riese > 0 && modus !== 'tot' ? 2.3 : 1, 7, dt); kind.wurzel.scale.setScalar(gross);
  for (const g of geschosse) { const t = Math.min(1, g.t / g.d), q = rel(dist + abstand(g.o), g.o.x); maleTaube(p.x + g.seite * .5 * (1 - t) + (q.x - p.x) * t, 1.2 + p.y + Math.sin(t * Math.PI) * 1.1, -.6 + (q.z + .6) * t, Math.PI + q.phi * t, 1.25, Math.sin(zeit * 60) * .7, -.15); }
  if (kino) for (const k of knalle) k.visible = false;
  for (const k of knalle) if (k.visible) { const u = k.userData; u.t += dt; if (u.t > .38) { k.visible = false; continue; } const s = u.g * (u.t < .07 ? .4 + u.t / .07 * .8 : 1.2 - (u.t - .07) * .5); k.scale.set(s, s, 1); k.material.opacity = Math.min(1, (.38 - u.t) * 8); }
  let n = 0;
  for (let i = blitze.length - 1; i >= 0; i--) {
    const b = blitze[i]; b.t += dt; if (b.t > .14) { blitze.splice(i, 1); continue; }
    _a.set(p.x, 1.1 + p.y, -.6); for (let j = 1; j <= 7 && n < 60; j++) { const t = j / 7, w = j < 7 ? .55 : 0; _b.set(p.x + (b.x - p.x) * t + rnd(-w, w), 1.1 + rnd(-w, w), -.6 + (b.z + .6) * t + rnd(-w, w)); _m.lookAt(_a, _b, _hoch); _q.setFromRotationMatrix(_m); _s.set(1, 1, _a.distanceTo(_b)); _p.copy(_a).add(_b).multiplyScalar(.5); _m.compose(_p, _q, _s); blitzNetz.setMatrixAt(n++, _m); _a.copy(_b); }
  }
  blitzNetz.count = n; blitzNetz.instanceMatrix.needsUpdate = true;
  if (!kino) ringNetz.visible = welle > 0; if (!kino && welle > 0) { ringNetz.position.set(p.x, .8, 0); ringNetz.scale.setScalar(welle); ringNetz.material.opacity = .8 * (1 - welle / 95); }
  spiesse.visible = kraft.doener > 0 && modus !== 'tot'; if (spiesse.visible) { spiesse.position.set(p.x, p.y, 0); spiesse.rotation.y = zeit * 9; spiesse.children.forEach(s => { s.rotation.y = zeit * 14; }); }
}

// ---------- Modelle zum Einsammeln ----------
function doenerspiess() {
  const b = new Bau(); b.zyl(.03, .03, 1.75, '#dfe5ee', 0, 0, 0); b.zyl(.4, .36, .2, '#8a4a22', 0, .5, 0).zyl(.36, .4, .2, '#a65a2a', 0, .3, 0).zyl(.38, .33, .2, '#8a4a22', 0, .1, 0).zyl(.31, .36, .2, '#b5672f', 0, -.1, 0).zyl(.31, .26, .2, '#8a4a22', 0, -.3, 0).zyl(.21, .26, .2, '#a65a2a', 0, -.5, 0);
  b.kug(.12, '#e0211b', 0, .72, 0).zyl(.28, .28, .04, '#dfe5ee', 0, -.64, 0); return b.netz();
}
function kanonenrohr() {
  const b = new Bau(); b.zyl(.24, .32, .95, '#2f374a', 0, .1, 0, -1).ring(.25, .05, '#ffb02e', 0, .36, -.4 + .8, .57);
  for (const s of [-1, 1]) b.zyl(.26, .26, .09, '#7a4322', s * .34, -.22, -.12, 0, 0, Math.PI / 2, 14);
  b.kug(.17, '#7181a3', 0, .46, .55).zyl(.004, .045, .15, '#ffb02e', 0, .45, .77, 1.6); for (const s of [-1, 1]) b.kug(.045, '#ff6a1f', s * .14, .5, .62); return b.netz();
}
function xxlShake() {
  const b = new Bau(); b.zyl(.3, .24, .75, '#ff9ad0', 0, 0, 0, 0, 0, 0, 16).zyl(.32, .32, .12, '#ffffff', 0, .43, 0, 0, 0, 0, 16).kup(.29, '#ffffff', 0, .48, 0).stab([.05, .5, 0], [.16, 1, .05], .035, '#e0211b');
  const n = b.netz(); for (const y of [0, Math.PI]) { const s = schriftzug('XXL', '#c2185b', '#ffffff', .4, .24); s.position.set(0, 0, y ? -.3 : .3); s.rotation.y = y; n.add(s); } return n;
}
function megafon() {
  const b = new Bau(); b.zyl(.48, .12, .75, '#e0211b', 0, .05, .2, 1.57, 0, 0, 16).zyl(.5, .48, .08, '#ffffff', 0, .05, .6, 1.57, 0, 0, 16).zyl(.13, .13, .3, '#ffffff', 0, .05, -.3, 1.57).box(.09, .34, .1, '#2f374a', 0, -.2, -.1); return b.netz();
}
function herzModell() {
  const b = new Bau(); for (const s of [-1, 1]) b.kug(.27, '#ff2f5e', s * .19, .14, 0, 1, 1, .7); b.teil(new THREE.ConeGeometry(.43, .62, 14), '#ff2f5e', 0, -.27, 0, Math.PI, 0, 0, 1, 1, .52); b.kug(.07, '#ffffff', -.26, .26, .15); return b.netz();
}
function dualScooter() {
  const b = new Bau(); scooter(b, { rahmen: '#11141c', akzent: '#17c3ff', dick: 1.35, licht: '#c9f6ff' }); b.an; for (const s of [-1, 1]) b.stab([s * .12, .5, .5], [s * .2, .95, .5], .02, '#c9f6ff'); b.aus;
  const n = b.netz(); for (const [z, ry] of [[.5, 0], [.33, Math.PI]]) { const s = schriftzug('DUALTRON', '#17c3ff', '#0a1020', .46, .13); s.position.set(0, .87, z); s.rotation.y = ry; n.add(s); } return n;
}
