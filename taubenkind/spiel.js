// Spielablauf. Das Kind bleibt bei z = 0 stehen, die Welt läuft auf es zu.
// Jedes Hindernis hat eine Strecke s, an der es das Kind trifft. Mit k > 1 kommt es
// entgegen: Es ist weiter weg gezeichnet, trifft aber trotzdem genau bei s ein.
const $ = i => document.getElementById(i);
const SPUR = 2.3, SICHT = 125, SCHWER = 26, SPRUNG = 9.6;
const ruhig = matchMedia('(prefers-reduced-motion:reduce)').matches;
const rnd = (a, b) => a + Math.random() * (b - a), wahl = a => a[(Math.random() * a.length) | 0];
const mische = a => { for (let i = a.length - 1; i > 0; i--) { const j = (Math.random() * (i + 1)) | 0; [a[i], a[j]] = [a[j], a[i]]; } return a; };
const ziehe = (a, b, rate, dt) => a + (b - a) * (1 - Math.exp(-rate * dt));
const speicher = {
  hol(k, d) { try { const v = localStorage.getItem('taubenkind.' + k); return v === null ? d : JSON.parse(v); } catch { return d; } },
  setz(k, v) { try { localStorage.setItem('taubenkind.' + k, JSON.stringify(v)); } catch {} },
};

let szene, kamera, maler, kind, sonne, boden, wege = [], himmelNetz, bahn, blase, blasenTex, eyTex, grrTex;
let hausTypen, haeuser = [], reqTypen, req = [], taubenNetze, federn, federDaten = [], striche;
let modus = 'menue', dist = 0, punkte = 0, tauben = 0, tempo = 0, zeit = 0, naechsteReihe, reihe, letzterWeg, limeBei, kukiBei, brotBei;
let hindernisse = [], vogel = [], extras = [], vorrat = {};
let p, fahrt, limeZeit, brotZeit, schutz, stolpern, wackeln, gurrIn, gurrT, blaseZeit, combo, comboZeit, todT, blick = 0;
// Was die beiden Roller können. limeZeit zählt für den, der gerade gefahren wird.
const ROLLER = {
  lime: { name: 'Lime-Scooter', dauer: 9, tempo: 1.4, mal: 2, sog: 4, schutz: 1.5, farbe: '#4be000' },
  kuki: { name: 'KuKirin Turbo', dauer: 8, tempo: 1.8, mal: 3, sog: 9, schutz: 2.2, farbe: '#ff8a2b' },
};
const steigAb = () => { limeZeit = 0; kind.lime.visible = kind.kuki.visible = false; };
const fest = o => o.typ === 'fahrer' || o.typ === 'kind';   // nur ausweichen hilft
const BROT_DAUER = 10, MAX_VOGEL = 160;

function neuerSpieler() { return { spur: 0, x: 0, y: 0, vy: 0, rutsch: 0, wunsch: 0, dx: 0, lauf: 0 }; }

