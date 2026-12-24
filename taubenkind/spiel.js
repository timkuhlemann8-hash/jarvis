// Spielablauf. Das Kind bleibt bei z = 0 stehen, die Welt läuft auf es zu.
// Jedes Hindernis hat eine Strecke s, an der es das Kind trifft. Mit k > 1 kommt es
// entgegen: Es ist weiter weg gezeichnet, trifft aber trotzdem genau bei s ein.
const $ = i => document.getElementById(i);
const SPUR = 2.3, SICHT = 150, SCHWER = 26, SPRUNG = 9.6;
const ruhig = matchMedia('(prefers-reduced-motion:reduce)').matches;
const rnd = (a, b) => a + Math.random() * (b - a), wahl = a => a[(Math.random() * a.length) | 0];
const mische = a => { for (let i = a.length - 1; i > 0; i--) { const j = (Math.random() * (i + 1)) | 0; [a[i], a[j]] = [a[j], a[i]]; } return a; };
const ziehe = (a, b, rate, dt) => a + (b - a) * (1 - Math.exp(-rate * dt));
const speicher = {
  hol(k, d) { try { const v = localStorage.getItem('taubenkind.' + k); return v === null ? d : JSON.parse(v); } catch { return d; } },
  setz(k, v) { try { localStorage.setItem('taubenkind.' + k, JSON.stringify(v)); } catch {} },
};

let szene, kamera, maler, kind, sonne, himmelsLicht, himmelNetz, blase, blasenTex, eyTex, grrTex, schreiTex;
let hausTypen, reqTypen, taubenNetze, federn, federDaten = [], striche;
let modus = 'menue', dist = 0, punkte = 0, tauben = 0, tempo = 0, zeit = 0, naechsteReihe, reihe, letzterWeg, kraftBei, stadtBei, kraftNr, rauschStufe, reihenEnde;
let hindernisse = [], vogel = [], extras = [], vorrat = {};
let p, fahrt, limeZeit, brotZeit, schutz, stolpern, wackeln, gurrIn, gurrT, blaseZeit, combo, comboZeit, todT, blick = 0;
// Was die beiden Roller können. limeZeit zählt für den, der gerade gefahren wird.
const ROLLER = {
  lime: { name: 'Lime-Scooter', dauer: 9, tempo: 1.3, mal: 2, sog: 4, schutz: 1.5, farbe: '#4be000' },
  kuki: { name: 'KuKirin Turbo', dauer: 8, tempo: 1.6, mal: 3, sog: 9, schutz: 2.2, farbe: '#ff8a2b' },
  dual: { name: 'Dualtron Blitz', dauer: 9, tempo: 1.35, mal: 3, sog: 6, schutz: 2, farbe: '#5fd6ff' },
};
const steigAb = () => { limeZeit = 0; for (const k in ROLLER) kind[k].visible = false; };
const fest = o => o.typ === 'fahrer' || o.typ === 'kind';   // nur ausweichen hilft
const BROT_DAUER = 10, RAUSCH_DAUER = 10, MAX_VOGEL = 320, MAX_FEDER = 320;
// Kombo: Tauben, knappe Ausweicher und Kurven zählen hoch, je 4 gibt es eine Stufe (höchstens mal 50)
let kombo, komboZeit, besteKombo, taurin, rauschZeit, zeitlupe = 0, gerade, geradePhi, wechselAlter, vorher, rekordAlt, rekordDa, meile;
let rausch = 0, rolle = 0, stoss = 0;   // weiche Werte nur fürs Bild
const MAX_MULTI = 50;
const multi = () => Math.min(MAX_MULTI, 1 + (kombo / 4 | 0));
const stufe = () => Math.min(8, Math.ceil(multi() / 4));      // für Musik und Farbe
const kurz = n => n < 1e6 ? Math.floor(n).toLocaleString('de-DE') : (n / (n < 1e9 ? 1e6 : 1e9)).toLocaleString('de-DE', { maximumSignificantDigits: 4, minimumSignificantDigits: 4 }) + (n < 1e9 ? ' Mio.' : ' Mrd.');
const mal = () => multi() * (limeZeit > 0 ? ROLLER[fahrt].mal : 1) * (rauschZeit > 0 ? 1 + rauschStufe : 1);
const stark = () => limeZeit > 0 || rauschZeit > 0 || kraft.riese > 0;

const WEISS = new THREE.Color('#eef2fb'), KONFETTI = ['#ff2f8e', '#12d6c9', '#ffe14d', '#4be000', '#ffffff', '#ff8a2b'].map(f => new THREE.Color(f));
function neuerSpieler() { return { spur: 0, x: 0, y: 0, vy: 0, rutsch: 0, wunsch: 0, dx: 0, lauf: 0 }; }

