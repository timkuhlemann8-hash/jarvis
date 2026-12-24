// Die sechs Szenen. Jede hat: name, himmel (Farbe), akt (schlag = erste Zerstörung, neu = Stadt kommt wieder,
// eine Sekunde danach geht das Spiel weiter), bau, start, schritt, vor (Figuren und Kamera), nach, ende.
let riesenkind, monster, jet, schirm, heli, meteor, ufo, sogKegel;
const V = (x, y, z) => new THREE.Vector3(x, y, z), _v1 = V(0, 0, 0), _v2 = V(0, 0, 0), _oben = V(0, 0, 0), _vorn = V(0, 0, 0), _q0 = new THREE.Quaternion();
const versteckt = n => { n.visible = false; n.traverse(o => { o.castShadow = false; o.frustumCulled = false; }); szene.add(n); return n; };
const ebene = n => riesenkind.wurzel.traverse(o => o.layers.set(n));
function feinBau(tu) { Bau.fein = true; const n = tu(); Bau.fein = false; return n; }
function platte(b, punkte, dicke, farbe, x, y, z, rx = -Math.PI / 2, ry = 0, rz = 0) { const s = new THREE.Shape(punkte.map(q => new THREE.Vector2(...q))), g = new THREE.ExtrudeGeometry(s, { depth: dicke, bevelEnabled: false }); return b.teil(g, farbe, x, y, z, rx, ry, rz); }
function taubenFigur() { const g = new THREE.Group(); taubenNetze.forEach((n, i) => { const m = new THREE.Mesh(n.geometry, M.farbe); if (i) { const s = i === 1 ? -1 : 1; m.position.set(s * .13, .09, -.02); } g.add(m); }); return g; }