// ---------- Aufbau ----------
function aufbau() {
  baueMaterialien();
  maler = new THREE.WebGLRenderer({ antialias: true, powerPreference: 'high-performance' });
  maler.shadowMap.enabled = true; maler.shadowMap.type = THREE.PCFSoftShadowMap;
  $('spiel').append(maler.domElement);
  szene = new THREE.Scene(); szene.background = new THREE.Color('#ffdcae'); szene.fog = new THREE.Fog('#ffdfb4', 48, 122);
  kamera = new THREE.PerspectiveCamera(60, 1, .1, 400);
  szene.add(new THREE.HemisphereLight('#e2f1ff', '#c99a86', .74));
  sonne = new THREE.DirectionalLight('#ffeccb', .62); sonne.position.set(7, 15, 3); sonne.target.position.set(0, 0, -11);
  sonne.castShadow = true; sonne.shadow.mapSize.set(1024, 1024); sonne.shadow.bias = -.002; sonne.shadow.normalBias = .03;
  Object.assign(sonne.shadow.camera, { left: -12, right: 12, top: 16, bottom: -20, near: 1, far: 50 });
  szene.add(sonne, sonne.target);
  himmelNetz = himmel(); himmelNetz.position.set(0, 26, -190); szene.add(himmelNetz);

  const flaeche = (tex, b, wx, wy) => {
    tex.wrapS = tex.wrapT = THREE.RepeatWrapping; tex.repeat.set(wx, wy);
    const g = new THREE.PlaneGeometry(b, 176, 1, 60); g.rotateX(-Math.PI / 2);
    const m = new THREE.Mesh(g, biege(new THREE.MeshLambertMaterial({ map: tex }))); m.position.z = -68; m.receiveShadow = true; m.frustumCulled = false; szene.add(m); return m;
  };
  boden = flaeche(radweg(), 7.4, 1, 176 / 14.4);
  const gt = gehweg();
  for (const s of [-1, 1]) {
    const g = flaeche(gt, 5, 2, 176 / 2.5); g.position.x = s * 6.3; g.position.y = .16; wege.push(g);
    const k = new THREE.PlaneGeometry(176, .16, 60, 1); k.rotateY(-s * Math.PI / 2);
    const m = new THREE.Mesh(k, biege(new THREE.MeshLambertMaterial({ color: '#efe7d8' }))); m.position.set(s * 3.8, .08, -68); m.frustumCulled = false; szene.add(m);
  }

  hausTypen = HAEUSER.map(haus);
  for (const s of [-1, 1]) for (let i = 0; i < 15; i++) {
    const g = new THREE.Group(); g.add(new THREE.Mesh(), new THREE.Mesh(undefined, M.farbe), new THREE.Mesh());
    g.position.x = s * 8.6; g.rotation.y = -s * Math.PI / 2; g.userData = { s: -14 + i * 10 + (s > 0 ? 5 : 0) }; hausWechsel(g, (i * 3 + (s > 0 ? 4 : 0)) % hausTypen.length);
    szene.add(g); haeuser.push(g);
  }
  reqTypen = requisiten();
  for (const s of [-1, 1]) for (let i = 0; i < 13; i++) {
    const g = new THREE.Group(); g.userData = { s: -8 + i * 11 + (s > 0 ? 5.5 : 0), seite: s, i }; szene.add(g); req.push(g); reqWechsel(g);
  }
  bahn = hochbahn(); bahn.userData.s = 165; szene.add(bahn);

  const tt = taubenTeile();
  taubenNetze = tt.map((g, i) => { const m = new THREE.InstancedMesh(g, M.farbe, MAX_VOGEL); m.frustumCulled = false; m.castShadow = i === 0; m.count = 0; szene.add(m); return m; });
  const fg = new THREE.PlaneGeometry(.09, .24);
  federn = new THREE.InstancedMesh(fg, biege(new THREE.MeshBasicMaterial({ color: '#eef2fb', side: THREE.DoubleSide })), 90); federn.frustumCulled = false; federn.count = 0; szene.add(federn);
  striche = new THREE.InstancedMesh(new THREE.BoxGeometry(.03, .03, 4), new THREE.MeshBasicMaterial({ color: '#ffffff', transparent: true, opacity: .55, fog: false }), 26); striche.frustumCulled = false; szene.add(striche);
  striche.liste = Array.from({ length: 26 }, () => ({ x: (Math.random() < .5 ? -1 : 1) * rnd(2.6, 6), y: rnd(.6, 6), z: rnd(-50, 5) }));

  kind = baueKind(); szene.add(kind.wurzel);
  // Vorab bauen, damit es unterwegs nicht hakt
  TAUBENKINDER.forEach((_, v) => { vorrat['k' + v] = Array.from({ length: 4 }, () => neuesTaubenkind(v)); });
  blasenTex = sprechblasen(['Gurr!', 'Gurruu!', 'Ruckediguh!', 'Gru-gruu!']); eyTex = sprechblasen(['Ey, Digga!', 'Klingel, Mann!', 'Radweg, ey!']); grrTex = sprechblasen(['Gurr?!'])[0];
  blase = new THREE.Sprite(new THREE.SpriteMaterial({ map: blasenTex[0], depthTest: false, fog: false, transparent: true })); blase.visible = false; blase.renderOrder = 20; szene.add(blase);
  passeAn(); addEventListener('resize', passeAn);
}
function hausWechsel(g, i) { const t = hausTypen[i], [a, b, c] = g.children; a.geometry = t.vorn; a.material = t.tex; b.geometry = t.detail; c.geometry = t.schild.geometry; c.material = t.schild.material; c.position.copy(t.schild.position); }
function reqWechsel(g) {
  g.clear(); const i = g.userData.i % 3 === 2 ? 2 : g.userData.i % 3 === 0 ? (Math.random() < .65 ? 0 : 1) : 3 + ((Math.random() * (reqTypen.length - 3)) | 0);
  const m = reqTypen[i].clone(); m.rotation.y = -g.userData.seite * Math.PI / 2; g.add(m); g.position.set(g.userData.seite * (i === 5 ? 6.6 : i < 3 ? 4.7 : 5.4), .16, 0);
  g.userData.i += 1;
}
let grundWinkel = 60, dichte = Math.min(devicePixelRatio || 1, 2);
function passeAn() {
  const w = innerWidth, h = innerHeight; maler.setPixelRatio(dichte); maler.setSize(w, h, false);
  kamera.aspect = w / h; grundWinkel = kamera.aspect < .75 ? 74 : kamera.aspect < 1.1 ? 64 : 54; kamera.fov = grundWinkel + (kamera.userData.w || 0); kamera.updateProjectionMatrix();
}

// ---------- Hindernisse ----------
function hole(art, neu) {
  const v = vorrat[art] || (vorrat[art] = []), m = v.pop() || neu();
  m.userData.art = art; m.visible = true; m.rotation.set(0, 0, 0); m.position.set(0, 0, 0); szene.add(m); return m;
}
function neuesTaubenkind(v) { const t = baueKind(TAUBENKINDER[v], false); t.wurzel.scale.setScalar(1.28); t.wurzel.userData = { teile: t, art: 'k' + v }; return t.wurzel; }
function weg(o) { szene.remove(o.netz); vorrat[o.netz.userData.art].push(o.netz); }
// typ: 'fahrer' und 'kind' (ausweichen), 'tief' (springen), 'hoch' (ducken)
function setze(typ, spur, s, k = 1, mehr = {}) {
  const v = mehr.v ?? (Math.random() * (typ === 'kind' ? TAUBENKINDER : FAHRER).length) | 0;
  const netz = typ === 'kind' ? hole('k' + v, () => neuesTaubenkind(v)) : typ === 'tief' ? hole('tief', scooterHaufen) : typ === 'hoch' ? (mehr.leiter ? hole('leiter', leiterNetz) : hole('schranke', schranke))
    : hole('f' + v + (mehr.traegt || 0), () => fahrer(FAHRER[v], mehr.traegt));
  const o = { typ, spur, x: spur * SPUR, s, k, v, netz, phase: rnd(0, 6), lang: typ === 'fahrer' ? 1.5 : typ === 'kind' ? .8 : typ === 'tief' ? 1 : .3, ...mehr };
  hindernisse.push(o); return o;
}
function legeTauben(spur, von, bis, y = .62) { for (let s = von; s <= bis; s += 2.5) vogel.push({ s, x: spur * SPUR, y, ph: rnd(0, 6), los: 0 }); }