// ---------- Aufbau ----------
function aufbau() {
  baueMaterialien();
  maler = new THREE.WebGLRenderer({ antialias: true, powerPreference: 'high-performance' });
  maler.shadowMap.enabled = true; maler.shadowMap.type = THREE.PCFSoftShadowMap;
  $('spiel').append(maler.domElement);
  szene = new THREE.Scene(); szene.background = new THREE.Color('#2ea3dc'); szene.fog = new THREE.Fog('#ffdfb4', 55, 144);
  kamera = new THREE.PerspectiveCamera(60, 1, .1, 400);
  himmelsLicht = new THREE.HemisphereLight('#e2f1ff', '#c99a86', .74); szene.add(himmelsLicht);
  sonne = new THREE.DirectionalLight('#ffeccb', .62); sonne.position.set(7, 15, 3); sonne.target.position.set(0, 0, -11);
  sonne.castShadow = true; sonne.shadow.mapSize.set(1024, 1024); sonne.shadow.bias = -.002; sonne.shadow.normalBias = .03;
  Object.assign(sonne.shadow.camera, { left: -19, right: 19, top: 19, bottom: -19, near: 1, far: 60 });
  szene.add(sonne, sonne.target);
  himmelNetz = himmel(); himmelNetz.position.y = 7.7; szene.add(himmelNetz);
  welt = new THREE.Group(); szene.add(welt);
  hausTypen = HAEUSER.map(haus); reqTypen = requisiten(); baueBoden();

  const tt = taubenTeile();
  taubenNetze = tt.map((g, i) => { const m = new THREE.InstancedMesh(g, M.farbe, MAX_VOGEL); m.frustumCulled = false; m.castShadow = i === 0; m.count = 0; szene.add(m); return m; });
  const fg = new THREE.PlaneGeometry(.09, .24);
  federn = new THREE.InstancedMesh(fg, biege(new THREE.MeshBasicMaterial({ color: '#ffffff', side: THREE.DoubleSide })), MAX_FEDER); federn.frustumCulled = false; for (let i = 0; i < MAX_FEDER; i++) federn.setColorAt(i, WEISS); federn.count = 0; szene.add(federn);
  striche = new THREE.InstancedMesh(new THREE.BoxGeometry(.03, .03, 4), new THREE.MeshBasicMaterial({ color: '#ffffff', transparent: true, opacity: .55, fog: false }), 26); striche.frustumCulled = false; szene.add(striche);
  striche.liste = Array.from({ length: 26 }, () => ({ x: (Math.random() < .5 ? -1 : 1) * rnd(2.6, 6), y: rnd(.6, 6), z: rnd(-50, 5) }));

  kind = baueKind(); szene.add(kind.wurzel);
  // Vorab bauen, damit es unterwegs nicht hakt
  TAUBENKINDER.forEach((_, v) => { vorrat['k' + v] = Array.from({ length: 5 }, () => neuesTaubenkind(v)); });
  FAHRER.forEach((_, v) => neuerFahrer(v, 0)); metzelAufbau(); kinoAufbau();
  blasenTex = sprechblasen(['Gurr!', 'Gurruu!', 'Ruckediguh!', 'Gru-gruu!']); eyTex = sprechblasen(['Ey, Digga!', 'Klingel, Mann!', 'Radweg, ey!']); grrTex = sprechblasen(['Gurr?!'])[0]; schreiTex = sprechblasen(['GURRRRR!'])[0];
  blase = new THREE.Sprite(new THREE.SpriteMaterial({ map: blasenTex[0], depthTest: false, fog: false, transparent: true })); blase.visible = false; blase.renderOrder = 20; szene.add(blase);
  passeAn(); addEventListener('resize', passeAn);
}
function hausWechsel(g, i) { const t = hausTypen[i], [a, b, c] = g.children; a.geometry = t.vorn; a.material = t.tex; b.geometry = t.detail; c.geometry = t.schild.geometry; c.material = t.schild.material; c.position.copy(t.schild.position); }
function neuesHaus() { const g = new THREE.Group(); g.add(new THREE.Mesh(), new THREE.Mesh(undefined, M.farbe), new THREE.Mesh()); return g; }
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
// Jeder Fahrer wird einmal gebaut und danach nur noch kopiert
const muster = {};
function neuerFahrer(v, traegt) { const k = v + '/' + traegt; return (muster[k] || (muster[k] = fahrer(FAHRER[v], traegt))).clone(); }
function neuesTaubenkind(v) { const t = baueKind(TAUBENKINDER[v], false); t.wurzel.scale.setScalar(1.28); t.wurzel.userData = { teile: t, art: 'k' + v }; return t.wurzel; }
function weg(o) { szene.remove(o.netz); vorrat[o.netz.userData.art].push(o.netz); }
// typ: 'fahrer' und 'kind' (ausweichen), 'tief' (springen), 'hoch' (ducken)
function setze(typ, spur, s, k = 1, mehr = {}) {
  const v = mehr.v ?? (Math.random() * (typ === 'kind' ? TAUBENKINDER : FAHRER).length) | 0;
  const netz = typ === 'kind' ? hole('k' + v, () => neuesTaubenkind(v)) : typ === 'tief' ? hole('tief', scooterHaufen) : typ === 'hoch' ? (mehr.leiter ? hole('leiter', leiterNetz) : hole('schranke', schranke))
    : hole('f' + v + (mehr.traegt || 0), () => neuerFahrer(v, mehr.traegt || 0));
  const o = { typ, spur, x: spur * SPUR, s, k, v, netz, phase: rnd(0, 6), lang: typ === 'fahrer' ? 1.5 : typ === 'kind' ? .8 : typ === 'tief' ? 1 : .6, ...mehr };
  hindernisse.push(o); return o;
}
function legeTauben(spur, von, bis, y = .62) { for (let s = von; s <= bis; s += 2.5) vogel.push({ s, x: spur * SPUR, y, ph: rnd(0, 6), los: 0 }); }