const SZENEN = {
  // ===== Riesenkind: brüllt die Stadt weg und springt vor den Bildschirm =====
  riese: {
    name: 'Riesen-Taubenkind', himmel: '#a03a6e', akt: { schlag: 1.45, neu: 4 }, eigeneKamera: false, G: 28, Z: -75,
    bau() { riesenkind = feinBau(() => baueKind({}, false)); versteckt(riesenkind.wurzel); },
    start() { Ton.kinoStart(); ebene(0); riesenkind.wurzel.scale.setScalar(this.G); },
    schritt(k, t) {
      if (t > .35 && t < 1.15) { beben(.16); if (Math.random() < .4) wolke(rnd3(22), 2, this.Z + 8, 1, 2, STAUB, 2.6); }
      einmal('schrei', 1.45, () => { rufe('GURRRRRR!'); Ton.kinoSchrei(); beben(1); stoss = 1; druck(0, this.Z, 135); schockring(0, 22, this.Z + 9, 135, 130, true); navigator.vibrate && navigator.vibrate([200, 60, 300]); });
      if (t > 1.45 && t < 2.95) beben(.3);
      einmal('bonk', 2.95, () => { Ton.kinoBonk(); beben(.7); rissAn(); blitzHell(.85, 420); });
      einmal('weg', 3.75, () => { Ton.kinoWeg(); rissAus(); });
    },
    nach(k, t) {
      const R = riesenkind, W = R.wurzel, G = this.G; W.visible = t > .35 && t < 4.5; k.vorn = t >= 2.45 && W.visible; if (k.vorn) ebene(1);
      const auf = federnd(zwischen(t, .35, 1.15)), hin = glatt(zwischen(t, 2.45, 2.95)), fort = zwischen(t, 3.75, 4.45) ** 2, tan = Math.tan(kamera.fov * Math.PI / 360), D = Math.max(.45 * G / tan, .37 * G / (tan * kamera.aspect));
      _oben.set(0, 1, 0).applyQuaternion(kamera.quaternion); _vorn.set(0, 0, -1).applyQuaternion(kamera.quaternion);
      _v1.set(0, -50 * (1 - auf), this.Z); _v2.copy(kamera.position).addScaledVector(_vorn, D).addScaledVector(_oben, -1.17 * G + fort * 75);
      W.position.lerpVectors(_v1, _v2, hin); W.position.y += Math.sin(hin * Math.PI) * 16; W.quaternion.copy(_q0).slerp(kamera.quaternion, hin);
      const holt = glatt(zwischen(t, 1.15, 1.45)), bruellt = t > 1.45 && t < 2.45 ? 1 : 0, klebt = t > 2.95 && t < 3.75, quetsch = klebt ? Math.exp(-(t - 2.95) * 7) : 0, fl = Math.sin(t * 26) * .5;
      const arme = t < 1.15 ? .5 : t < 1.45 ? .5 + holt * .9 : t < 2.45 ? 1.5 + fl * .5 : 1.7 + fl; R.armL.rotation.set(.1, 0, -arme); R.armR.rotation.set(.1, 0, arme); R.beinL.rotation.set(hin * -.5, 0, 0); R.beinR.rotation.set(hin * .4, 0, 0); R.koerper.position.y = 0;
      R.koerper.scale.set(1 - holt * .06 * (1 - bruellt), 1 + holt * .08 * (1 - bruellt), 1); R.koerper.rotation.x = bruellt * .18 - holt * (1 - bruellt) * (1 - hin) * .14;
      R.kopf.rotation.set(-bruellt * .1, 0, klebt ? Math.sin((t - 2.95) * 5) * .16 : 0); R.kopf.scale.set(1 + quetsch * .22 + bruellt * Math.sin(t * 60) * .03, 1 - quetsch * .12, 1 - quetsch * .25);
      const m = bruellt ? 1 : klebt ? .55 + Math.sin(t * 22) * .25 : hin > 0 && t < 2.95 ? .7 : .1; R.mund.scale.set(1 + m * .9, .35 + m * 2.3, 1);
    },
    ende() { riesenkind.wurzel.visible = false; ebene(0); },
  },

  // ===== Gurr-Jet: Looping, Triebwerk brennt, Pilot steigt aus, Absturz, Wrack rutscht bis vor die Kamera =====
  jet: {
    name: 'Gurr-Jet', himmel: '#d9688a', akt: { schlag: 2.55, neu: 4.5 },
    bau() {
      jet = versteckt(feinBau(jetModell)); schirm = versteckt(fallschirm());
      this.bahn = new THREE.CatmullRomCurve3([V(1.5, 9, 16), V(1, 10, -18), V(0, 17, -58), V(2, 36, -84), V(5, 53, -78), V(5, 55, -58), V(3, 40, -47), V(0, 1.6, -44)], false, 'centripetal');
    },
    start() { Ton.jetFlug(); },
    fort(t) { const u = zwischen(t, .15, 2.55); return .52 * u + .48 * u * u * u; },
    schritt(k, t) {
      const u = this.fort(t), o = this.bahn.getPoint(u, _v1);
      if (t < .7) beben(.22);
      if (t > .3 && t < 1.25) wolke(o.x, o.y, o.z, 1, .4, WEISS, .8, 1);
      einmal('brennt', 1.25, () => { explosion(o.x, o.y, o.z, 2.2, 8); Ton.explosion(.45); rufe('Mayday! Gurr!'); });
      if (t > 1.25 && t < 2.55) { flamme(o.x, o.y, o.z, 1.7); wolke(o.x, o.y, o.z, 1, .8, RAUCH, 1.7, 3); }
      einmal('raus', 1.55, () => { k.raus = o.clone(); Ton.plopp(20); Ton.gurr(.8, 1.4); });
      einmal('knall', 2.55, () => {
        Ton.explosion(1.2); blitzHell(.9, 420, '#fff3c9'); beben(1.1); stoss = 1; druck(0, -44, 95, 1.15); schockring(0, 1, -44, 95, 120); schockring(0, 3, -44, 60, 55, true, '#ffd23f');
        explosion(0, 4, -44, 9, 26); for (const s of [-1, 1]) explosion(s * 8, 3, -46, 5, 10); navigator.vibrate && navigator.vibrate([250, 50, 200]);
      });
      if (t > 2.6 && t < 3.55) { const z = this.rutsch(t); beben(.35 * (1 - zwischen(t, 2.6, 3.55))); flamme(rnd3(1.5), 1, z - 4, 1.8); wolke(rnd3(2), .6, z + 3, 1, 1, STAUB, 1.1, 2); if (Math.random() < .5) schuttRegen({ x: rnd3(2), z: z - 4 }, GLUT[1], 1); Ton.schleif(); }
      einmal('stopp', 3.55, () => { Ton.rempler(); beben(.3); });
      if (t > 3.55 && t < 4.3) wolke(rnd3(1.5), 2, -15, Math.random() < .35 ? 1 : 0, .6, RAUCH, 1.1, 5);
      einmal('puff', 4.32, () => { explosion(0, 1.6, -11, 3.2, 12); Ton.explosion(.5); });
    },
    rutsch: t => -44 + 33 * (1 - (1 - zwischen(t, 2.6, 3.55)) ** 2.4),
    vor(k, t) {
      jet.visible = t > .1 && t < 4.35;
      if (t < 2.55) { const u = this.fort(t); this.bahn.getPoint(u, jet.position); this.bahn.getTangent(u, _v2); jet.lookAt(_v2.add(jet.position)); jet.rotateZ(t < 1.25 ? Math.sin(t * 5) * .4 : (t - 1.25) * 7); }
      else { const z = this.rutsch(t), s = 1 - zwischen(t, 2.6, 3.55); jet.position.set(Math.sin(t * 9) * s * 1.4, .9 + Math.abs(Math.sin(t * 13)) * s * 1.5, z); jet.rotation.set(.12 - s * .2, Math.sin(t * 7) * s * .8 + .22 * (1 - s), .2 * (1 - s) + Math.sin(t * 11) * s * .5); }
      schirm.visible = !!k.raus; if (k.raus) { const u = t - 1.55, auf = federnd(zwischen(u, .12, .5)); if (t < 4.2) schirm.position.set(ziehA(k.raus.x + 5, 0, glatt(zwischen(t, 2.4, 4.15))), k.raus.y + 9 * Math.min(.5, u) - (k.raus.y + 4.5 - 2.75) * glatt(zwischen(u, .3, 2.6)), ziehA(k.raus.z + 6, -10.4, glatt(zwischen(u, .2, 2.6)))); schirm.rotation.set(0, 0, Math.sin(t * 3.2) * .25 * (1 - zwischen(t, 4, 4.2))); schirm.children[0].scale.set(auf, auf, auf); schirm.scale.setScalar(1.7 * (1 - glatt(zwischen(t, 4.35, 4.6)))); }
      const nah = glatt(zwischen(t, 2.3, 2.6)); k.kp.set(0, ziehA(2, 3.4, nah), 7.5); k.kl.lerpVectors(_v1.copy(jet.position), _v2.set(0, 4, -26), nah); if (t < .35) k.kl.set(0, 12, -30);
    },
    ende() { jet.visible = schirm.visible = false; },
  },

  // ===== Tauben-Heli: kommt über die Dächer und ballert alles kaputt =====
  heli: {
    name: 'Tauben-Heli', himmel: '#5a5fb4', akt: { schlag: 1.35, neu: 4.75 },
    bau() { heli = versteckt(feinBau(heliModell)); },
    start(k) {
      // Ziele: erst links von hinten nach vorn, dann rechts, der Rest per Rakete
      const seite = s => k.teile.filter(h => h.haus && h.ort.x * s > 0 && h.ort.z < -14 && h.ort.z > -105).sort((a, b) => a.ort.z - b.ort.z);
      const L = seite(-1), R = seite(1); k.ziele = []; L.forEach((h, i) => k.ziele.push({ h, t: 1.4 + i / L.length * 1.05 })); R.forEach((h, i) => k.ziele.push({ h, t: 2.5 + i / R.length * 1.05 }));
      k.ziele.forEach(z => { z.h.ab = z.t + .09; wurf(z.h, 0, z.h.ort.z, .95); }); k.ziel = V(-9, 5, -90); k.schuss = 0; k.rotor = 0;
    },
    ort(t, o) { const an = glatt(zwischen(t, .1, 1.25)), w = glatt(zwischen(t, 1.25, 1.6)), fort = zwischen(t, 4.15, 4.85) ** 1.7; o.set(ziehA(46, 0, an) + Math.sin(t * 1.9 - 1.2) * 3.4 * w, ziehA(30, 12, an) + Math.sin(t * 3) * .5 + fort * 10, ziehA(-75, -36, an) + fort * 62); return o; },
    schritt(k, t, dt) {
      const o = this.ort(t, _v1); k.rotor -= dt; if (k.rotor <= 0) { k.rotor = .085; Ton.rotor(zwischen(t, 0, 1.1) * (1 - zwischen(t, 4.6, 5.2))); }
      if (t > .7 && t < 4.2 && Math.random() < .35) wolke(o.x + rnd3(9), .4, o.z + rnd3(7), 1, 1, STAUB, 1.2, 1.5);
      const ziel = k.ziele.find(z => t < z.t + .07); if (ziel && t > 1.3) _v2.set(ziel.h.ort.x, 3 + Math.sin(t * 30) * 3, ziel.h.ort.z); if (ziel) k.ziel.lerp(_v2, 1 - Math.exp(-dt * 16));
      if (t > 1.32 && t < 3.6) {
        k.schuss -= dt; beben(.13);
        while (k.schuss <= 0) { k.schuss += .038; const s = wahl([-1, 1]), a = V(s * 2.6, -1.5, 2.4).applyQuaternion(heli.quaternion).add(o), b = k.ziel.clone().add(V(rnd3(1.6), rnd3(2.6), rnd3(3))); strahl(a, b, .17, wahl([GLUT[0], GLUT[1]]), .06); flamme(a.x, a.y, a.z, .75); explosion(b.x * .93, b.y, b.z, 1.1, 2); Ton.mg(); }
      }
      for (const z of k.ziele) if (!z.war && t >= z.t + .09) { z.war = true; explosion(z.h.ort.x * 1.05, 5, z.h.ort.z, 3.9, 9); beben(.28); Ton.explosion(.35); }
      einmal('rakete', 3.6, () => { rufe('Raketen!'); Ton.rakete(); });
      if (t > 3.6 && t < 3.98) { const q = zwischen(t, 3.6, 3.98) ** 1.6; for (const s of [-1, 1]) { const x = ziehA(o.x + s * 3, s * 10, q), y = ziehA(o.y - 1.5, 3, q), z = ziehA(o.z, -17, q); flamme(x, y, z, 1.4); wolke(x, y, z, 1, .3, WEISS, .8, 1); } }
      einmal('bumm', 3.98, () => { for (const s of [-1, 1]) explosion(s * 10, 4, -18, 7, 16); schockring(0, 1, -18, 120, 120); druck(0, -18, 150, 1.1); blitzHell(.7, 350, '#fff3c9'); beben(.9); Ton.explosion(1.1); navigator.vibrate && navigator.vibrate(250); });
    },
    vor(k, t) {
      this.ort(t, heli.position); this.ort(t - .03, _v2); heli.visible = t < 5; const vx = (heli.position.x - _v2.x) / .03, fort = zwischen(t, 4.1, 4.5), zielt = t > 1.2 && t < 3.6 ? 1 : 0;
      heli.rotation.set(.1 + fort * .45 + zielt * .1 - zwischen(t, 3.6, 3.7) * (1 - zwischen(t, 3.7, 4)) * .25, zielt * Math.atan2(k.ziel.x - heli.position.x, k.ziel.z - heli.position.z + 60) * .8 - (1 - glatt(zwischen(t, .7, 1.25))) * .9, Math.max(-.55, Math.min(.55, -vx * .018)));
      heli.rotor.rotation.y = t * 34; heli.heck.rotation.x = t * 40; k.kp.set(0, 2.6, 7.5); k.kl.set(heli.position.x * .35, Math.min(10, heli.position.y * .62), -34);
    },
    ende() { heli.visible = false; },
  },

  // ===== Döner-Meteor =====
  meteor: {
    name: 'Döner-Meteor', himmel: '#ff6a3a', akt: { schlag: .75, neu: 4.2 },
    bau() { meteor = versteckt(feinBau(doenerMeteor)); },
    start(k) { Ton.meteorFall(); k.kleine = [[.75, -11, -70], [1.05, 12, -52], [1.3, -12, -34], [1.55, 10, -88], [1.75, -9, -100]]; },
    schritt(k, t) {
      // Vorboten: kleine Fleischbrocken mit Feuerschweif
      k.kleine.forEach(([te, x, z], i) => { const u = zwischen(t, te - .45, te); if (u > 0 && u < 1) { const a = 1 - u; flamme(x + a * 30, 2 + a * 60, z - a * 30, 1.9); flamme(x + a * 30 + 1, 3.5 + a * 60, z - a * 30, 1.3); } einmal('k' + i, te, () => { explosion(x, 3, z, 4.5, 10); Ton.explosion(.4); beben(.35); for (const h of k.teile) if (Math.hypot(h.ort.x - x, h.ort.z - z) < 13 && h.ab > t) { h.ab = t + .02; wurf(h, 0, z); } }); });
      const u = zwischen(t, 1.35, 2.3); if (u > 0 && u < 1) { beben(.1 + u * .35); const o = this.ort(t, _v1); for (let i = 0; i < 4; i++) flamme(o.x + rnd3(7) + (1 - u) * 3, o.y + 6 + rnd(0, 10), o.z - 4 - rnd(0, 8), rnd(3, 5)); }
      einmal('knall', 2.3, () => {
        Ton.explosion(1.4); Ton.kinoBonk(); blitzHell(.95, 500, '#fff1d6'); beben(1.4); stoss = 1; druck(0, -52, 115, 1.3); schockring(0, 1, -52, 115, 150); schockring(0, 8, -52, 80, 80, true, '#ffb13d'); explosion(0, 3, -52, 11, 30); rufe('Einmal mit alles!');
        for (let i = 0; i < 150 && brocken.length < MAX_BROCKEN; i++) brocken.push({ x: rnd3(8), y: rnd(4, 14), z: -52 + rnd3(6), vx: rnd3(30), vy: rnd(20, 46), vz: rnd(4, 58), r: rnd(0, 6), s: rnd(.4, 1.5), f: wahl(DOENERFARBEN) }); navigator.vibrate && navigator.vibrate([300, 60, 200]);
      });
      if (t > 2.4 && t < 3.7) { beben(.3 * (1 - zwischen(t, 2.4, 3.4))); if (Math.random() < .5) wolke(rnd3(9), 1, -50 + rnd3(6), 1, 1, wahl([STAUB, RAUCH]), 2.4, 8); }
      einmal('puff', 3.85, () => { explosion(0, 7, -50, 8, 20); Ton.explosion(.6); });
    },
    ort(t, o) { const u = zwischen(t, 1.35, 2.3) ** 1.35; return o.set(ziehA(38, 0, u), ziehA(125, 7, u), ziehA(-150, -52, u)); },
    vor(k, t) {
      this.ort(t, meteor.position); meteor.visible = t > 1.3 && t < 3.88; const f = zwischen(t, 1.35, 2.3);
      if (t < 2.3) meteor.rotation.set(t * 3, t * 5, .5 + t * 2); else { const w = Math.exp(-(t - 2.3) * 4) * Math.sin((t - 2.3) * 24); meteor.rotation.set(.18 + w * .1, .6, -.3 + w * .2); meteor.position.y = 6.5 + w * .7; }
      k.kp.set(0, 2.4, 7.5 - glatt(zwischen(t, 2.5, 3.8)) * 3); k.kl.set(0, t < 2.3 ? ziehA(13, 9, f) : ziehA(9, 7, glatt(zwischen(t, 2.3, 2.7))), -40);
    },
    ende() { meteor.visible = false; },
  },

  // ===== Tauben-UFO: saugt die Stadt ein =====
  ufo: {
    name: 'Tauben-UFO', himmel: '#2c9d86', akt: { schlag: 1.35, neu: 4.65 },
    bau() { ufo = versteckt(feinBau(ufoModell)); sogKegel = versteckt(new THREE.Mesh(new THREE.CylinderGeometry(5, 21, 30, 40, 1, true), biege(new THREE.MeshBasicMaterial({ color: '#9dffb0', transparent: true, opacity: .3, side: THREE.DoubleSide, depthWrite: false, fog: false, blending: THREE.AdditiveBlending })))); },
    start(k) {
      Ton.ufoDa(); k.sog = V(0, 24, -46); k.satt = 0;
      const alle = k.teile.slice().sort((a, b) => a.ort.distanceTo(k.sog) - b.ort.distanceTo(k.sog)); alle.forEach((h, i) => { h.wie = 'sog'; h.ab = 1.4 + i / alle.length * 1.35; });
      for (const o of hindernisse) o.kinoAb = 1.4 + rnd(0, 1);
    },
    schritt(k, t) {
      einmal('strahl', 1.3, () => { Ton.ufoStrahl(); blitzHell(.35, 300, '#b8ffd0'); beben(.4); });
      if (t > 1.3 && t < 3.75) { beben(.1); if (Math.random() < .6) wolke(rnd3(14), .5, -46 + rnd3(12), 1, 1, STAUB, 1, 16); if (Math.random() < .25) { const w = rnd(0, 6.3); ringe.length < 3 && schockring(0, 2, -46, 26, 20, false, '#9dffb0'); } }
      for (const o of hindernisse) if (o.weg && !o.gesaugt) { o.gesaugt = true; o.vy = 26; o.fx = -o.px * .8; o.vz = (-46 - o.pz) * .8; }
      k.satt = Math.max(0, k.satt - .008);
      einmal('ruelps', 3.95, () => { rufe('Rüüülps!'); Ton.ruelps(); beben(.35); wolke(0, 21, -44, 9, 3, FF('#a6f0b0'), 2, -7); for (let i = 0; i < 30; i++) brocken.push({ x: 0, y: 21, z: -44, vx: rnd3(16), vy: rnd(-4, 9), vz: rnd(4, 34), r: 0, s: rnd(.3, 1), f: wahl(SCHUTT) }); });
      einmal('weg', 4.45, () => { Ton.ufoWeg(); blitzHell(.55, 350, '#d8ffe6'); schockring(0, 27, -46, 90, 70, true, '#9dffb0'); });
    },
    vor(k, t) {
      const an = federnd(zwischen(t, .15, .95)), fort = zwischen(t, 4.45, 4.7), dick = 1 + (t > 1.4 && t < 3.95 ? glatt(zwischen(t, 1.4, 3.9)) * .3 : 0) + k.satt, r = zwischen(t, 3.95, 4.05) * (1 - zwischen(t, 4.05, 4.35));
      ufo.visible = t > .12 && fort < 1; ufo.position.set(ziehA(-60, 0, an) + fort * 90 + Math.sin(t * 2) * .8, ziehA(95, 26, an) + Math.sin(t * 3.1) * .7 + fort * 90, ziehA(-190, -46, an) - fort * 160); ufo.rotation.set(.34 + r * .2, 0, (1 - Math.min(1, an)) * -.8 + Math.sin(t * 2.3) * .07); ufo.scale.set(dick * (1 - r * .2) * (1 + fort * 2), dick * (1 + r * .3) * (1 - fort * .7), dick * (1 - r * .2)); ufo.ring.rotation.y = t * 3;
      const s = zwischen(t, 1.3, 1.5) * (1 - zwischen(t, 3.7, 3.9)); sogKegel.visible = s > .01; sogKegel.position.set(ufo.position.x, 10, -46); sogKegel.scale.set(s, 1, s); sogKegel.material.opacity = .26 + Math.sin(t * 40) * .05;
      k.kp.set(Math.sin(t * .8) * 1.2, 2.4, 8); k.kl.set(0, 12, -42);
    },
    ende() { ufo.visible = sogKegel.visible = false; },
  },

  // ===== Monster-KuKirin: haushoher Scooter walzt die Straße platt und springt über die Kamera =====
  scooter: {
    name: 'Monster-KuKirin', himmel: '#a45ad8', akt: { schlag: .8, neu: 4 }, G: 21,
    bau() { monster = versteckt(feinBau(kukiScooter)); monster.scale.setScalar(this.G); },
    start() { Ton.monster(); ebene(0); riesenkind.wurzel.scale.setScalar(this.G); riesenkind.wurzel.quaternion.set(0, 0, 0, 1); },
    ort(t, o) { const u = zwischen(t, .3, 2.5), sp = zwischen(t, 2.45, 3.25), z = ziehA(-135, -21, u); return o.set(Math.sin(t * 4) * .6 * (1 - sp), Math.sin(sp * Math.PI * .72) * 23 + Math.abs(Math.sin(t * 15)) * .5 * (1 - sp), t < 2.45 ? z : ziehA(this.z0 ?? z, 48, sp)); },
    schritt(k, t) {
      const o = this.ort(t, _v1); if (t < 2.45) this.z0 = o.z; beben(.12 + .4 * zwischen(t, .6, 2.4) * (1 - zwischen(t, 2.5, 2.9)));
      for (const h of k.teile) if (h.zustand === 0 && h.ab > t && h.ort.z < o.z + 9) { h.ab = t; h.wie = h.haus ? 'platt' : 'flug'; wurf(h, 0, o.z); if (h.haus) beben(.4); }
      for (const q of hindernisse) if (!q.weg && rel(dist + abstand(q), q.x).z < o.z + 12) q.kinoAb = t;
      if (t < 2.6) for (const s of [-1, 1]) { wolke(o.x + s * 3, .6, o.z - 8, 1, 1.5, STAUB, 2, 3); if (Math.random() < .5) flamme(o.x + s * 2, 5, o.z - 15, 2.4); }
      einmal('sprung', 2.45, () => { rufe('WHEELIE!'); Ton.sprung(); Ton.jetFlug(); for (const s of [-1, 1]) wolke(s * 4, 1, o.z, 6, 3, STAUB, 2.4); });
      einmal('drueber', 2.86, () => { const r = $('reifen'); r.style.opacity = 1; r.animate([{ clipPath: 'inset(0 0 100% 0)' }, { clipPath: 'inset(0 0 0% 0)' }], { duration: 170, easing: 'ease-in' }); });
      einmal('landung', 3.2, () => { beben(1.3); stoss = 1; Ton.explosion(1.1); blitzHell(.7, 350); druck(0, 6, 190, .9); schockring(0, .6, 4, 130, 110); navigator.vibrate && navigator.vibrate(300); });
      einmal('wegwisch', 3.75, () => { const r = $('reifen'); r.animate([{ opacity: 1 }, { opacity: 0 }], { duration: 350 }); r.style.opacity = 0; });
    },
    vor(k, t) {
      const R = riesenkind, W = R.wurzel, G = this.G; this.ort(t, monster.position); const sp = zwischen(t, 2.35, 2.75), kipp = -.55 * glatt(sp) + .3 * zwischen(t, 2.95, 3.25); monster.rotation.set(kipp, 0, Math.sin(t * 4 + 1.5) * .05);
      monster.visible = W.visible = t > .3 && t < 3.3; _v2.set(0, .33 * G, -.05 * G).applyEuler(monster.rotation); W.position.copy(monster.position).add(_v2); W.rotation.copy(monster.rotation);
      R.koerper.position.y = 0; R.koerper.rotation.x = .1; R.koerper.scale.set(1, 1, 1); R.armL.rotation.set(-1.25, 0, .12); R.armR.rotation.set(-1.25, 0, -.12); R.beinL.rotation.set(-.22, 0, 0); R.beinR.rotation.set(.24, 0, 0); R.kopf.rotation.set(-.12, 0, Math.sin(t * 6) * .08); R.kopf.scale.set(1, 1, 1); R.mund.scale.set(1.7, 2.1 + Math.sin(t * 25) * .4, 1);
      const runter = glatt(zwischen(t, 2.05, 2.5)); k.kp.set(0, ziehA(7.5, 2, runter), 9); k.kl.set(0, t < 3.1 ? ziehA(8.5, 11, runter) : ziehA(11, 6, glatt(zwischen(t, 3.1, 3.5))), -40);
    },
    ende() { monster.visible = riesenkind.wurzel.visible = false; },
  },
};
const ziehA = (a, b, t) => a + (b - a) * t;
const DOENERFARBEN = ['#8a4a22', '#a65a2a', '#b5672f', '#e0211b', '#5fb548', '#f3e6f5', '#fff5e2', '#8b3fa0'].map(FF);
function rissAn() { $('riss').animate([{ opacity: 0, transform: 'scale(.7)' }, { opacity: 1, transform: 'scale(1)' }], { duration: 90 }); $('riss').style.opacity = 1; }
function rissAus() { $('riss').animate([{ opacity: 1 }, { opacity: 0 }], { duration: 380 }); $('riss').style.opacity = 0; }