const LEHRE = ['tippAus', 'tippHoch', 'tippRunter'];
function naechste() {
  const s = naechsteReihe, v = grundTempo(s), luecke = v * Math.max(.98, 1.5 - s / 3800), schwer = Math.min(1, s / 1600);
  const kMax = Math.min(1.42, 1 / (1 - Math.min(luecke, 26) / 92)), k = rnd(1.08, kMax);
  const spuren = mische([-1, 0, 1]);
  let weg_, art = null, extra = 0;
  const wer = () => Math.random() < .5 ? 'kind' : 'fahrer', gruppe = wer();
  const sorte = reihe < 3 ? LEHRE[reihe] : wahl(['einer', 'einer', 'zwei', 'zwei', 'tief', 'leiter', 'schranke', 'kolonne', 'kolonne', 'mix', ...(schwer > .25 ? ['mix', 'wechsler', 'wechsler', 'dreifach'] : []), ...(schwer > .6 ? ['mix', 'dreifach', 'kolonnen2'] : [])]);
  switch (sorte) {
    case 'tippAus': setze('kind', 0, s, 1.15, { v: 0 }); weg_ = 1; break;
    case 'tippHoch': for (const l of [-1, 0, 1]) setze('tief', l, s); weg_ = letzterWeg; art = 'tief'; break;
    case 'tippRunter': for (const l of [-1, 0, 1]) setze('hoch', l, s); weg_ = letzterWeg; art = 'hoch'; break;
    case 'einer': setze(wer(), spuren[0], s, k); weg_ = spuren[1]; if (Math.random() < schwer) { setze('tief', spuren[1], s); art = 'tief'; } break;
    case 'zwei': setze(wer(), spuren[0], s, k); setze(wer(), spuren[1], s, k); weg_ = spuren[2]; break;
    case 'tief': setze('tief', spuren[0], s); setze('tief', spuren[1], s); if (Math.random() < .5) setze('tief', spuren[2], s); weg_ = spuren[0]; art = 'tief'; break;
    case 'leiter': { const k2 = Math.min(k, 1.2); setze('fahrer', -1, s, k2, { traegt: 1 }); setze('fahrer', 1, s, k2, { traegt: -1 }); setze('hoch', 0, s, k2, { leiter: true }); weg_ = 0; art = 'hoch'; break; }
    case 'schranke': setze('hoch', spuren[0], s); setze(wer(), spuren[1], s, k); weg_ = spuren[0]; art = 'hoch'; break;
    case 'kolonne': case 'kolonnen2': {
      const n = 3 + (Math.random() * 2 | 0), k2 = Math.min(k, 1.25); extra = (n - 1) * 2.5 / k2;
      for (const l of sorte === 'kolonne' ? [spuren[0]] : [spuren[0], spuren[1]]) for (let i = 0; i < n; i++) setze(gruppe, l, s + i * 2.5 / k2, k2, { lang: 2.6 });
      weg_ = spuren[2]; if (sorte === 'kolonne' && Math.random() < schwer) setze('tief', spuren[1], s + extra * .5); break;
    }
    case 'mix': setze(wer(), spuren[0], s, k); setze('tief', spuren[1], s); setze(Math.random() < .5 ? 'fahrer' : 'hoch', spuren[2], s, 1); weg_ = spuren[1]; art = 'tief'; break;
    case 'dreifach': setze('hoch', spuren[0], s); setze('tief', spuren[1], s); setze(wer(), spuren[2], s, k); weg_ = spuren[Math.random() * 2 | 0]; art = weg_ === spuren[0] ? 'hoch' : 'tief'; break;
    case 'wechsler': { const [a, b] = Math.random() < .5 ? [0, wahl([-1, 1])] : [wahl([-1, 1]), 0]; setze(wer(), b, s, k, { von: a }); weg_ = [-1, 0, 1].find(l => l !== b && l !== a); break; }
  }
  // Tauben zeigen den sicheren Weg
  if (Math.random() < .86) {
    if (art === 'tief') { const w = v * .33; for (let i = -2; i <= 2; i++) vogel.push({ s: s + i * w * .5, x: weg_ * SPUR, y: 2.1 - i * i * .32, ph: rnd(0, 6), los: 0 }); legeTauben(weg_, s - luecke * .55, s - w * 1.3); }
    else if (art === 'hoch') legeTauben(weg_, s - 5.7, s + 2, .42);
    else legeTauben(weg_, s - luecke * .4, s + Math.max(2, extra));
  }
  const mitte = s + extra + luecke * .5;
  if (s > limeBei) { extras.push({ art: 'lime', s: mitte, x: weg_ * SPUR, netz: extraNetz('lime') }); limeBei = s + rnd(420, 620); }
  else if (s > kukiBei) { extras.push({ art: 'kuki', s: mitte, x: weg_ * SPUR, netz: extraNetz('kuki') }); kukiBei = s + rnd(420, 620); }
  else if (s > brotBei) { extras.push({ art: 'brot', s: mitte, x: weg_ * SPUR, netz: extraNetz('brot') }); brotBei = s + rnd(300, 460); }
  letzterWeg = weg_; reihe++; naechsteReihe = s + extra + luecke;
}
function extraNetz(a) {
  return hole('x' + a, () => {
    const g = new THREE.Group(), m = a === 'lime' ? limeScooter() : a === 'kuki' ? kukiScooter() : broetchen(); g.add(m);
    const r = leuchtring(a === 'lime' ? '#4be000' : a === 'kuki' ? '#ff6a00' : '#ffe08a'); r.position.y = .12; g.add(r); g.dreher = m; return g;
  });
}
const grundTempo = s => 13 + 14 * (1 - Math.exp(-s / 1500));

// ---------- Ablauf ----------
function leeren() { for (const o of [...hindernisse, ...extras]) weg(o); hindernisse = []; extras = []; vogel = []; federDaten = []; }
function zeige(id) { for (const i of ['menue', 'pause', 'ende']) $(i).hidden = i !== id; $('hud').hidden = id === 'menue' || id === 'ende'; }
function zurueck() {
  leeren(); dist = 0; punkte = 0; tauben = 0; tempo = 0; naechsteReihe = 34; reihe = 0; letzterWeg = 1; limeBei = 95; kukiBei = 210; brotBei = 290; fahrt = 'lime';
  p = neuerSpieler(); limeZeit = brotZeit = schutz = stolpern = wackeln = combo = comboZeit = todT = 0; gurrIn = .4; gurrT = 9; blaseZeit = 0;
  haeuser.forEach((g, i) => g.userData.s = -14 + (i % 15) * 10 + (i >= 15 ? 5 : 0)); req.forEach((g, i) => g.userData.s = -8 + (i % 13) * 11 + (i >= 13 ? 5.5 : 0)); bahn.userData.s = 165;
  steigAb();
}
function menue() {
  zurueck(); modus = 'menue'; zeige('menue'); Ton.motor(0, 0, 100);
  const b = speicher.hol('rekord', 0); $('rekord').hidden = !b; $('rekord').textContent = 'Dein Rekord: ' + b.toLocaleString('de-DE') + ' Punkte';
}
function los() { Ton.start(); zurueck(); modus = 'lauf'; tempo = 9; if (speicher.hol('runden', 0) < 2) { tipps = true; tippGezeigt = []; } blick = Math.max(blick, .01); zeige(''); gurrIn = .15; }
function pause() { if (modus !== 'lauf') return; modus = 'pause'; zeige('pause'); Ton.halt(); }
function weiter() { if (modus !== 'pause') return; Ton.start(); modus = 'lauf'; zeige(''); letzte = performance.now(); }
function rufe(t) { const r = $('ruf'); r.textContent = t; r.classList.remove('an'); void r.offsetWidth; r.classList.add('an'); }