const LEHRE = ['tippKick', 'tippHoch', 'tippRunter'];
function naechste() {
  const s = naechsteReihe, v = grundTempo(s), luecke = v * Math.max(.76, 1.12 - s / 5000);
  // Vor jeder Ecke bleibt Platz zum Abbiegen
  const e = Weg.kurven.find(k => !k.belegt);
  if (e && s + 8 + v * .45 > e.a) {
    e.belegt = true; e.frei = reihenEnde + 1; legeTauben(letzterWeg, Math.max(reihenEnde + 3, e.a - 14), e.b + luecke * .4); naechsteReihe = e.b + luecke * .7; reihenEnde = e.b; return;
  }
  const schwer = Math.min(1, s / 1600);
  const kMax = Math.min(1.42, 1 / (1 - Math.min(luecke, 26) / 92)), k = rnd(1.08, kMax);
  const spuren = mische([-1, 0, 1]);
  let weg_, art = null, extra = 0;
  const wer = () => Math.random() < .27 ? 'kind' : 'fahrer', gruppe = wer();
  const sorte = reihe < 3 ? LEHRE[reihe] : wahl(['wand', 'wand', 'horde', 'zwei', 'zwei', 'tief', 'leiter', 'schranke', 'kolonne', 'kolonnen2', 'mix', ...(schwer > .25 ? ['horde', 'wechsler', 'dreifach', 'kolonnen2'] : []), ...(schwer > .6 ? ['horde', 'mix', 'wand'] : [])]);
  switch (sorte) {
    case 'tippKick': case 'wand': for (const l of [-1, 0, 1]) setze(sorte === 'wand' ? wer() : 'fahrer', l, s, Math.min(k, 1.25)); weg_ = letzterWeg; break;
    case 'horde': { const n = 2 + (Math.random() * (1.5 + schwer * 1.5) | 0), k2 = Math.min(k, 1.2); extra = (n - 1) * 3.4 / k2; for (let i = 0; i < n; i++) for (const l of [-1, 0, 1]) if (i === 0 || Math.random() < .8) setze(wer(), l, s + (i * 3.4 + (l ? 0 : .9)) / k2, k2); weg_ = letzterWeg; break; }
    case 'tippHoch': for (const l of [-1, 0, 1]) setze('tief', l, s); weg_ = letzterWeg; art = 'tief'; break;
    case 'tippRunter': for (const l of [-1, 0, 1]) setze('hoch', l, s); weg_ = letzterWeg; art = 'hoch'; break;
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
  // Nachzügler zwischen den Reihen
  if (!art && reihe > 3 && Math.random() < .4 + schwer * .4) for (const l of mische([-1, 0, 1]).slice(0, 1 + (Math.random() < schwer))) setze(wer(), l, s + extra + luecke * .5, Math.min(k, 1.2));
  // Tauben zeigen den sicheren Weg
  if (Math.random() < .86) {
    if (art === 'tief') { const w = v * .33; for (let i = -2; i <= 2; i++) vogel.push({ s: s + i * w * .5, x: weg_ * SPUR, y: 2.1 - i * i * .32, ph: rnd(0, 6), los: 0 }); legeTauben(weg_, s - luecke * .55, s - w * 1.3); }
    else if (art === 'hoch') legeTauben(weg_, s - 5.7, s + 2, .42);
    else legeTauben(weg_, s - luecke * .4, s + Math.max(2, extra));
  }
  // Superkräfte: die ersten in fester Folge, damit man alles einmal sieht, danach gemischt
  if (s >= stadtBei) { extras.push({ art: 'stadt', s: s + extra + luecke * .3, x: 0, netz: extraNetz('stadt') }); stadtBei = Infinity; }
  else if (s >= kraftBei) {
    const art2 = FOLGE[kraftNr] || wahl(herzen < 3 && Math.random() < .5 ? ['herz'] : TOPF);
    extras.push({ art: art2, s: s + extra + luecke * .3, x: wahl([-1, 0, 1]) * SPUR, netz: extraNetz(art2) }); kraftNr++; kraftBei = s + v * rnd(2, 3.1) * (1 + s / 4500);
  }
  letzterWeg = weg_; reihe++; reihenEnde = s + extra; naechsteReihe = s + extra + luecke;
}
const FOLGE = ['dose', 'dose', 'kanone', 'lime', 'doener', 'dose', 'riese', 'kuki', 'schrei', 'dose', 'dual', 'brot'];
const TOPF = ['lime', 'kuki', 'dual', 'dose', 'dose', 'dose', 'dose', 'dose', 'dose', 'kanone', 'kanone', 'kanone', 'doener', 'doener', 'doener', 'riese', 'schrei', 'schrei', 'brot', 'herz'];
const EXTRAS = { lime: ['#4be000', limeScooter], kuki: ['#ff6a00', kukiScooter], dual: ['#17c3ff', dualScooter], dose: ['#12d6c9', energydose], brot: ['#ffe08a', broetchen], kanone: ['#9fc0ff', kanonenrohr], doener: ['#ffb066', doenerspiess], riese: ['#ff9ad0', xxlShake], schrei: ['#ff4b3e', megafon], herz: ['#ff2f5e', herzModell], stadt: ['#ffd21f', goldenesEi] };
function extraNetz(a) {
  return hole('x' + a, () => { const g = new THREE.Group(), [farbe, bau] = EXTRAS[a], m = bau(), r = leuchtring(farbe); r.position.y = .12; m.scale.multiplyScalar(ROLLER[a] ? 1.1 : 1.25); g.add(m, r); g.dreher = m; return g; });
}
const grundTempo = s => 23 + 21 * (1 - Math.exp(-s / 1500)) + Math.min(16, s / 700);

// ---------- Ablauf ----------
function leeren() { for (const o of [...hindernisse, ...extras]) weg(o); hindernisse = []; extras = []; vogel = []; federDaten = []; }
function zeige(id) { for (const i of ['menue', 'pause', 'ende']) $(i).hidden = i !== id; $('hud').hidden = id === 'menue' || id === 'ende'; }
function zurueck(start = 0) {
  kinoEnde(true); kinoWartet = false;
  leeren(); dist = start; punkte = 0; tauben = 0; tempo = 0; naechsteReihe = start + 40; reihenEnde = start; reihe = 0; letzterWeg = 1; kraftBei = start + 60; stadtBei = start + 260; kinoBeutel = mische(['riese', 'meteor', 'ufo', 'scooter']).concat('heli', 'jet'); kraftNr = 0; rauschStufe = 0; metzelStart();
  kombo = komboZeit = taurin = rauschZeit = zeitlupe = gerade = geradePhi = 0; besteKombo = 1; wechselAlter = 9; vorher = 0; rekordAlt = speicher.hol('rekord', 0); rekordDa = false; meile = 500; neueStrecke(start); fahrt = 'lime';
  p = neuerSpieler(); limeZeit = brotZeit = schutz = stolpern = wackeln = combo = comboZeit = todT = 0; gurrIn = .4; gurrT = 9; blaseZeit = 0;
  steigAb();
}
function menue() {
  zurueck(); modus = 'menue'; zeige('menue'); Ton.motor(0, 0, 100);
  const b = speicher.hol('rekord', 0); $('rekord').hidden = !b; $('rekord').textContent = 'Dein Rekord: ' + kurz(b) + ' Punkte';
}
function los() { Ton.start(); zurueck(); modus = 'lauf'; tempo = 16; if (speicher.hol('runden', 0) < 2) { tipps = true; tippGezeigt = []; } blick = Math.max(blick, .01); zeige(''); gurrIn = .15; }
function pause() { if (modus !== 'lauf') return; modus = 'pause'; zeige('pause'); Ton.halt(); }
function weiter() { if (modus !== 'pause') return; Ton.start(); modus = 'lauf'; zeige(''); letzte = performance.now(); }
function rufe(t) { const r = $('ruf'); r.textContent = t; r.classList.remove('an'); void r.offsetWidth; r.classList.add('an'); }

function crash(o) {
  modus = 'tot'; todT = 0; wackeln = .5; steigAb(); Ton.crash(); Ton.motor(0, 0, 100); federWolke(p.x, p.y + .8, 0, 26);
  const f = o.typ === 'fahrer' ? FAHRER[o.v].name : null, tk = o.typ === 'kind';
  $('eTitel').textContent = o.typ === 'kurve' ? 'Kurve verpasst' : tk ? 'Ins Taubenkind gerannt' : f ? 'Vom ' + f + ' erwischt' : o.typ === 'tief' ? 'Über Scooter gestolpert' : 'Kopf nicht eingezogen';
  $('eText').textContent = o.typ === 'kurve' ? (o.d > 0 ? 'Nach rechts wäre es weitergegangen.' : 'Nach links wäre es weitergegangen.') : tk ? wahl(['Zwei Dickköpfe, ein Radweg.', 'Es hat doch gegurrt!', 'Da flogen die Federn.']) : f ? wahl(['Der kam mit 80 Sachen über den Radweg.', 'Doppelmotor schlägt Taubenmütze.', 'Nicht mal geklingelt hat der.']) : o.typ === 'tief' ? 'Wer parkt die denn so?' : wahl(['Tauben ducken sich da einfach drunter durch.', 'Runter wischen hilft.']);
  if (f || tk) { blaseTex(tk ? grrTex : wahl(eyTex), o.x, 2.75, -(o.s - dist) * o.k, 2); }
  rauschZeit = 0; zeitlupe = .3; stoss = 1; navigator.vibrate && navigator.vibrate(120);
  const alt = speicher.hol('rekord', 0), pt = Math.floor(punkte), neu = pt > alt; if (neu) speicher.setz('rekord', pt);
  speicher.setz('runden', speicher.hol('runden', 0) + 1);
  $('eP').textContent = kurz(pt); $('eT').textContent = tauben; $('neu').hidden = !neu; $('eK').textContent = metzel.toLocaleString('de-DE');
  $('fehlt').hidden = neu || !alt; $('fehlt').textContent = 'Nur noch ' + kurz(alt - pt + 1) + ' Punkte bis zum Rekord.';
}
// Punkte gutschreiben, mit Kombo verrechnet, auf Wunsch mit aufsteigender Zahl
function gib(n, text) { const g = Math.round(n * mal()); punkte += g; if (text !== undefined) steigZahl((text ? text + '\n' : '') + '+' + kurz(g), !!text); }
const zahlen = []; let zahlNr = 0, zahlZeit = 0;
function steigZahl(t, gross) {
  if (!gross && zeit - zahlZeit < .09) return; if (!gross) zahlZeit = zeit;
  if (!zahlen.length) for (let i = 0; i < 10; i++) { const b = document.createElement('b'); $('plus').append(b); zahlen.push(b); }
  const b = zahlen[zahlNr++ % 10]; b.textContent = t; b.style.color = gross ? '#ffe14d' : '#fff';
  _p.set(p.x, p.y + (gross ? 2 : 1.5), 0).project(kamera);
  // Kleine Zahlen steigen links neben dem Kind auf, große stehen über der Strecke
  const b_ = t.length * (gross ? 17 : 14), x = gross ? Math.min(innerWidth - 185, (_p.x * .5 + .5) * innerWidth + 46) : Math.max(8, (_p.x * .5 + .5) * innerWidth - b_ - rnd(38, 70)), y = (-_p.y * .5 + .5) * innerHeight + (gross ? 30 : rnd(20, 60)), g = gross ? 1.25 : 1;
  b.animate([{ opacity: 0, transform: `translate(${x}px,${y}px) scale(${g * .5})` }, { opacity: 1, transform: `translate(${x}px,${y - 26}px) scale(${g * 1.2})`, offset: .15 }, { opacity: 1, transform: `translate(${x}px,${y - 60}px) scale(${g})`, offset: .6 }, { opacity: 0, transform: `translate(${x}px,${y - 105}px) scale(${g * .8})` }], { duration: gross ? 900 : 600, easing: 'ease-out' });
}
function steigere(n = 1) {
  const m = multi(); kombo = Math.min(kombo + n, MAX_MULTI * 4 + 12); komboZeit = 4; const neu = multi(); besteKombo = Math.max(besteKombo, neu);
  if (neu > m) {
    hops($('multi'), 1.5); if ((neu / 5 | 0) > (m / 5 | 0)) { Ton.stufe(Math.min(12, neu / 4)); stoss = Math.max(stoss, .5); hops($('multi'), 2); }
    for (const z of [10, 25, MAX_MULTI]) if (m < z && neu >= z) { rufe(z === MAX_MULTI ? 'Maximum! ×50' : 'Mal ' + z + '!'); federWolke(p.x, p.y + 1, -1, 30, true); }
  }
}
function hops(e, g) { if (!ruhig) e.animate([{ transform: `scale(${g})` }, { transform: 'scale(1)' }], { duration: 260, easing: 'cubic-bezier(.2,1.6,.4,1)' }); }
function tanke(n) {
  if (rauschZeit > 0) return; taurin = Math.min(1, taurin + n / (1 + dist / 6000));   // je weiter, desto mehr muss man dafür tun
  if (taurin < 1) return;
  rauschZeit = RAUSCH_DAUER; rauschStufe = 1; Ton.rausch(); rufe('Taurin-Rausch!'); stoss = 1; federWolke(p.x, p.y + 1, -1, 70, true); steigere(24);
  for (const l of [-1, 0, 1]) for (let s = dist + 22; s < dist + SICHT; s += 5.5) vogel.push({ s: s + l * 1.8, x: l * SPUR, y: .62, ph: rnd(0, 6), los: 0 });
}
function federWolke(x, y, z, n, bunt) { for (let i = 0; i < n && federDaten.length < MAX_FEDER; i++) federDaten.push({ f: bunt ? wahl(KONFETTI) : WEISS, x, y, z, vx: rnd(-2.6, 2.6), vy: rnd(1, 4.5), vz: rnd(-2, 2), r: rnd(0, 6), l: rnd(.7, 1.6) }); }
function blaseTex(t, x, y, z, d) { blase.material.map = t; blase.userData = { x, y, z, fest: x !== null }; blaseZeit = d; }

// ---------- Steuerung ----------
function lenke(d) {
  if (modus !== 'lauf' || kino) return;
  const e = Weg.kurven[0];
  if (e && !e.ok && d === e.d && dist > e.frei) return biegAb(e);
  const z = p.spur + d; if (z < -1 || z > 1) return;
  // Steht nebenan gerade jemand, wird er weggecheckt
  for (const o of hindernisse) if (fest(o) && !o.weg && o.spur === z && Math.abs(abstand(o)) < o.lang / 2 + .5) ramme(o);
  vorher = p.spur; wechselAlter = 0; p.spur = z;
}
function biegAb(e, selbst) {
  e.ok = true; if (selbst) { Ton.kurve(false); return; }
  const rest = (e.a - dist) / Math.max(tempo, 1), perfekt = rest < .34 && gerade < .5;
  Ton.kurve(perfekt); steigere(perfekt ? 12 : 6); tanke(perfekt ? .12 : .06); stoss = Math.max(stoss, perfekt ? .7 : .35);
  gib(perfekt ? 1000 : 400, perfekt ? 'Perfekt!' : gerade > 1 ? 'Gerade noch!' : 'Kurve!'); if (perfekt) federWolke(p.x, p.y + .8, 0, 16, true);
}
// Je schneller, desto knackiger der Sprung, bei gleicher Höhe
const hast = () => Math.max(1, Math.min(1.45, tempo / 26));
function springe() { if (modus !== 'lauf' || kino) return; if (p.y <= 0) { p.vy = SPRUNG * hast(); p.y = .001; p.rutsch = 0; p.wunsch = 0; Ton.sprung(); } else p.wunsch = .16; }
function ducke() { if (modus !== 'lauf' || kino) return; if (p.y > 0) p.vy = Math.min(p.vy, -24); p.rutsch = .62; Ton.ducken(); }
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
  const ziel = grundTempo(dist) * (limeZeit > 0 ? ROLLER[fahrt].tempo : 1) * (rauschZeit > 0 ? 1.15 + rauschStufe * .05 : 1) * (stolpern > 3.4 ? .8 : 1);
  tempo = ziehe(tempo, ziel, 2.2, dt); const e = Weg.kurven[0]; let vor = tempo * dt * (stueckBei(dist).d ? .72 : 1);
  punkte += vor * 5 * mal();
  if (e) {
    if (!e.ok && (stark() || kinoWartet) && dist > e.a - 5) biegAb(e, true);      // Roller und Taurin lenken selbst
    if (!e.ok && dist + vor >= e.a) {                              // verpasst: noch ein Stück geradeaus, dann knallt es
      gerade += vor; geradePhi = e.phi; vor = Math.max(0, e.a - .001 - dist); if (gerade > 9.4) { dist += vor; e.ok = true; if (schutz > 0) schutz = 0; treffer({ typ: 'kurve', d: e.d }); if (modus !== 'lauf') return; }
    }
    if (dist > e.a - 1 && e.ok && Weg.jetzt !== e.seg + 1) { Weg.jetzt = e.seg + 1; zeigeStuecke(); }
    if (dist > e.b) { Weg.kurven.shift(); raeumeWeg(); }
  }
  if (!e || e.ok || gerade === 0) gerade = gerade < .01 ? 0 : ziehe(gerade, 0, 9, dt);
  dist += vor; while (Weg.ende.s < dist + 320) { verlaengere(); zeigeStuecke(); }
  wechselAlter += dt; komboZeit -= dt; if (komboZeit < 0 && kombo > 0) { kombo = Math.max(0, kombo - 12); komboZeit = 1.6; }
  if (rauschZeit > 0) { rauschZeit -= dt; taurin = Math.max(0, rauschZeit / RAUSCH_DAUER); if (rauschZeit <= 0) { rauschZeit = taurin = rauschStufe = 0; schutz = Math.max(schutz, 1.6); } }
  if (dist > meile) { rufe(meile.toLocaleString('de-DE') + ' Meter!'); meile += 500; federWolke(p.x, 1.5, -2, 30, true); }
  if (!rekordDa && rekordAlt > 0 && punkte > rekordAlt) { rekordDa = true; rufe('Neuer Rekord!'); Ton.kraft(); stoss = 1; federWolke(p.x, 1.5, -2, 80, true); }
  while (naechsteReihe < dist + SICHT) naechste();

  // Kind
  const vx = p.x; p.x = ziehe(p.x, p.spur * SPUR, 15, dt); p.dx = ziehe(p.dx, (p.x - vx) / dt, 18, dt);
  if (p.y > 0) { p.vy -= SCHWER * hast() ** 2 * dt; p.y += p.vy * dt; if (p.y <= 0) { p.y = 0; p.vy = 0; if (p.wunsch > 0) springe(); } }
  p.wunsch = Math.max(0, p.wunsch - dt); p.rutsch = Math.max(0, p.rutsch - (p.y > 0 ? 0 : dt)); p.lauf += tempo * dt;
  if (limeZeit > 0) { limeZeit -= dt; if (limeZeit <= 0) { steigAb(); schutz = ROLLER[fahrt].schutz; Ton.rempler(); } }
  brotZeit = Math.max(0, brotZeit - dt); schutz = Math.max(0, schutz - dt); stolpern = Math.max(0, stolpern - dt); comboZeit -= dt; if (comboZeit < 0) combo = 0;

  // Hindernisse
  // Der Stadt-Zerstörer braucht freie Sicht die Straße runter
  if (kinoWartet) { const e = Weg.kurven[0]; schutz = Math.max(schutz, .5); if (!stueckBei(dist).d && e.a - dist > 42 && p.y <= 0) return kinoStart(); }
  metzelSchritt(dt); const riesig = kraft.riese > 0;
  let nah = 0, hoehe = 200;
  for (let i = hindernisse.length - 1; i >= 0; i--) {
    const o = hindernisse[i], r = (o.s - dist) * o.k;
    if (o.weg) { o.t += dt; if (o.t > 1.3) { weg(o); hindernisse.splice(i, 1); } continue; }
    if (o.von !== undefined) { const q = Math.min(1, Math.max(0, (46 - r) / 20)); o.x = (o.von + (o.spur - o.von) * q * q * (3 - 2 * q)) * SPUR; o.neig = q > 0 && q < 1 ? (o.spur - o.von) * .3 : 0; }
    if (fest(o) && !o.knapp && !stark() && wechselAlter < .42 && o.spur === vorher && o.spur !== p.spur && r > -.5 && r < o.lang / 2 + 1.9) {
      o.knapp = true; Ton.knapp(); steigere(6); tanke(.1); zeitlupe = .16; stoss = Math.max(stoss, .6); gib(600, 'Knapp!'); federWolke(p.x, .9, 0, 8, true);
    }
    if (!fest(o) && !o.knapp && r < -.8 && o.spur === p.spur) { o.knapp = true; if (!stark()) { steigere(2); tanke(.02); gib(100, ''); } }
    if (r < -12) { weg(o); hindernisse.splice(i, 1); continue; }
    if (o.typ === 'fahrer') { const n = Math.max(0, 1 - Math.abs(r) / 15); if (n > nah) { nah = n; hoehe = r > 0 ? 270 : 190; } }
    if (o.typ === 'kind' && !o.gegurrt && r < 15) { o.gegurrt = true; Ton.gurr(.45, 1.12 + o.v * .1); }
    const kick = p.rutsch > 0 && p.y < .3;
    if (r > -o.lang / 2 - .3 && r < o.lang / 2 + (riesig ? 1.6 : kick ? 1.1 : .35) && Math.abs(o.x - p.x) < (riesig ? 3.3 : fest(o) ? .82 : 1.05)) {
      if (stark()) ramme(o);
      else if (fest(o)) {
        if (kick) { ramme(o); p.rutsch = Math.max(p.rutsch, .28); }                          // Rutschkick
        else if (p.y > .65) { ramme(o); p.vy = SPRUNG * hast() * .82; }                      // draufspringen und abfedern
        else treffer(o);
      } else if (o.typ === 'tief' ? p.y < .55 : !kick) treffer(o);
      if (modus !== 'lauf') return;
    }
  }
  Ton.motor(limeZeit > 0 ? 1 : 0, nah * nah, hoehe);

  // Tauben einsammeln
  const sog = brotZeit > 0 || rauschZeit > 0 ? 9 : limeZeit > 0 ? ROLLER[fahrt].sog : 3;
  for (let i = vogel.length - 1; i >= 0; i--) {
    const v = vogel[i], z = -(v.s - dist);
    if (v.los) { v.los += dt; if (v.los > .55) vogel.splice(i, 1); continue; }
    if (z > 7) { vogel.splice(i, 1); continue; }
    if (sog && z > -sog * 1.6 && z < 2) { v.x = ziehe(v.x, p.x, 11, dt); v.y = ziehe(v.y, p.y + .6, 11, dt); }
    if (Math.abs(z) < .85 && Math.abs(v.x - p.x) < .95 && Math.abs(v.y - (p.y + .6)) < 1.05) {
      v.los = .001; v.z = z; v.dir = tauben % 2 ? 1 : -1; tauben++; gib(50, ''); steigere(); tanke(.006); hops($('tauben'), 1.13); Ton.taube(combo++); comboZeit = .6; federWolke(v.x, v.y, z, rauschZeit > 0 ? 3 : 2, rauschZeit > 0);
      if (tauben % 50 === 0) rufe(tauben + ' Tauben!');
    }
  }
  for (let i = extras.length - 1; i >= 0; i--) {
    const x = extras[i], z = -(x.s - dist);
    if (z > 6) { weg(x); extras.splice(i, 1); continue; }
    if (z > -tempo * .45) x.x = ziehe(x.x, p.x, 9, dt);      // Superkräfte fliegen einem zu
    if (Math.abs(z) < 1.3 && Math.abs(x.x - p.x) < 1.4) {
      weg(x); extras.splice(i, 1); stoss = .8; federWolke(p.x, p.y + 1, 0, 24, true); steigere(10); x.art === 'dose' ? Ton.dose() : Ton.kraft();
      if (ROLLER[x.art]) { steigAb(); fahrt = x.art; limeZeit = ROLLER[fahrt].dauer; kind[fahrt].visible = true; rufe(ROLLER[fahrt].name + '!'); } else if (x.art === 'dose') { if (rauschZeit > 0) { rauschZeit = Math.min(RAUSCH_DAUER, rauschZeit + 4); if (rauschStufe < 5) { rauschStufe++; rufe(['Doppel-Taurin!', 'Mega-Taurin!', 'Ultra-Taurin!', 'Taurin-Gott!'][rauschStufe - 2]); Ton.rausch(); federWolke(p.x, p.y + 1, -1, 60, true); } } else { if (taurin < .5) rufe('Taurin!'); tanke(.55); } } else if (x.art === 'brot') { brotZeit = BROT_DAUER; rufe('Brötchen!'); } else if (x.art === 'stadt') { kinoWartet = true; schutz = Math.max(schutz, 3); } else zuender(x.art);
    }
  }
  // Tipps nur in den ersten Runden
  if (tipps && reihe) for (let i = 0; i < 3; i++) if (!tippGezeigt[i] && dist > tippBei[i]) { tippGezeigt[i] = true; rufe(['Runter: Wegkicken!', 'Hoch: Springen!', 'Runter: Ducken!'][i]); }
}
let tipps = false, tippGezeigt = [], tippBei = [9, 47, 73];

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
const _h = new THREE.Color(), DUESTER = new THREE.Color('#a03a6e'), NEBEL = new THREE.Color('#ffdfb4'), OBEN = new THREE.Color('#2ea3dc'), LICHT = new THREE.Color('#e2f1ff'), REIN = new THREE.Color('#ffffff');
function stadt(dt) {
  // Standort und Blickrichtung des Kindes in der Stadt
  pose(dist, 0, blickwinkel); blickwinkel.x -= Math.sin(geradePhi) * gerade; blickwinkel.z -= Math.cos(geradePhi) * gerade;
  const a = -blickwinkel.phi, c = Math.cos(a), f = Math.sin(a); welt.rotation.y = a; welt.position.set(-(blickwinkel.x * c + blickwinkel.z * f), 0, blickwinkel.x * f - blickwinkel.z * c);
  himmelNetz.rotation.y = a; sonne.position.set(7 * c + 14 * f, 15, -11 - 7 * f + 14 * c);
  for (const b of Weg.fest) if (b.bahn) b.netz.children.forEach(z => { if (z === b.netz.zug) z.position.x = 30 - ((zeit * 9) % 60); });
  kurve.bx.value = ruhig ? 0 : Math.sin(dist * .0045) * .0007 * Math.min(1, dist / 80);
  // Taurin-Rausch: Himmel und Licht wandern langsam durch die Farben, die Häuser wippen im Takt
  rausch = ziehe(rausch, rauschZeit > 0 ? 1 : 0, 5, dt); const puls = Ton.an && !ruhig ? Ton.puls() : 0;
  _h.setHSL((zeit * (.13 + .05 * rauschStufe)) % 1, .95, .7); himmelNetz.material.color.copy(REIN).lerp(_h, rausch * .75); szene.fog.color.copy(NEBEL).lerp(_h, rausch * .7); himmelsLicht.color.copy(LICHT).lerp(_h, rausch * .45);
  if (dunkel > .01) { himmelNetz.material.color.lerp(DUESTER, dunkel * .8); szene.fog.color.lerp(DUESTER, dunkel * .75); }
  szene.background.copy(OBEN).multiply(himmelNetz.material.color);      // nahtlos über dem Himmelsbild
  welt.scale.y = modus === 'lauf' ? 1 + puls * (.012 + .05 * rausch) : 1;
}
function male(dt) {
  zeit += dt; nVogel = 0; stadt(dt); stoss = ziehe(stoss, 0, 5, dt);
  if (wackeln > 0) wackeln -= dt;
  // Gurren
  if (modus !== 'pause') { gurrT += dt; gurrIn -= dt; blaseZeit -= dt; }
  if (gurrIn <= 0 && !kino && modus !== 'tot' && modus !== 'pause') { gurrIn = modus === 'menue' ? 2.6 : rnd(1.5, 2.7); gurrT = 0; Ton.gurr(); blaseTex(wahl(blasenTex), null, 0, 0, .95); }
  const g = gurrT < .95 ? Math.abs(Math.sin(gurrT * 9)) * (1 - gurrT * .4) : 0;

  for (const o of hindernisse) {
    const n = o.netz;
    if (o.typ === 'kind') {
      const t = n.userData.teile;
      if (o.weg) {       // Taubenkinder werden nicht umgefahren, sie flattern davon
        const q = Math.sin(zeit * 34) * .6; n.position.set(o.px + o.fx * o.t * .8, 1 + 7 * o.t, o.pz + o.vz * o.t); n.rotation.set(0, o.fx * .15, 0);
        t.armL.rotation.set(0, 0, -1.5 - q); t.armR.rotation.set(0, 0, 1.5 + q); t.beinL.rotation.x = .5; t.beinR.rotation.x = .8; continue;
      }
      const s = Math.sin(zeit * 13 + o.phase), c = Math.cos(zeit * 13 + o.phase), g2 = Math.max(0, Math.sin(zeit * 9 + o.phase * 3));
      stelle(n, dist + (o.s - dist) * o.k, o.x); n.rotation.z = o.neig || 0;
      t.koerper.position.y = Math.abs(c) * .08; t.koerper.rotation.x = .16; t.beinL.rotation.x = s * 1.1; t.beinR.rotation.x = -s * 1.1;
      t.armL.rotation.set(.4, 0, -1.15 - c * .45); t.armR.rotation.set(.4, 0, 1.15 + c * .45); t.kopf.position.z = Math.max(-.6, c) * .08; t.kopf.rotation.x = -.12; t.mund.scale.set(1 + g2 * .5, .35 + g2 * 1.5, 1);
      continue;
    }
    if (o.weg) { n.position.set(o.px + o.fx * o.t, o.vy * o.t - 12 * o.t * o.t + .3, o.pz + o.vz * o.t); n.rotation.set(o.t * o.dx, o.phi + o.t * o.dy, o.t * o.dz); continue; }
    stelle(n, dist + (o.s - dist) * o.k, o.leiter ? 0 : o.x);
    if (o.typ === 'fahrer') { n.position.y = Math.abs(Math.sin(zeit * 11 + o.phase)) * .025; n.rotation.z = (o.neig || 0) + Math.sin(zeit * 2.4 + o.phase) * .045; }
  }
  for (const x of extras) { stelle(x.netz, x.s, x.x); x.netz.dreher.rotation.y = zeit * 2.2; x.netz.dreher.position.y = (ROLLER[x.art] ? .3 : .95) + Math.sin(zeit * 4) * .1; x.netz.children[1].scale.setScalar(1 + Math.sin(zeit * 6) * .08); }
  for (const v of vogel) {
    if (v.los) { const t = v.los / .55; maleTaube(v.x + v.dir * t * 1.5, v.y + t * 3.4, v.z - t * 2, Math.PI + v.dir * .5, 1.35 * (1 - t * .6), Math.sin(zeit * 45) * .9, -.5); }
    else { const q = rel(v.s, v.x); if (q.z < -92 || q.z > 8 || Math.abs(q.x) > 45) continue; maleTaube(q.x, v.y + Math.sin(zeit * 5 + v.ph) * .07, q.z, q.phi + Math.sin(zeit * 1.7 + v.ph) * .7, 1.4, Math.sin(zeit * 17 + v.ph) * .75 + .15); }
  }

  kindPose(dt, g); metzelBild(dt);
  // Schwarm: je 20 Tauben fliegt eine mit
  if ((modus === 'lauf' || modus === 'pause') && !kino) for (let i = 0; i < Math.min(4, (tauben / 20) | 0); i++) { const s = i % 2 ? 1 : -1, r = i >> 1; maleTaube(p.x - p.dx * .03 + s * (.8 + r * .3) + Math.sin(zeit * 1.9 + i) * .06, .8 + r * .42 + p.y * .8 + Math.sin(zeit * 3 + i * 2) * .08, .45 + r * .35, Math.PI, .58, Math.sin(zeit * 20 + i) * .8, -.1); }
  if (modus === 'tot') for (let i = 0; i < 3; i++) { const a = zeit * 4 + i * 2.09; maleTaube(p.x + Math.cos(a) * .75, 1.45, .5 + Math.sin(a) * .5, -a, .75, Math.sin(zeit * 26 + i) * .8); }
  if (modus === 'menue') menueTauben.forEach(([x, z, r], i) => { const pick = Math.max(0, Math.sin(zeit * 2.3 + i * 2.1)) ** 3; maleTaube(x, .235 - pick * .02, z, r + Math.sin(zeit * .7 + i) * .3, .78, null, pick * .75); });
  for (const n of taubenNetze) { n.count = nVogel; n.instanceMatrix.needsUpdate = true; }

  // Federn und Fahrtwind
  let nf = 0;
  for (let i = federDaten.length - 1; i >= 0; i--) {
    const f = federDaten[i]; f.l -= dt; if (f.l <= 0) { federDaten.splice(i, 1); continue; }
    f.vy = Math.max(f.vy - 7 * dt, -.8); f.x += f.vx * dt; f.y += f.vy * dt; f.z += (f.vz + (modus === 'lauf' ? tempo * .7 : 0)) * dt; f.r += dt * 4;
    _m.compose(_p.set(f.x, Math.max(.05, f.y), f.z), _q.setFromEuler(_e.set(f.r, f.r * .7, f.r * 1.3)), _s.setScalar(Math.min(1, f.l * 2))); federn.setMatrixAt(nf, _m); federn.setColorAt(nf++, f.f);
  }
  federn.count = nf; federn.instanceMatrix.needsUpdate = federn.instanceColor.needsUpdate = true;
  striche.visible = !kino && (stark() || tempo > 20) && !ruhig;
  if (striche.visible) { striche.liste.forEach((s, i) => { if (modus === 'lauf') s.z += tempo * 2.2 * dt; if (s.z > 8) s.z = rnd(-60, -40); _m.makeTranslation(s.x, s.y, s.z); striche.setMatrixAt(i, _m); }); striche.instanceMatrix.needsUpdate = true; }

  // Kamera: im Menü von vorn auf das Kind, im Lauf dahinter
  if (modus === 'menue') blick = ziehe(blick, 0, 6, dt); else blick = Math.min(1, blick + dt * 1.6);
  const q = blick * blick * (3 - 2 * blick), hoch = kamera.aspect < 1, w = wackeln > 0 && !ruhig ? wackeln * .5 : 0;
  const mx = hoch ? 0 : -1.05 * Math.min(1.25, kamera.aspect / 1.5), L = (a, b) => a + (b - a) * q;
  kamera.position.set(L(mx, p.x * .68) + rnd(-w, w), L(1.25, 4.25 + p.y * .22 + (gross - 1) * 1.7) + rnd(-w, w), L(hoch ? 3.5 : 3.3, (hoch ? 6.6 : 6.3) - stoss * .9 + (gross - 1) * 2));
  _l.set(L(mx, p.x * .8), L(hoch ? .74 : .86, 1.15 + p.y * .2 + (gross - 1) * .5 + dunkel * 4), L(0, -5.5)); if (kino) kinoKamera(dt); kamera.lookAt(_l);
  // In Kurven legt sich das Bild
  const bogen = stueckBei(dist).d; rolle = ziehe(rolle, bogen && modus === 'lauf' && !ruhig ? -bogen * .17 : 0, bogen ? 11 : 6, dt); kamera.rotateZ(rolle);

  kinoBild(dt);
  // Beim Turbo weitet sich das Bild
  const extraWinkel = ruhig ? 0 : ziehe(kamera.userData.w || 0, modus === 'menue' ? 0 : (limeZeit > 0 && fahrt === 'kuki' ? 12 : 0) + (rauschZeit > 0 ? 9 : 0) + Math.min(12, Math.max(0, tempo - 20) * .4) - stoss * 5, 6, dt);
  if (Math.abs(extraWinkel - (kamera.userData.w || 0)) > .001) { kamera.userData.w = extraWinkel; kamera.fov = grundWinkel + extraWinkel; kamera.updateProjectionMatrix(); }
  blase.visible = blaseZeit > 0;
  if (blase.visible) {
    const u = blase.userData, auf = Math.min(1, blaseZeit * 6), gr = (modus === 'menue' ? .72 : 1.15) * auf;
    if (u.fest) { blase.position.set(u.x, u.y, u.z); blase.scale.set(2.1, 1.05, 1); } else { blase.position.set(p.x + (modus === 'menue' ? .5 : .95), p.y + (modus === 'menue' ? 1.68 : 2.05 * gross), .1); blase.scale.set(gr, gr / 2, 1); }
  }
  if (kino) blase.visible = false;
  maler.render(szene, kamera); kinoVordergrund();
}
const menueTauben = [[-.72, .55, .6], [.78, .35, -.8], [-1.15, -.5, 1.6], [1.25, -.9, -.4], [-.45, -1.5, 2.6], [.55, 1.05, -2.4], [-1.9, -1.8, .3], [2, -2.2, 1]];

