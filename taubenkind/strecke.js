// Der Weg durch die Stadt: gerade Stücke und 90-Grad-Kurven.
// Alles im Spiel kennt nur seine Strecke s und seinen Abstand x zur Mitte;
// pose() macht daraus einen Ort in der Stadt, rel() einen Ort aus Sicht des Kindes.
const RADIUS = 5, BOGEN = RADIUS * Math.PI / 2, KACHEL = 20;
const Weg = { stuecke: [], kurven: [], fest: [], ende: null, nr: 0 };
const blickwinkel = { x: 0, z: 0, phi: 0 };
let welt;

function stueckBei(s) { const l = Weg.stuecke; for (let i = 0; i < l.length; i++) if (s < l[i].s1) return l[i]; return l[l.length - 1]; }
function pose(s, x, out) {
  const t = stueckBei(s), u = s - t.s0, f = Math.sin(t.phi), c = Math.cos(t.phi);
  let vor = u, seit = 0, phi = t.phi;
  if (t.d) { const w = u / RADIUS; vor = RADIUS * Math.sin(w); seit = t.d * RADIUS * (1 - Math.cos(w)); phi -= t.d * w; }
  out.x = t.x - f * vor + c * seit + Math.cos(phi) * x;
  out.z = t.z - c * vor - f * seit - Math.sin(phi) * x;
  out.phi = phi; return out;
}
const _pose = {}, _rel = {};
function rel(s, x) {
  pose(s, x, _pose); const dx = _pose.x - blickwinkel.x, dz = _pose.z - blickwinkel.z, c = Math.cos(blickwinkel.phi), f = Math.sin(blickwinkel.phi);
  _rel.x = dx * c - dz * f; _rel.z = dx * f + dz * c; _rel.phi = _pose.phi - blickwinkel.phi; return _rel;
}
function stelle(netz, s, x, y = 0) { const r = rel(s, x); netz.position.set(r.x, y, r.z); netz.rotation.y = r.phi; }