function crash(o) {
  modus = 'tot'; todT = 0; wackeln = .5; steigAb(); Ton.crash(); Ton.motor(0, 0, 100); federWolke(p.x, p.y + .8, 0, 26);
  const f = o.typ === 'fahrer' ? FAHRER[o.v].name : null, tk = o.typ === 'kind';
  $('eTitel').textContent = tk ? 'Ins Taubenkind gerannt' : f ? 'Vom ' + f + ' erwischt' : o.typ === 'tief' ? 'Über Scooter gestolpert' : 'Kopf nicht eingezogen';
  $('eText').textContent = tk ? wahl(['Zwei Dickköpfe, ein Radweg.', 'Es hat doch gegurrt!', 'Da flogen die Federn.']) : f ? wahl(['Der kam mit 80 Sachen über den Radweg.', 'Doppelmotor schlägt Taubenmütze.', 'Nicht mal geklingelt hat der.']) : o.typ === 'tief' ? 'Wer parkt die denn so?' : wahl(['Tauben ducken sich da einfach drunter durch.', 'Runter wischen hilft.']);
  if (f || tk) { blaseTex(tk ? grrTex : wahl(eyTex), o.x, 2.75, -(o.s - dist) * o.k, 2); }
  const alt = speicher.hol('rekord', 0), pt = Math.floor(punkte), neu = pt > alt; if (neu) speicher.setz('rekord', pt);
  speicher.setz('runden', speicher.hol('runden', 0) + 1);
  $('eP').textContent = pt.toLocaleString('de-DE'); $('eT').textContent = tauben; $('neu').hidden = !neu;
}
function federWolke(x, y, z, n) { for (let i = 0; i < n && federDaten.length < 90; i++) federDaten.push({ x, y, z, vx: rnd(-2.6, 2.6), vy: rnd(1, 4.5), vz: rnd(-2, 2), r: rnd(0, 6), l: rnd(.7, 1.6) }); }
function blaseTex(t, x, y, z, d) { blase.material.map = t; blase.userData = { x, y, z, fest: x !== null }; blaseZeit = d; }

// ---------- Steuerung ----------
function lenke(d) {
  if (modus !== 'lauf') return; const z = p.spur + d; if (z < -1 || z > 1) return;
  // Steht nebenan gerade jemand, prallt das Kind ab statt sofort zu verlieren
  if (!limeZeit && !schutz) for (const o of hindernisse) if (fest(o) && !o.weg && o.spur === z) {
    const r = (o.s - dist) * o.k; if (Math.abs(r) < o.lang / 2 + .35) { if (stolpern > 0) return crash(o); stolpern = 4; wackeln = .25; p.x += d * .55; Ton.rempler(); rufe('Vorsicht!'); return; }
  }
  p.spur = z;
}
function springe() { if (modus !== 'lauf') return; if (p.y <= 0) { p.vy = SPRUNG; p.y = .001; p.rutsch = 0; p.wunsch = 0; Ton.sprung(); } else p.wunsch = .16; }
function ducke() { if (modus !== 'lauf') return; if (p.y > 0) p.vy = Math.min(p.vy, -17); p.rutsch = .62; Ton.ducken(); }
addEventListener('keydown', e => {
  const k = e.key.toLowerCase();
  if (['arrowleft', 'arrowright', 'arrowup', 'arrowdown', ' '].includes(k) && !(k === ' ' && e.target.tagName === 'BUTTON' && modus !== 'lauf')) e.preventDefault();
  if (e.repeat) return;
  if (k === 'arrowleft' || k === 'a') lenke(-1); else if (k === 'arrowright' || k === 'd') lenke(1);
  else if (k === 'arrowup' || k === 'w' || k === ' ') { if (modus === 'lauf') springe(); else if (k === ' ' && e.target.tagName !== 'BUTTON') { if (modus === 'pause') weiter(); else if (modus === 'menue' || !$('ende').hidden) los(); } }
  else if (k === 'arrowdown' || k === 's') ducke();
  else if (k === 'p' || k === 'escape') modus === 'pause' ? weiter() : pause();
  else if (k === 'm') tonSchalter();
});
let finger = null;
$('spiel').addEventListener('pointerdown', e => { finger = { id: e.pointerId, x: e.clientX, y: e.clientY }; });
addEventListener('pointermove', e => {
  if (!finger || finger.id !== e.pointerId) return; const dx = e.clientX - finger.x, dy = e.clientY - finger.y;
  if (Math.max(Math.abs(dx), Math.abs(dy)) < 26) return;
  if (Math.abs(dx) > Math.abs(dy)) lenke(Math.sign(dx)); else dy < 0 ? springe() : ducke();
  finger = null;    // eine Bewegung je Wisch
});
for (const t of ['pointerup', 'pointercancel']) addEventListener(t, () => finger = null);
document.addEventListener('touchmove', e => e.preventDefault(), { passive: false });
document.addEventListener('visibilitychange', () => { if (document.hidden) { pause(); Ton.halt(); } else if (modus !== 'pause') Ton.weiter(); });
addEventListener('blur', pause);
function tonSchalter() { const an = !Ton.an; Ton.schalte(an); speicher.setz('ton', an); tonBild(); }
function tonBild() { $('tonAn').style.display = Ton.an ? '' : 'none'; $('tonAus').style.display = Ton.an ? 'none' : ''; }
$('bLos').onclick = $('bNochmal').onclick = e => { e.currentTarget.blur(); los(); };
$('bWeiter').onclick = e => { e.currentTarget.blur(); weiter(); }; $('bMenue').onclick = menue;
$('bPause').onclick = e => { e.currentTarget.blur(); pause(); }; $('bTon').onclick = e => { e.currentTarget.blur(); tonSchalter(); };