function kindPose(dt, gurr) {
  const k = kind, lauf = modus === 'lauf' || modus === 'pause', lime = limeZeit > 0, t = p.lauf * 1.05, s = Math.sin(t), c = Math.cos(t), luft = p.y > .02, duck = p.rutsch > 0 && !luft;
  const R = (g, x, y = 0, z = 0) => { const r = 1 - Math.exp(-22 * dt); g.rotation.x += (x - g.rotation.x) * r; g.rotation.y += (y - g.rotation.y) * r; g.rotation.z += (z - g.rotation.z) * r; };
  k.wurzel.position.set(p.x, p.y, 0); k.wurzel.rotation.z = -p.dx * .022 + rolle * 1.7;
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
  else if (duck) { kx = -1.1; ky = .14; R(k.armL, .5, 0, -1.5); R(k.armR, .5, 0, 1.5); R(k.beinL, .35); R(k.beinR, -.5); R(k.kopf, .75); }   // Rutschkick, Füße voraus
  else {                                          // Rennen mit Flügelarmen, Kopf ruckt wie bei einer Taube
    ky = Math.abs(c) * .075; kx = .2; R(k.beinL, s * 1.15); R(k.beinR, -s * 1.15); R(k.armL, .75 - s * .2, 0, -.75 - c * .3); R(k.armR, .75 + s * .2, 0, .75 + c * .3); R(k.kopf, -.12);
  }
  k.kopf.position.z = lauf && !lime && !duck && !luft ? Math.max(-.6, Math.sin(t * 2)) * .075 : ziehe(k.kopf.position.z, 0, 12, dt);
  k.koerper.position.y = ziehe(k.koerper.position.y, ky, 26, dt); k.koerper.rotation.x = ziehe(k.koerper.rotation.x, kx, modus === 'tot' ? 30 : 20, dt); k.koerper.scale.y = ziehe(k.koerper.scale.y, stauch, 20, dt);
}