// ---------- Bausteine der Straße ----------
function bodenGeo(w, l, nx, nz) { const g = new THREE.PlaneGeometry(w, l, nx, nz); g.rotateX(-Math.PI / 2); return g; }
const Boden = {};
function baueBoden() {
  const stoff = t => biege(new THREE.MeshLambertMaterial({ map: t }));
  const platten = gehweg(); platten.wrapS = platten.wrapT = THREE.RepeatWrapping; platten.repeat.set(2, 8);
  Boden.strasse = [bodenGeo(7.4, KACHEL + .12, 1, 5), stoff(radweg())];
  Boden.gehweg = [new THREE.BoxGeometry(5.1, .16, KACHEL + .1, 1, 1, 5), stoff(platten)];
  Boden.ecke = { 1: [bodenGeo(20, 20, 8, 8), stoff(eckTextur(1))], [-1]: [bodenGeo(20, 20, 8, 8), stoff(eckTextur(-1))] };
}
function eckTextur(d) {
  return leinwand(1024, 1024, (g, W) => {
    if (d < 0) { g.translate(W, 0); g.scale(-1, 1); }
    const m = W / 20; g.fillStyle = '#cfc6b8'; g.fillRect(0, 0, W, W);
    for (let y = 0; y < 32; y++) for (let x = 0; x < 32; x++) { g.fillStyle = ['#d8cfc1', '#d2c8b9', '#dcd4c7', '#cbc1b1'][(Math.random() * 4) | 0]; g.fillRect(x * 32 + 1, y * 32 + 1, 30, 30); }
    const bahn_ = (r, dicke, f) => { g.strokeStyle = f; g.lineWidth = dicke * m; g.beginPath(); g.moveTo((15 - r) * m, 20 * m); g.lineTo((15 - r) * m, 15 * m); g.arc(15 * m, 15 * m, r * m, Math.PI, 1.5 * Math.PI); g.lineTo(20 * m, (15 - r) * m); g.stroke(); };
    bahn_(5, 7.9, '#efe7d8'); bahn_(5, 7.4, '#c4523f');
    for (let i = 0; i < 13; i++) bahn_(1.7 + i * .56, .5, ['#c95844', '#bd4c3a', '#cc5a46'][i % 3]);
    bahn_(1.45, .13, '#fff6ea'); bahn_(8.55, .13, '#fff6ea');
    g.setLineDash([1.6 * m, 1.4 * m]); bahn_(3.85, .14, '#fff6ea'); bahn_(6.15, .14, '#fff6ea'); g.setLineDash([]);
    // Pfeil in die neue Richtung
    g.lineCap = 'butt'; g.strokeStyle = g.fillStyle = '#ffffff'; g.lineWidth = .5 * m; g.beginPath(); g.arc(15 * m, 15 * m, 5 * m, Math.PI * 1.02, Math.PI * 1.36); g.stroke();
    g.save(); g.translate((15 + 5 * Math.cos(Math.PI * 1.36)) * m, (15 + 5 * Math.sin(Math.PI * 1.36)) * m); g.rotate(Math.PI * 1.86 + .06); g.beginPath(); g.moveTo(0, -.85 * m); g.lineTo(1.7 * m, 0); g.lineTo(0, .85 * m); g.fill(); g.restore();
  });
}
// Rot-weiße Kurventafel
function kurventafel(d) {
  const t = leinwand(1024, 256, (g, W, H) => {
    if (d < 0) { g.translate(W, 0); g.scale(-1, 1); }
    g.fillStyle = '#fff'; g.fillRect(0, 0, W, H); g.fillStyle = '#e0211b';
    for (let i = 0; i < 4; i++) { const x = 34 + i * 250; g.beginPath(); g.moveTo(x, 14); g.lineTo(x + 105, 14); g.lineTo(x + 205, H / 2); g.lineTo(x + 105, H - 14); g.lineTo(x, H - 14); g.lineTo(x + 100, H / 2); g.fill(); }
  });
  const b = new Bau(); for (const x of [-3, 0, 3]) b.box(.14, 2.9, .14, '#8b919c', x, 1.45, -.1);
  b.box(7.3, 1.95, .1, '#2b3140', 0, 2, -.02); b.an; for (const x of [-3.5, 3.5]) b.kug(.2, '#ffb300', x, 3.15, 0); b.aus;
  const n = b.netz(), p = new THREE.Mesh(new THREE.PlaneGeometry(7.1, 1.78), biege(new THREE.MeshBasicMaterial({ map: t }))); p.position.set(0, 2, .05); n.add(p); return n;
}