// ---------- Ein Rechenschritt ----------
function schritt(dt) {
  const ziel = grundTempo(dist) * (limeZeit > 0 ? ROLLER[fahrt].tempo : 1) * (stolpern > 3.4 ? .8 : 1);
  tempo = ziehe(tempo, ziel, 2.2, dt); dist += tempo * dt; punkte += tempo * dt * (limeZeit > 0 ? ROLLER[fahrt].mal : 1);
  while (naechsteReihe < dist + SICHT) naechste();

  // Kind
  const vx = p.x; p.x = ziehe(p.x, p.spur * SPUR, 15, dt); p.dx = ziehe(p.dx, (p.x - vx) / dt, 18, dt);
  if (p.y > 0) { p.vy -= SCHWER * dt; p.y += p.vy * dt; if (p.y <= 0) { p.y = 0; p.vy = 0; if (p.wunsch > 0) springe(); } }
  p.wunsch = Math.max(0, p.wunsch - dt); p.rutsch = Math.max(0, p.rutsch - (p.y > 0 ? 0 : dt)); p.lauf += tempo * dt;
  if (limeZeit > 0) { limeZeit -= dt; if (limeZeit <= 0) { steigAb(); schutz = ROLLER[fahrt].schutz; Ton.rempler(); } }
  brotZeit = Math.max(0, brotZeit - dt); schutz = Math.max(0, schutz - dt); stolpern = Math.max(0, stolpern - dt); comboZeit -= dt; if (comboZeit < 0) combo = 0;

  // Hindernisse
  let nah = 0, hoehe = 200;
  for (let i = hindernisse.length - 1; i >= 0; i--) {
    const o = hindernisse[i], r = (o.s - dist) * o.k;
    if (o.weg) { o.t += dt; if (o.t > 1.6) { weg(o); hindernisse.splice(i, 1); } continue; }
    if (o.von !== undefined) { const q = Math.min(1, Math.max(0, (46 - r) / 20)); o.x = (o.von + (o.spur - o.von) * q * q * (3 - 2 * q)) * SPUR; o.neig = q > 0 && q < 1 ? (o.spur - o.von) * .3 : 0; }
    if (r < -12) { weg(o); hindernisse.splice(i, 1); continue; }
    if (o.typ === 'fahrer') { const n = Math.max(0, 1 - Math.abs(r) / 15); if (n > nah) { nah = n; hoehe = r > 0 ? 270 : 190; } }
    if (o.typ === 'kind' && !o.gegurrt && r < 15) { o.gegurrt = true; Ton.gurr(.45, 1.12 + o.v * .1); }
    if (Math.abs(r) < o.lang / 2 + .22 && Math.abs(o.x - p.x) < (fest(o) ? .82 : 1.05)) {
      const trifft = o.typ === 'tief' ? p.y < .55 : o.typ === 'hoch' ? !(p.rutsch > 0 && p.y < .3) : true;
      if (!trifft) continue;
      if (limeZeit > 0) { o.weg = true; o.t = 0; o.z = -r; o.fx = (o.x >= p.x ? 1 : -1) * rnd(4, 9); punkte += 50; if (o.typ === 'kind') { Ton.gurr(.7, 1.3); federWolke(o.x, 1, -r, 9); } else { wackeln = .18; Ton.ramm(); federWolke(o.x, 1, -r, 3); } if (Math.random() < .4) rufe('+50'); }
      else if (!schutz) return crash(o);
    }
  }
  Ton.motor(limeZeit > 0 ? 1 : 0, nah * nah, hoehe);

  // Tauben einsammeln
  const sog = brotZeit > 0 ? 9 : limeZeit > 0 ? ROLLER[fahrt].sog : 0;
  for (let i = vogel.length - 1; i >= 0; i--) {
    const v = vogel[i], z = -(v.s - dist);
    if (v.los) { v.los += dt; if (v.los > .55) vogel.splice(i, 1); continue; }
    if (z > 7) { vogel.splice(i, 1); continue; }
    if (sog && z > -sog * 1.6 && z < 2) { v.x = ziehe(v.x, p.x, 11, dt); v.y = ziehe(v.y, p.y + .6, 11, dt); }
    if (Math.abs(z) < .85 && Math.abs(v.x - p.x) < .95 && Math.abs(v.y - (p.y + .6)) < 1.05) {
      v.los = .001; v.z = z; v.dir = tauben % 2 ? 1 : -1; tauben++; punkte += 5; Ton.taube(combo++); comboZeit = .6; federWolke(v.x, v.y, z, 2);
      if (tauben % 50 === 0) rufe(tauben + ' Tauben!');
    }
  }
  for (let i = extras.length - 1; i >= 0; i--) {
    const x = extras[i], z = -(x.s - dist);
    if (z > 6) { weg(x); extras.splice(i, 1); continue; }
    if (Math.abs(z) < 1 && Math.abs(x.x - p.x) < 1.15 && p.y < 2) {
      weg(x); extras.splice(i, 1); Ton.kraft();
      if (ROLLER[x.art]) { steigAb(); fahrt = x.art; limeZeit = ROLLER[fahrt].dauer; kind[fahrt].visible = true; rufe(ROLLER[fahrt].name + '!'); } else { brotZeit = BROT_DAUER; rufe('Brötchen!'); }
    }
  }
  // Tipps nur in den ersten Runden
  if (tipps && reihe) for (let i = 0; i < 3; i++) if (!tippGezeigt[i] && dist > tippBei[i]) { tippGezeigt[i] = true; rufe(['Ausweichen!', 'Springen!', 'Ducken!'][i]); }
}
let tipps = false, tippGezeigt = [], tippBei = [8, 36, 56];