let hudAlt = '', herzAlt = -1; const balken = {};
function anzeige() {
  const h = Math.floor(punkte) + '|' + tauben; if (h !== hudAlt) { hudAlt = h; $('punkte').textContent = kurz(punkte); $('tz').textContent = tauben; }
  const an = modus === 'lauf' || modus === 'pause';
  const e = Weg.kurven[0], pf = modus === 'lauf' && e && !e.ok && !stark() && !kino && !kinoWartet && dist > e.frei; if ($('pfeil').hidden === !!pf) $('pfeil').hidden = !pf; if (pf) $('pfeil').className = e.d < 0 ? 'links' : 'rechts';
  const m = an ? multi() : 1, M_ = $('multi'); M_.hidden = m < 2; if (M_.zahl !== m) { M_.zahl = m; M_.dataset.s = stufe(); M_.textContent = '×' + m; }
  $('rausch').classList.toggle('an', an && rauschZeit > 0); $('kTaurin').hidden = !an; $('kTaurin').classList.toggle('voll', rauschZeit > 0); $('kTaurin').firstElementChild.style.transform = `scaleX(${taurin})`;
  if (herzAlt !== herzen) { herzAlt = herzen; $('herzen').innerHTML = Array.from({ length: Math.max(3, herzen) }, (_, i) => `<svg viewBox="0 0 24 22"><path d="M12 21 2.5 11.2A5.7 5.7 0 0 1 12 4.6a5.7 5.7 0 0 1 9.500 6.600Z" fill="${i < herzen ? '#ff2f5e' : '#ffffff70'}" stroke="#0a2f6b" stroke-width="2" stroke-linejoin="round"/></svg>`).join(''); $('herzen').ariaLabel = herzen + ' Herzen'; } $('herzen').hidden = !an;
  const L = [['roller', limeZeit, ROLLER[fahrt]], ...Object.keys(KRAEFTE).map(k => [k, kraft[k], KRAEFTE[k]]), ['brot', brotZeit, { name: 'Taubenmagnet', dauer: BROT_DAUER, farbe: '#ffe08a' }]];
  for (const [id, z, d] of L) {
    let e = balken[id]; if (!e) { if (!(z > 0)) continue; e = balken[id] = document.createElement('div'); e.className = 'kraft'; e.innerHTML = '<i></i><span></span>'; $('kraefte').append(e); }
    const weg_ = !an || !(z > 0); if (e.hidden !== weg_) e.hidden = weg_; if (weg_) continue;
    if (e.dataset.n !== d.name) { e.dataset.n = d.name; e.lastChild.textContent = d.name; e.firstChild.style.background = d.farbe; } e.firstChild.style.transform = `scaleX(${z / d.dauer})`;
  }
}