// ---------- Straßen aneinanderhängen ----------
const _w = {};
function setzeFest(art, neu, seg, bis, ort, x, y, l, dreh) {   // x seitlich, l längs ab Anfang des Straßenstücks
  const n = hole(art, neu); szene.remove(n); welt.add(n);
  const c = Math.cos(ort.phi), f = Math.sin(ort.phi);
  n.position.set(ort.x - f * l + c * x, y, ort.z - c * l - f * x); n.rotation.y = ort.phi + dreh;
  Weg.fest.push({ netz: n, seg, bis }); return n;
}
function setzeHaus(seg, bis, ort, seite, l) {
  const g = setzeFest('haus', neuesHaus, seg, bis, ort, seite * 8.6, 0, l, -seite * Math.PI / 2);
  let i; do i = (Math.random() * hausTypen.length) | 0; while (i === Weg.letztesHaus); Weg.letztesHaus = i; hausWechsel(g, i);
}
function verlaengere() {
  const E = Weg.ende, nr = Weg.nr++, n = nr ? wahl([3, 3, 4, 4, 5, 6]) : 8, lang = n * KACHEL;
  // Nie im Kreis: Die Stadtrichtung pendelt zwischen links, geradeaus und rechts
  const d = E.richtung === 0 ? wahl([-1, 1]) : -E.richtung;
  const ort = { x: E.x, z: E.z, phi: E.phi }, s1 = E.s + lang + 5 + (nr ? 5 : 0), bis = s1 + BOGEN;
  Weg.stuecke.push({ s0: E.s, s1, x: E.x, z: E.z, phi: E.phi, d: 0 });
  const v = nr ? 5 : 0;      // nach einer Kurve gehören die ersten 5 m noch zur Ecke
  for (let j = 0; j < n; j++) {
    const l = v + j * KACHEL + 10;
    setzeFest('strasse', () => new THREE.Mesh(...Boden.strasse), nr, bis, ort, 0, 0, l, 0).receiveShadow = true;
    for (const s of [-1, 1]) {
      setzeFest('gehweg', () => new THREE.Mesh(...Boden.gehweg), nr, bis, ort, s * 6.25, .08, l, 0).receiveShadow = true;
      for (const q of [-5, 5]) setzeHaus(nr, bis, ort, s, l + q);
      for (const q of [-5, 5]) {
        const i = (j + (q > 0 ? 1 : 0) + (s > 0 ? 1 : 0)) % 2 ? (Math.random() < .5 ? 2 : 0) : Math.random() < .35 ? 1 : 3 + ((Math.random() * (reqTypen.length - 3)) | 0);
        setzeFest('req' + i, () => reqTypen[i].clone(), nr, bis, ort, s * (i < 3 ? 4.7 : i === 5 ? 6.6 : 5.4), .16, l + q + rnd(-1.5, 1.5), -s * Math.PI / 2);
      }
    }
  }
  if (n > 3 && nr) { const b = setzeFest('bahn', hochbahn, nr, bis, ort, 0, 0, v + lang * .55, 0); b.bahn = true; }
  // Ecke: Mitte liegt 10 m hinter dem letzten Pflasterstück
  const mitte = v + lang + 10; setzeFest('ecke' + d, () => new THREE.Mesh(...Boden.ecke[d]), nr, bis + 12, ort, 0, .01, mitte, 0).receiveShadow = true;
  setzeFest('tafel' + d, () => kurventafel(d), nr, bis + 8, ort, 0, .05, mitte + 6.3, 0);
  for (const q of [-5, 5]) setzeHaus(nr, bis + 12, ort, -d, mitte + q);
  const c = Math.cos(ort.phi), f = Math.sin(ort.phi), eck = { x: ort.x - f * mitte, z: ort.z - c * mitte, phi: ort.phi - d * Math.PI / 2 };
  for (const q of [-5, 5]) setzeHaus(nr, bis + 12, eck, -d, q);
  // Bogen
  const l = s1 - E.s, bx = ort.x - f * l, bz = ort.z - c * l;
  Weg.stuecke.push({ s0: s1, s1: bis, x: bx, z: bz, phi: ort.phi, d, seg: nr });
  Weg.kurven.push({ a: s1, b: bis, d, phi: ort.phi, frei: Infinity, ok: false, belegt: false, seg: nr });
  const cc = Math.cos(eck.phi), ff = Math.sin(eck.phi);
  Weg.ende = { x: eck.x - ff * 5, z: eck.z - cc * 5, phi: eck.phi, s: bis, richtung: E.richtung + d };
}
function raeumeWeg(alles) {
  for (let i = Weg.fest.length - 1; i >= 0; i--) { const f = Weg.fest[i]; if (alles || f.bis < dist - 14) { welt.remove(f.netz); vorrat[f.netz.userData.art].push(f.netz); Weg.fest.splice(i, 1); } }
  if (!alles) while (Weg.stuecke.length > 2 && Weg.stuecke[0].s1 < dist - 40) Weg.stuecke.shift();
}
function neueStrecke(start) {
  raeumeWeg(true); Weg.stuecke = []; Weg.kurven = []; Weg.nr = 0; Weg.jetzt = 0;
  Weg.ende = { x: 0, z: 20, phi: 0, s: start - 20, richtung: 0 };
  while (Weg.ende.s < start + 320) verlaengere();
  zeigeStuecke();
}
// Nur die aktuelle und die nächste Straße zeichnen, der Rest liegt hinter Häusern
function zeigeStuecke() { for (const f of Weg.fest) f.netz.visible = f.seg <= Weg.jetzt + 1; }