// ---------- Bild ----------
const _m = new THREE.Matrix4(), _q = new THREE.Quaternion(), _e = new THREE.Euler(), _p = new THREE.Vector3(), _s = new THREE.Vector3(), _f = new THREE.Matrix4(), _l = new THREE.Vector3();
let nVogel = 0;
// schlag: Winkel der Flügel, null heißt angelegt
function maleTaube(x, y, z, ry, gr, schlag, neig = 0) {
  if (nVogel >= MAX_VOGEL) return;
  _m.compose(_p.set(x, y, z), _q.setFromEuler(_e.set(neig, ry, 0, 'YXZ')), _s.set(gr, gr, gr)); taubenNetze[0].setMatrixAt(nVogel, _m);
  for (const s of [-1, 1]) {
    if (schlag === null) { _f.makeRotationFromEuler(_e.set(s * 1.25, s * 1.42, 0, 'YXZ')).scale(_s.set(.85, 1, .85)); _f.setPosition(s * .175, .05, .12); }
    else { _f.makeRotationZ(s * schlag); _f.setPosition(s * .13, .09, -.02); }
    _f.premultiply(_m); taubenNetze[s < 0 ? 1 : 2].setMatrixAt(nVogel, _f); }
  nVogel++;
}
function male(dt) {
  zeit += dt; nVogel = 0;
  if (wackeln > 0) wackeln -= dt;
  // Gurren
  if (modus !== 'pause') { gurrT += dt; gurrIn -= dt; blaseZeit -= dt; }
  if (gurrIn <= 0 && modus !== 'tot' && modus !== 'pause') { gurrIn = modus === 'menue' ? 2.6 : rnd(1.5, 2.7); gurrT = 0; Ton.gurr(); blaseTex(wahl(blasenTex), null, 0, 0, .95); }
  const g = gurrT < .95 ? Math.abs(Math.sin(gurrT * 9)) * (1 - gurrT * .4) : 0;

  // Boden, Häuser, Deko
  boden.material.map.offset.y = (dist / 14.4) % 1; wege[0].material.map.offset.y = (dist / 2.5) % 1;
  for (const h of haeuser) { const u = h.userData; if (u.s < dist - 18) { u.s += 150; hausWechsel(h, (Math.random() * hausTypen.length) | 0); } h.position.z = -(u.s - dist); }
  for (const r of req) { const u = r.userData; if (u.s < dist - 12) { u.s += 143; reqWechsel(r); } r.position.z = -(u.s - dist); }
  if (bahn.userData.s < dist - 14) bahn.userData.s = dist + rnd(260, 420);
  bahn.position.z = -(bahn.userData.s - dist); bahn.zug.position.x = 30 - ((zeit * 9) % 60); bahn.visible = bahn.position.z > -150;
  kurve.bx.value = ruhig ? 0 : Math.sin(dist * .0045) * .0011 * Math.min(1, dist / 80);
  himmelNetz.position.x = kamera.position.x * .8 - Math.sin(dist * .0045) * 10 * Math.min(1, dist / 80);

  for (const o of hindernisse) {
    const n = o.netz;
    if (o.typ === 'kind') {
      const t = n.userData.teile;
      if (o.weg) {       // Taubenkinder werden nicht umgefahren, sie flattern davon
        const q = Math.sin(zeit * 34) * .6; n.position.set(o.x + o.fx * o.t * .7, 5.5 * o.t, o.z - (tempo * .75) * o.t); n.rotation.set(0, o.fx * .15, 0);
        t.armL.rotation.set(0, 0, -1.5 - q); t.armR.rotation.set(0, 0, 1.5 + q); t.beinL.rotation.x = .5; t.beinR.rotation.x = .8; continue;
      }
      const s = Math.sin(zeit * 13 + o.phase), c = Math.cos(zeit * 13 + o.phase), g2 = Math.max(0, Math.sin(zeit * 9 + o.phase * 3));
      n.position.set(o.x, 0, -(o.s - dist) * o.k); n.rotation.z = o.neig || 0;
      t.koerper.position.y = Math.abs(c) * .08; t.koerper.rotation.x = .16; t.beinL.rotation.x = s * 1.1; t.beinR.rotation.x = -s * 1.1;
      t.armL.rotation.set(.4, 0, -1.15 - c * .45); t.armR.rotation.set(.4, 0, 1.15 + c * .45); t.kopf.position.z = Math.max(-.6, c) * .08; t.kopf.rotation.x = -.12; t.mund.scale.set(1 + g2 * .5, .35 + g2 * 1.5, 1);
      continue;
    }
    if (o.weg) { n.position.set(o.x + o.fx * o.t, 9 * o.t - 11 * o.t * o.t + .3, o.z - 11 * o.t); n.rotation.set(o.t * 7, o.t * 5, o.t * 8); continue; }
    n.position.set(o.leiter ? 0 : o.x, 0, -(o.s - dist) * o.k);
    if (o.typ === 'fahrer') { n.position.y = Math.abs(Math.sin(zeit * 11 + o.phase)) * .025; n.rotation.z = (o.neig || 0) + Math.sin(zeit * 2.4 + o.phase) * .045; }
  }
  for (const x of extras) { x.netz.position.set(x.x, 0, -(x.s - dist)); x.netz.dreher.rotation.y = zeit * 2.2; x.netz.dreher.position.y = (ROLLER[x.art] ? .3 : .95) + Math.sin(zeit * 4) * .1; x.netz.children[1].scale.setScalar(1 + Math.sin(zeit * 6) * .08); }
  for (const v of vogel) {
    if (v.los) { const t = v.los / .55; maleTaube(v.x + v.dir * t * 1.5, v.y + t * 3.4, v.z - t * 2, Math.PI + v.dir * .5, 1.35 * (1 - t * .6), Math.sin(zeit * 45) * .9, -.5); }
    else maleTaube(v.x, v.y + Math.sin(zeit * 5 + v.ph) * .07, -(v.s - dist), Math.sin(zeit * 1.7 + v.ph) * .7, 1.4, Math.sin(zeit * 17 + v.ph) * .75 + .15);
  }

  kindPose(dt, g);
  // Schwarm: je 20 Tauben fliegt eine mit
  if (modus === 'lauf' || modus === 'pause') for (let i = 0; i < Math.min(4, (tauben / 20) | 0); i++) { const s = i % 2 ? 1 : -1, r = i >> 1; maleTaube(p.x - p.dx * .03 + s * (.8 + r * .3) + Math.sin(zeit * 1.9 + i) * .06, .8 + r * .42 + p.y * .8 + Math.sin(zeit * 3 + i * 2) * .08, .45 + r * .35, Math.PI, .58, Math.sin(zeit * 20 + i) * .8, -.1); }
  if (modus === 'tot') for (let i = 0; i < 3; i++) { const a = zeit * 4 + i * 2.09; maleTaube(p.x + Math.cos(a) * .75, 1.45, .5 + Math.sin(a) * .5, -a, .75, Math.sin(zeit * 26 + i) * .8); }
  if (modus === 'menue') menueTauben.forEach(([x, z, r], i) => { const pick = Math.max(0, Math.sin(zeit * 2.3 + i * 2.1)) ** 3; maleTaube(x, .235 - pick * .02, z, r + Math.sin(zeit * .7 + i) * .3, .78, null, pick * .75); });
  for (const n of taubenNetze) { n.count = nVogel; n.instanceMatrix.needsUpdate = true; }

  // Federn und Fahrtwind
  let nf = 0;
  for (let i = federDaten.length - 1; i >= 0; i--) {
    const f = federDaten[i]; f.l -= dt; if (f.l <= 0) { federDaten.splice(i, 1); continue; }
    f.vy = Math.max(f.vy - 7 * dt, -.8); f.x += f.vx * dt; f.y += f.vy * dt; f.z += (f.vz + (modus === 'lauf' ? tempo * .7 : 0)) * dt; f.r += dt * 4;
    _m.compose(_p.set(f.x, Math.max(.05, f.y), f.z), _q.setFromEuler(_e.set(f.r, f.r * .7, f.r * 1.3)), _s.setScalar(Math.min(1, f.l * 2))); federn.setMatrixAt(nf++, _m);
  }
  federn.count = nf; federn.instanceMatrix.needsUpdate = true;
  striche.visible = limeZeit > 0 && !ruhig;
  if (striche.visible) { striche.liste.forEach((s, i) => { if (modus === 'lauf') s.z += tempo * 2.2 * dt; if (s.z > 8) s.z = rnd(-60, -40); _m.makeTranslation(s.x, s.y, s.z); striche.setMatrixAt(i, _m); }); striche.instanceMatrix.needsUpdate = true; }

  // Kamera: im Menü von vorn auf das Kind, im Lauf dahinter
  if (modus === 'menue') blick = ziehe(blick, 0, 6, dt); else blick = Math.min(1, blick + dt * 1.6);
  const q = blick * blick * (3 - 2 * blick), hoch = kamera.aspect < 1, w = wackeln > 0 && !ruhig ? wackeln * .5 : 0;
  const mx = hoch ? 0 : -1.05 * Math.min(1.25, kamera.aspect / 1.5), L = (a, b) => a + (b - a) * q;
  kamera.position.set(L(mx, p.x * .68) + rnd(-w, w), L(1.25, 4.25 + p.y * .22) + rnd(-w, w), L(hoch ? 3.5 : 3.3, hoch ? 6.6 : 6.3));
  _l.set(L(mx, p.x * .8), L(hoch ? .74 : .86, 1.15 + p.y * .2), L(0, -5.5)); kamera.lookAt(_l);

  // Beim Turbo weitet sich das Bild
  const extraWinkel = ziehe(kamera.userData.w || 0, limeZeit > 0 && fahrt === 'kuki' && !ruhig ? 13 : 0, 4, dt);
  if (Math.abs(extraWinkel - (kamera.userData.w || 0)) > .001) { kamera.userData.w = extraWinkel; kamera.fov = grundWinkel + extraWinkel; kamera.updateProjectionMatrix(); }
  blase.visible = blaseZeit > 0;
  if (blase.visible) {
    const u = blase.userData, auf = Math.min(1, blaseZeit * 6), gr = (modus === 'menue' ? .72 : 1.15) * auf;
    if (u.fest) { blase.position.set(u.x, u.y, u.z); blase.scale.set(2.1, 1.05, 1); } else { blase.position.set(p.x + (modus === 'menue' ? .5 : .95), p.y + (modus === 'menue' ? 1.68 : 2.05), .1); blase.scale.set(gr, gr / 2, 1); }
  }
  maler.render(szene, kamera);
}
const menueTauben = [[-.72, .55, .6], [.78, .35, -.8], [-1.15, -.5, 1.6], [1.25, -.9, -.4], [-.45, -1.5, 2.6], [.55, 1.05, -2.4], [-1.9, -1.8, .3], [2, -2.2, 1]];