let letzte = 0, langsam = 0, bilder = 0;
function schleife(jetzt) {
  requestAnimationFrame(schleife);
  const roh = (jetzt - letzte) / 1000; letzte = jetzt; let dt = Math.min(.1, Math.max(.001, roh));
  if (zeitlupe > 0) { zeitlupe -= dt; if (!ruhig) dt *= .35; }
  if (modus === 'lauf') { let r = dt; if (kino) { kinoSchritt(dt); r = 0; } while (r > 0 && modus === 'lauf' && !kino) { const d = Math.min(r, 1 / 90); schritt(d); r -= d; } if (Ton.an) Ton.beat(stufe(), rauschZeit > 0); }
  male(modus === 'pause' ? .0001 : dt); anzeige();
  if (modus === 'tot' && todT > 1 && $('ende').hidden) { zeige('ende'); }
  // Ruckelt es, wird das Bild etwas gröber gerechnet
  if (modus === 'lauf' && roh < .2) { bilder++; if (roh > .024) langsam++; if (bilder > 90) { if (langsam > 50 && dichte > .8) { dichte = Math.max(.8, dichte * .8); passeAn(); } bilder = langsam = 0; } }
}

function hilfeText() {
  const tast = matchMedia('(hover:hover) and (pointer:fine)').matches;
  $('hilfe').innerHTML = (tast ? [['← →', 'Spur wechseln'], ['↑ oder Leertaste', 'springen'], ['↓', 'ducken und wegkicken'], ['P, M', 'Pause, Ton']] : [['Seitlich wischen', 'Spur wechseln'], ['Hoch wischen', 'springen, auch drauf'], ['Runter wischen', 'ducken und kicken']]).map(([a, b]) => `<dt>${a}</dt><dd>${b}</dd>`).join('');
}
async function beginne(alt) {
  hilfeText(); Ton.an = speicher.hol('ton', true); tonBild();
  if (!window.THREE) { $('fehler').textContent = 'Die 3D-Bibliothek konnte nicht geladen werden. Prüf kurz dein Internet und lade die Seite neu.'; $('fehler').hidden = false; return; }
  // Schriften werden auch auf Schilder und Sprechblasen gemalt
  try { await Promise.race([Promise.all([document.fonts.load('40px "Bowlby One"'), document.fonts.load('700 40px "Barlow Semi Condensed"')]), new Promise(r => setTimeout(r, 2500))]); } catch {}
  try { aufbau(); } catch (e) { console.error(e); $('fehler').textContent = 'Dein Browser kann hier kein 3D anzeigen (WebGL fehlt). Versuch es mit einem anderen Browser.'; $('fehler').hidden = false; return; }
  menue();
  if (alt && alt.dist > 0) { zurueck(alt.dist); modus = 'lauf'; punkte = alt.punkte; tauben = alt.tauben; herzen = alt.herzen || 3; metzel = alt.metzel || 0; reihe = 3; tippGezeigt = [1, 1, 1]; while (meile < dist) meile += 500; blick = 1; pause(); }
  letzte = performance.now(); requestAnimationFrame(schleife);
}
const hot = window.claude && window.claude.hot;
if (hot && hot.snapshot) hot.snapshot(() => modus === 'lauf' || modus === 'pause' ? { dist, punkte, tauben, herzen, metzel } : {});
if (hot && hot.ready) hot.ready(beginne); else beginne((hot && hot.data) || {});