// ---------- Modelle ----------
function jetModell() {
  const b = new Bau(), Q = Math.PI / 2;
  b.zyl(.78, .86, 5.6, '#e0302a', 0, 0, 0, Q).zyl(.02, .78, 2.7, '#ffffff', 0, 0, 4.15, Q).zyl(.8, .8, .5, '#ffffff', 0, 0, 1.9, Q).zyl(.86, .62, 1.2, '#2f374a', 0, 0, -3.4, Q);
  platte(b, [[.6, 1.6], [4.9, -1.7], [4.9, -2.7], [.6, -2.4]], .16, '#e0302a', 0, -.12, 0); platte(b, [[-.6, 1.6], [-.6, -2.4], [-4.9, -2.7], [-4.9, -1.7]], .16, '#e0302a', 0, -.12, 0);
  platte(b, [[3.7, -.77], [4.9, -1.7], [4.9, -2.7], [3.7, -2.62]], .18, '#ffffff', 0, -.13, 0); platte(b, [[-3.7, -.77], [-3.7, -2.62], [-4.9, -2.7], [-4.9, -1.7]], .18, '#ffffff', 0, -.13, 0);
  platte(b, [[.4, -2.4], [2.1, -3.5], [2.1, -4.1], [.4, -3.8]], .13, '#ffffff', 0, .1, 0); platte(b, [[-.4, -2.4], [-.4, -3.8], [-2.1, -4.1], [-2.1, -3.5]], .13, '#ffffff', 0, .1, 0);
  for (const s of [-1, 1]) { platte(b, [[-2.2, 0], [-4, 0], [-4.3, 1.9], [-3.6, 1.9]], .13, '#e0302a', s * .55, .5, 0, 0, -Q, 0); b.zyl(.3, .36, 2.4, '#c9ced8', s * 1.1, -.35, -.6, Q).zyl(.12, .12, 1.7, '#ffffff', s * 4.95, -.05, -2.1, Q).zyl(.01, .12, .5, '#ffd23f', s * 4.95, -.05, -1, Q); }
  // Pilot im offenen Cockpit
  b.kug(.62, '#2b3140', 0, .62, 1.05, .82, .5, 1.5).kug(.36, '#7181a3', 0, 1.1, .95).zyl(.01, .1, .34, '#ffb02e', 0, 1.06, 1.42, 1.6).ring(.3, .09, '#2aa57e', 0, .84, .9, Q).box(.62, .17, .12, '#1c1e24', 0, 1.2, 1.22).kup(.38, '#7a4322', 0, 1.14, .9, -.25);
  b.an; for (const s of [-1, 1]) b.kug(.1, '#9fe6ff', s * .16, 1.2, 1.29, 1, 1, .4); b.zyl(.55, .5, .1, '#ffb300', 0, 0, -4.02, Q).zyl(.42, .02, 1.9, '#ff8a1f', 0, 0, -4.95, Q).zyl(.25, .02, 1.2, '#fff3b8', 0, 0, -4.7, Q); b.aus;
  const n = b.netz(); n.scale.setScalar(1.75); for (const s of [-1, 1]) { const q = schriftzug('GURR-JET', '#ffffff', '#e0302a', 2.3, .5); q.position.set(s * .885, .05, -.4); q.rotation.y = s * Q; n.add(q); } return n;
}
function fallschirm() {
  const g = new THREE.Group(), b = new Bau(); for (let i = 0; i < 10; i++) b.teil(new THREE.SphereGeometry(1.5, 5, 9, i * .6283, .6283, 0, 1.35), i % 2 ? '#ffffff' : '#ff5a4d', 0, 1.5, 0); for (let i = 0; i < 8; i++) { const w = i * .785; b.stab([0, .3, 0], [Math.cos(w) * 1.46, 1.83, Math.sin(w) * 1.46], .012, '#ffffff'); }
  const n = b.netz(); n.material = biege(new THREE.MeshLambertMaterial({ vertexColors: true, side: THREE.DoubleSide })); g.add(n, taubenFigur()); g.children[1].scale.setScalar(1.25); return g;
}
function heliModell() {
  const b = new Bau(), Q = Math.PI / 2;
  b.kug(1.5, '#8d9bb8', 0, 0, 0, 1, .98, 1.45).kug(1.3, '#b9c4da', 0, -.4, .1, .98, .8, 1.4).kug(1.18, '#223047', 0, .32, 1.02, 1, .85, 1.02).box(.1, 1.3, 1.3, '#8d9bb8', 0, .75, 1.6, .5).ring(1.42, .16, '#2aa57e', 0, 0, -.7, 0, 0, 0, 1, .98, 1).ring(1.36, .13, '#9a55b8', 0, 0, -1, 0, 0, 0, 1, .98, 1);
  b.zyl(.05, .42, 1.1, '#ffb02e', 0, -.45, 2.6, 1.75); for (const s of [-1, 1]) b.kug(.36, '#ff7a1f', s * 1.05, .75, 1.3).kug(.19, '#111111', s * 1.24, .8, 1.5);
  b.stab([0, .3, -1.6], [0, .85, -6], .5, '#8d9bb8', .2).box(.14, 1.7, .9, '#2f374a', 0, 1.5, -6.1, -.35).box(2.2, .12, .8, '#dfe6f2', 0, .9, -5.7);
  b.zyl(.18, .26, .9, '#2f374a', 0, 1.7, -.1).box(1.2, .5, 1.8, '#7181a3', 0, 1.35, -.5);
  for (const s of [-1, 1]) { b.stab([s * 1.1, -2, 1.7], [s * 1.1, -2, -1.9], .09, '#ff5a4d').stab([s * .7, -1.1, .9], [s * 1.1, -2, 1], .07, '#ff5a4d').stab([s * .7, -1.1, -.9], [s * 1.1, -2, -1], .07, '#ff5a4d').box(1.5, .14, .7, '#2f374a', s * 1.9, -.5, 0).zyl(.34, .34, 1.4, '#4a5268', s * 2.3, -.85, .1, Q);
    for (let i = 0; i < 4; i++) b.zyl(.07, .07, 1.7, '#1c1e24', s * 2.3 + Math.cos(i * 1.57) * .15, -.85 + Math.sin(i * 1.57) * .15, 1.2, Q); b.zyl(.26, .26, 1.5, '#e0302a', s * 2.75, -.35, .1, Q).zyl(.02, .26, .5, '#ffffff', s * 2.75, -.35, 1.1, Q); }
  b.an.kug(.2, '#fff8d0', 0, -1.2, 1.7).kug(.12, '#ff2a2a', 0, 2.4, -6.3).aus;
  const n = b.netz(); n.scale.setScalar(1.55);
  const r = new Bau(); for (let i = 0; i < 4; i++) r.box(.42, .06, 5.3, '#2b3140', Math.sin(i * Q) * 2.7, 0, Math.cos(i * Q) * 2.7, 0, i * Q).box(.43, .065, .5, '#ffcf1f', Math.sin(i * Q) * 5.1, 0, Math.cos(i * Q) * 5.1, 0, i * Q); r.kug(.3, '#2f374a', 0, 0, 0, 1, .6, 1); n.rotor = r.netz(); n.rotor.position.set(0, 2.2, -.1); n.add(n.rotor);
  const sch = new THREE.Mesh(new THREE.CircleGeometry(5.4, 40), biege(new THREE.MeshBasicMaterial({ color: '#dfe6f2', transparent: true, opacity: .22, side: THREE.DoubleSide, depthWrite: false }))); sch.rotation.x = -Q; n.rotor.add(sch);
  const h = new Bau(); for (let i = 0; i < 2; i++) h.box(.05, 1.8, .16, '#2b3140', 0, 0, 0, i * Q); n.heck = h.netz(); n.heck.position.set(.2, 1.1, -6.1); n.add(n.heck); return n;
}
function doenerMeteor() {
  const b = new Bau(), F = ['#8a4a22', '#a65a2a', '#743c1a', '#b5672f']; b.zyl(.05, .05, 2.7, '#dfe5ee', 0, 0, 0);
  for (let i = 0; i < 11; i++) { const y = -.75 + i * .15, r = .4 + .32 * Math.sin((i + 1.5) / 12 * 2.5) + (i % 2) * .035; b.zyl(r * .98, r, .165, F[i % 4], Math.sin(i * 2.1) * .03, y, Math.cos(i * 1.7) * .03); }
  for (let i = 0; i < 26; i++) { const w = i * 2.4, y = -.7 + (i / 26) * 1.4, r = .42 + .3 * Math.sin((y + .95) / 1.9 * 2.6); b.kug(.09, F[(i * 3) % 4], Math.cos(w) * r, y, Math.sin(w) * r, 1.5, .7, 1.2, 0, -w); }
  b.kug(.24, '#e0211b', 0, 1, 0, 1, .85, 1).ring(.33, .05, '#5fb548', 0, .86, 0, 1.57).zyl(.45, .45, .06, '#dfe5ee', 0, -.86, 0);
  b.an; for (let i = 0; i < 12; i++) { const w = i * 2.9, y = -.6 + i * .1; b.kug(.045, '#ffb13d', Math.cos(w) * .68, y, Math.sin(w) * .68); } b.aus; const n = b.netz(); n.scale.setScalar(11.5); return n;
}
function ufoModell() {
  const b = new Bau(); b.kug(1, '#8f9bb5', 0, 0, 0, 11, 1.9, 11).kug(1, '#c3cde0', 0, .5, 0, 9.3, 1.9, 9.3).ring(10.4, .55, '#5a6480', 0, 0, 0, 1.5708).zyl(3.6, 4.8, 1.1, '#5a6480', 0, -1.9, 0).ring(5.2, .25, '#2aa57e', 0, 2.1, 0, 1.5708).ring(4.7, .2, '#9a55b8', 0, 2.35, 0, 1.5708);
  b.an.zyl(3.2, 3.2, .2, '#c9ffd6', 0, -2.45, 0).aus;
  // Außerirdische Taube am Steuer
  b.kug(1.5, '#5fd068', 0, 2.6, 0, 1, 1.05, 1).kug(1.15, '#7be384', 0, 4.4, .3).zyl(.02, .34, 1, '#ffb02e', 0, 4.2, 1.75, 1.65); for (const s of [-1, 1]) b.kug(.42, '#ffffff', s * .5, 4.75, 1.15).kug(.24, '#1a1030', s * .54, 4.78, 1.46).stab([s * .35, 5.3, .2], [s * .8, 6.5, .1], .06, '#5fd068').kug(.2, '#ff5fa8', s * .8, 6.6, .1);
  const n = b.netz(), k = new THREE.Mesh(new THREE.SphereGeometry(4.6, 32, 18, 0, 6.2832, 0, 1.5708), biege(new THREE.MeshLambertMaterial({ color: '#bff4ff', transparent: true, opacity: .32, depthWrite: false }))); k.position.y = 2; k.scale.y = 1.18; n.add(k);
  const l = new Bau(); l.an; for (let i = 0; i < 16; i++) l.kug(.48, ['#ffe14d', '#ff5fa8', '#12d6c9', '#ffffff'][i % 4], Math.cos(i * .3927) * 10.4, .12, Math.sin(i * .3927) * 10.4); n.ring = new THREE.Mesh(Bau.fasse(l.leucht), M.licht); n.add(n.ring); return n;
}