function kindPose(dt, gurr) {
  const k = kind, lauf = modus === 'lauf' || modus === 'pause', lime = limeZeit > 0, t = p.lauf * 1.05, s = Math.sin(t), c = Math.cos(t), luft = p.y > .02, duck = p.rutsch > 0 && !luft;
  const R = (g, x, y = 0, z = 0) => { const r = 1 - Math.exp(-22 * dt); g.rotation.x += (x - g.rotation.x) * r; g.rotation.y += (y - g.rotation.y) * r; g.rotation.z += (z - g.rotation.z) * r; };
  k.wurzel.position.set(p.x, p.y, 0); k.wurzel.rotation.z = -p.dx * .022;
  k.dreh.rotation.y = lauf || modus === 'tot' ? ziehe(k.dreh.rotation.y, Math.PI, 9, dt) : 0;
  k.wurzel.visible = !(schutz > 0 && modus === 'lauf' && (zeit * 14 | 0) % 2);
  let ky = 0, stauch = 1, kx = 0;
  // Beim Gurren bläht sich der Kopf auf, der Mund geht auf
  k.mund.scale.set(1 + gurr * .5, .35 + gurr * 1.5, 1); k.kopf.scale.set(1 + gurr * .07, 1 - gurr * .02, 1 + gurr * .05);
  if (modus === 'tot') {
    todT += dt; const q = Math.min(1, todT * 2.6); kx = -1.45 * q; ky = Math.sin(q * Math.PI) * .7 + .16 * q; k.wurzel.position.z = q * .9; k.wurzel.position.y = Math.max(0, p.y * (1 - q));
    R(k.armL, -.4, 0, -1.4); R(k.armR, -.4, 0, 1.4); R(k.beinL, -.5, 0, -.3); R(k.beinR, -.2, 0, .3); R(k.kopf, .1);
  } else if (!lauf) {
    R(k.armL, .25, 0, -.45 - gurr * .7); R(k.armR, .25, 0, .45 + gurr * .7); R(k.beinL, 0, 0, -.05); R(k.beinR, 0, 0, .05);
    R(k.kopf, -.1 + gurr * .16, Math.sin(zeit * .9) * .22, Math.sin(zeit * 1.3) * .08); ky = Math.abs(Math.sin(zeit * 2.2)) * .015;
  } else if (lime) {
    ky = duck ? .1 : .33; kx = duck ? .5 : .1; stauch = duck ? .72 : 1;
    R(k.armL, -1.22 - kx * .3, 0, .12); R(k.armR, -1.22 - kx * .3, 0, -.12); R(k.beinL, luft ? -.5 : -.22); R(k.beinR, luft ? .3 : .24); R(k.kopf, -.12 - kx * .4);
  } else if (luft) { R(k.armL, .1, 0, -1.65 + Math.sin(zeit * 32) * .55); R(k.armR, .1, 0, 1.65 - Math.sin(zeit * 32) * .55); R(k.beinL, -.95); R(k.beinR, .75); R(k.kopf, -.2); kx = .16; }
  else if (duck) { kx = 1.22; ky = .06; stauch = .92; R(k.armL, 1.1, 0, -.35); R(k.armR, 1.1, 0, .35); R(k.beinL, .35 + s * .2); R(k.beinR, .35 - s * .2); R(k.kopf, -1.05); }
  else {                                          // Rennen mit Flügelarmen, Kopf ruckt wie bei einer Taube
    ky = Math.abs(c) * .075; kx = .2; R(k.beinL, s * 1.15); R(k.beinR, -s * 1.15); R(k.armL, .75 - s * .2, 0, -.75 - c * .3); R(k.armR, .75 + s * .2, 0, .75 + c * .3); R(k.kopf, -.12);
  }
  k.kopf.position.z = lauf && !lime && !duck && !luft ? Math.max(-.6, Math.sin(t * 2)) * .075 : ziehe(k.kopf.position.z, 0, 12, dt);
  k.koerper.position.y = ziehe(k.koerper.position.y, ky, 26, dt); k.koerper.rotation.x = ziehe(k.koerper.rotation.x, kx, modus === 'tot' ? 30 : 20, dt); k.koerper.scale.y = ziehe(k.koerper.scale.y, stauch, 20, dt);
}

let hudAlt = '';
function anzeige() {
  const h = Math.floor(punkte) + '|' + tauben; if (h !== hudAlt) { hudAlt = h; $('punkte').textContent = Math.floor(punkte).toLocaleString('de-DE'); $('tz').textContent = tauben; }
  const an = modus === 'lauf' || modus === 'pause';
  for (const [id, z, d] of [['kLime', limeZeit, ROLLER[fahrt].dauer], ['kBrot', brotZeit, BROT_DAUER]]) { const e = $(id); e.hidden = !an || z <= 0; if (id === 'kLime' && e.dataset.r !== fahrt) { e.dataset.r = fahrt; e.lastElementChild.textContent = ROLLER[fahrt].name; e.firstElementChild.style.background = ROLLER[fahrt].farbe; } if (z > 0) e.firstElementChild.style.transform = `scaleX(${z / d})`; }
}

let letzte = 0, langsam = 0, bilder = 0;
function schleife(jetzt) {
  requestAnimationFrame(schleife);
  const roh = (jetzt - letzte) / 1000; letzte = jetzt; const dt = Math.min(.1, Math.max(.001, roh));
  if (modus === 'lauf') { let r = dt; while (r > 0 && modus === 'lauf') { const d = Math.min(r, 1 / 90); schritt(d); r -= d; } if (Ton.an) Ton.beat(limeZeit > 0); }
  male(modus === 'pause' ? .0001 : dt); anzeige();
  if (modus === 'tot' && todT > 1.35 && $('ende').hidden) { zeige('ende'); }
  // Ruckelt es, wird das Bild etwas gröber gerechnet
  if (modus === 'lauf' && roh < .2) { bilder++; if (roh > .024) langsam++; if (bilder > 90) { if (langsam > 50 && dichte > .8) { dichte = Math.max(.8, dichte * .8); passeAn(); } bilder = langsam = 0; } }
}

function hilfeText() {
  const tast = matchMedia('(hover:hover) and (pointer:fine)').matches;
  $('hilfe').innerHTML = (tast ? [['← →', 'Spur wechseln'], ['↑ oder Leertaste', 'springen'], ['↓', 'ducken'], ['P, M', 'Pause, Ton']] : [['Seitlich wischen', 'Spur wechseln'], ['Hoch wischen', 'springen'], ['Runter wischen', 'ducken']]).map(([a, b]) => `<dt>${a}</dt><dd>${b}</dd>`).join('');
}
async function beginne(alt) {
  hilfeText(); Ton.an = speicher.hol('ton', true); tonBild();
  if (!window.THREE) { $('fehler').textContent = 'Die 3D-Bibliothek konnte nicht geladen werden. Prüf kurz dein Internet und lade die Seite neu.'; $('fehler').hidden = false; return; }
  // Schriften werden auch auf Schilder und Sprechblasen gemalt
  try { await Promise.race([Promise.all([document.fonts.load('40px "Bowlby One"'), document.fonts.load('700 40px "Barlow Semi Condensed"')]), new Promise(r => setTimeout(r, 2500))]); } catch {}
  try { aufbau(); } catch (e) { console.error(e); $('fehler').textContent = 'Dein Browser kann hier kein 3D anzeigen (WebGL fehlt). Versuch es mit einem anderen Browser.'; $('fehler').hidden = false; return; }
  menue();
  if (alt && alt.dist > 0) { zurueck(); modus = 'lauf'; dist = alt.dist; punkte = alt.punkte; tauben = alt.tauben; naechsteReihe = dist + 40; reihe = 3; tippGezeigt = [1, 1, 1]; limeBei = dist + 150; kukiBei = dist + 200; brotBei = dist + 250; blick = 1; pause(); }
  letzte = performance.now(); requestAnimationFrame(schleife);
}
const hot = window.claude && window.claude.hot;
if (hot && hot.snapshot) hot.snapshot(() => modus === 'lauf' || modus === 'pause' ? { dist, punkte, tauben } : {});
if (hot && hot.ready) hot.ready(beginne); else beginne((hot && hot.data) || {});
