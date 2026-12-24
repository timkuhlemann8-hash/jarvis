// Alle Geräusche entstehen im Browser, es gibt keine Tondateien.
const Ton = {
  ctx: null, an: true, takt: 0, naechster: 0,
  start() {
    if (!this.ctx) {
      const K = window.AudioContext || window.webkitAudioContext; if (!K) return;
      const c = this.ctx = new K();
      this.aus = c.createGain(); this.aus.gain.value = this.an ? .9 : 0;
      const presse = c.createDynamicsCompressor(); this.aus.connect(presse); presse.connect(c.destination);
      this.musik = c.createGain(); this.musik.gain.value = .32; this.musik.connect(this.aus);
      const n = c.createBuffer(1, c.sampleRate, c.sampleRate), d = n.getChannelData(0);
      for (let i = 0; i < d.length; i++) d[i] = Math.random() * 2 - 1;
      this.rauschen = n;
      const summen = () => { const o = c.createOscillator(), f = c.createBiquadFilter(), g = c.createGain(); o.type = 'sawtooth'; f.type = 'lowpass'; f.frequency.value = 700; g.gain.value = 0; o.connect(f); f.connect(g); g.connect(this.aus); o.start(); return { o, g }; };
      this.fremd = summen(); this.eigen = summen();
    }
    this.weiter();
  },
  weiter() { if (this.ctx && this.ctx.state !== 'running') this.ctx.resume().catch(() => {}); },
  halt() { if (this.ctx) this.ctx.suspend().catch(() => {}); },
  schalte(an) { this.an = an; if (this.ctx) this.aus.gain.setTargetAtTime(an ? .9 : 0, this.ctx.currentTime, .02); },

  // Ein gerolltes "Gurr": Ton um 400 Hz, dessen Lautstärke schnell flattert
  gurrTon(t, dauer, f0, f1, laut, roll) {
    const c = this.ctx, o = c.createOscillator(), o2 = c.createOscillator(), g2 = c.createGain(), f = c.createBiquadFilter(), hk = c.createGain(), flatter = c.createGain(), lfo = c.createOscillator(), lt = c.createGain();
    o.type = 'triangle'; o2.type = 'sawtooth'; g2.gain.value = .22;
    for (const x of [o, o2]) { x.frequency.setValueAtTime(f0, t); x.frequency.linearRampToValueAtTime(f1, t + dauer * .45); x.frequency.linearRampToValueAtTime(f0 * .9, t + dauer); }
    f.type = 'lowpass'; f.frequency.value = 950; f.Q.value = 3;
    flatter.gain.value = roll ? .55 : 1; lfo.frequency.value = 25; lt.gain.value = roll ? .45 : 0; lfo.connect(lt); lt.connect(flatter.gain);
    hk.gain.setValueAtTime(0, t); hk.gain.linearRampToValueAtTime(laut, t + .035); hk.gain.setValueAtTime(laut, t + dauer * .6); hk.gain.linearRampToValueAtTime(0, t + dauer);
    o.connect(f); o2.connect(g2); g2.connect(f); f.connect(flatter); flatter.connect(hk); hk.connect(this.aus);
    for (const x of [o, o2, lfo]) { x.start(t); x.stop(t + dauer + .02); }
  },
  bereit() { return this.ctx && this.ctx.state === 'running'; },
  gurr(leise = 1, hoch = 1) {
    if (!this.bereit()) return;
    const t = this.ctx.currentTime + .01, h = (.94 + Math.random() * .16) * hoch, l = .4 * leise;
    if (Math.random() < .5) { this.gurrTon(t, .17, 370 * h, 400 * h, l * .8, true); this.gurrTon(t + .2, .46, 400 * h, 500 * h, l, true); this.gurrTon(t + .7, .2, 390 * h, 350 * h, l * .7, false); }
    else { this.gurrTon(t, .5, 380 * h, 470 * h, l, true); this.gurrTon(t + .54, .26, 430 * h, 380 * h, l * .8, true); }
  },
  taube(n) {
    if (!this.bereit()) return;
    const t = this.ctx.currentTime, f = 560 * Math.pow(2, [0, 2, 4, 7, 9, 12, 14, 16, 19, 21, 24][Math.min(n, 10)] / 12);
    this.gurrTon(t, .13, f, f * 1.25, .3, true); this.zisch(t, .06, 2600, .1);
  },
  zisch(t, d, f, l, typ = 'bandpass', ziel = this.aus) {
    const c = this.ctx, s = c.createBufferSource(), b = c.createBiquadFilter(), g = c.createGain();
    s.buffer = this.rauschen; s.loop = true; b.type = typ; b.frequency.value = f; g.gain.setValueAtTime(l, t); g.gain.exponentialRampToValueAtTime(.001, t + d);
    s.connect(b); b.connect(g); g.connect(ziel); s.start(t, Math.random()); s.stop(t + d);
  },
  pieps(t, f, d, l, typ = 'square', f2 = f, ziel = this.aus) {
    const c = this.ctx, o = c.createOscillator(), g = c.createGain(); o.type = typ; o.frequency.setValueAtTime(f, t); o.frequency.exponentialRampToValueAtTime(f2, t + d);
    g.gain.setValueAtTime(l, t); g.gain.exponentialRampToValueAtTime(.001, t + d); o.connect(g); g.connect(ziel); o.start(t); o.stop(t + d);
  },
  sprung() { if (this.bereit()) { const t = this.ctx.currentTime; for (let i = 0; i < 3; i++) this.zisch(t + i * .07, .07, 900, .3); this.pieps(t, 300, .18, .1, 'triangle', 620); } },
  ducken() { if (this.bereit()) this.zisch(this.ctx.currentTime, .3, 500, .35); },
  kraft() { if (this.bereit()) [523, 659, 784, 1047].forEach((f, i) => this.pieps(this.ctx.currentTime + i * .07, f, .2, .16, 'triangle')); },
  ramm(n = 1) {      // Aufprall, dazu Klappern wie beim Bowling, mit der Serie immer höher
    if (!this.bereit()) return; const t = this.ctx.currentTime; if (t - (this.letzterRamm || 0) < .045) return; this.letzterRamm = t;
    const h = 1 + Math.min(n, 24) * .035; this.pieps(t, 210, .22, .55, 'triangle', 48); this.zisch(t, .16, 1500 * h, .55);
    for (let i = 0; i < 3; i++) this.pieps(t + .02 + Math.random() * .1, (700 + Math.random() * 900) * h, .05, .09, 'square');
  },
  schuss() { if (this.bereit()) { const t = this.ctx.currentTime; this.gurrTon(t, .09, 760, 1100, .2, true); this.zisch(t, .06, 3000, .2); } },
  blitz() { if (this.bereit()) { const t = this.ctx.currentTime; this.pieps(t, 2400, .12, .12, 'sawtooth', 160); this.zisch(t, .1, 5200, .35, 'highpass'); } },
  // Stadt-Zerstörer
  kinoStart() { if (!this.bereit()) return; const t = this.ctx.currentTime; this.pieps(t, 60, 1.4, .5, 'sawtooth', 240, this.musik); this.zisch(t, 1.4, 180, .8, 'lowpass'); for (let i = 0; i < 4; i++) { this.pieps(t + .35 + i * .22, 74, .2, .9, 'sine', 30); this.zisch(t + .35 + i * .22, .16, 300, .6, 'lowpass'); } },
  kinoSchrei() { if (!this.bereit()) return; const t = this.ctx.currentTime; for (const f of [98, 147, 196, 294, 392]) this.gurrTon(t, 1.15, f, f * 1.5, .3, true); this.zisch(t, 1.6, 260, 1, 'lowpass'); this.pieps(t, 100, 1.2, .9, 'sine', 24); },
  einsturz() { if (!this.bereit()) return; const t = this.ctx.currentTime; if (t - (this.letzterSturz || 0) < .07) return; this.letzterSturz = t; this.zisch(t, .35, 300 + Math.random() * 500, .55, 'lowpass'); this.pieps(t, 110, .2, .3, 'triangle', 36); },
  kinoBonk() { if (!this.bereit()) return; const t = this.ctx.currentTime; this.pieps(t, 170, .35, 1, 'sine', 40); for (let i = 0; i < 9; i++) this.pieps(t + .01 + Math.random() * .22, 2200 + Math.random() * 3800, .09, .08, 'triangle'); this.zisch(t, .25, 6000, .5, 'highpass'); this.gurrTon(t + .22, .2, 170, 200, .5, true); this.gurrTon(t + .45, .35, 190, 250, .5, true); },
  kinoWeg() { if (!this.bereit()) return; const t = this.ctx.currentTime; for (let i = 0; i < 5; i++) this.zisch(t + i * .1, .1, 500 + i * 120, .5); [523, 659, 784, 1047, 1319].forEach((f, i) => this.pieps(t + .1 + i * .07, f, .3, .16, 'triangle')); },
  explosion(g = 1) {
    if (!this.bereit()) return; const t = this.ctx.currentTime; if (g < .5 && t - (this.letzteExpl || 0) < .06) return; this.letzteExpl = t; const l = Math.min(1, .35 + g * .5), d = .35 + g * .9;
    this.pieps(t, 150, d * .6, l, 'sine', 24); this.zisch(t, d, 320, l, 'lowpass'); this.zisch(t, .12, 2200, l * .7); if (g > .9) { this.pieps(t + .05, 70, d, .7, 'triangle', 20); for (let i = 0; i < 8; i++) this.zisch(t + .25 + i * .09, .08, 500 + Math.random() * 1500, .25 * (1 - i / 9)); }
  },
  sausen(t, d, f1, f2, l) { const c = this.ctx, s = c.createBufferSource(), b = c.createBiquadFilter(), g = c.createGain(); s.buffer = this.rauschen; s.loop = true; b.type = 'bandpass'; b.Q.value = 1.4; b.frequency.setValueAtTime(f1, t); b.frequency.exponentialRampToValueAtTime(f2, t + d); g.gain.setValueAtTime(.001, t); g.gain.exponentialRampToValueAtTime(l, t + d * .3); g.gain.exponentialRampToValueAtTime(.001, t + d); s.connect(b); b.connect(g); g.connect(this.aus); s.start(t); s.stop(t + d); },
  jetFlug() { if (!this.bereit()) return; const t = this.ctx.currentTime; this.sausen(t, 1.3, 2600, 260, 1); this.pieps(t, 900, 1.2, .12, 'sawtooth', 160); },
  schleif() { if (!this.bereit()) return; const t = this.ctx.currentTime; if (t - (this.letzterSchleif || 0) < .08) return; this.letzterSchleif = t; this.zisch(t, .12, 2600 + Math.random() * 1500, .3); this.pieps(t, 500 + Math.random() * 500, .1, .06, 'sawtooth', 300); },
  rotor(l) { if (!this.bereit() || l <= .02) return; const t = this.ctx.currentTime; this.zisch(t, .07, 240, .75 * l, 'lowpass'); this.pieps(t, 78, .06, .35 * l, 'triangle', 50); },
  mg() { if (!this.bereit()) return; const t = this.ctx.currentTime; if (t - (this.letztesMg || 0) < .05) return; this.letztesMg = t; this.zisch(t, .045, 1500, .55); this.pieps(t, 260, .05, .22, 'square', 90); },
  rakete() { if (this.bereit()) this.sausen(this.ctx.currentTime, .42, 500, 3400, .9); },
  meteorFall() { if (!this.bereit()) return; const t = this.ctx.currentTime; this.pieps(t + .2, 1500, 2.1, .16, 'sine', 130); this.sausen(t + .6, 1.75, 300, 1700, .7); },
  ufoDa() { if (!this.bereit()) return; const t = this.ctx.currentTime; for (let i = 0; i < 6; i++) this.pieps(t + i * .17, i % 2 ? 620 : 880, .2, .14, 'sine', i % 2 ? 880 : 620); this.sausen(t, .9, 3000, 500, .4); },
  ufoStrahl() { if (!this.bereit()) return; const t = this.ctx.currentTime; for (let i = 0; i < 16; i++) this.pieps(t + i * .15, 180 + i * 16, .17, .16, 'sawtooth', 260 + i * 18, this.musik); for (let i = 0; i < 12; i++) this.pieps(t + .9 + i * .12, 300 + i * 30, .09, .1, 'sine', 900 + i * 30); },
  ruelps() { if (!this.bereit()) return; const t = this.ctx.currentTime; this.gurrTon(t, .5, 120, 88, .9, true); this.zisch(t, .4, 420, .35); },
  ufoWeg() { if (!this.bereit()) return; const t = this.ctx.currentTime; this.pieps(t, 300, .35, .25, 'sine', 3600); this.sausen(t, .5, 600, 5000, .6); },
  monster() { if (!this.bereit()) return; const t = this.ctx.currentTime; for (const [f, z] of [[233, .15], [294, .15], [233, .55], [294, .55]]) this.pieps(t + z, f, .3, .3, 'sawtooth'); this.pieps(t + .2, 55, 2.6, .5, 'sawtooth', 190, this.musik); for (let i = 0; i < 9; i++) this.pieps(t + .7 + i * .2, 80, .16, .55, 'sine', 32); },
  plopp(n) { if (this.bereit()) this.pieps(this.ctx.currentTime, 280 + n * 9, .09, .16, 'sine', 620 + n * 12); },
  stampf() { if (this.bereit()) this.pieps(this.ctx.currentTime, 90, .18, .7, 'sine', 34); },
  schrei() { if (this.bereit()) { const t = this.ctx.currentTime; for (const f of [196, 294, 392, 588]) this.gurrTon(t, 1, f, f * 1.4, .3, true); this.zisch(t, .8, 500, .6, 'lowpass'); this.pieps(t, 120, .8, .6, 'sine', 30); } },
  rempler() { if (this.bereit()) this.pieps(this.ctx.currentTime, 150, .15, .4, 'triangle', 80); },
  crash() {
    if (!this.bereit()) return; const t = this.ctx.currentTime;
    this.zisch(t, .5, 700, .9, 'lowpass'); this.pieps(t, 140, .4, .6, 'triangle', 40);
    for (let i = 0; i < 7; i++) this.zisch(t + .15 + i * .08, .07, 1100, .3);
    this.gurrTon(t + .35, .8, 420, 250, .4, true);
  },
  // eigen: 0..1 Fahrt auf dem Lime, fremd: 0..1 Nähe des nächsten Scooters
  motor(eigen, fremd, hoehe) {
    if (!this.ctx) return; const t = this.ctx.currentTime;
    this.eigen.g.gain.setTargetAtTime(eigen * .07, t, .08); this.eigen.o.frequency.setTargetAtTime(110 + 70 * eigen, t, .2);
    this.fremd.g.gain.setTargetAtTime(fremd * .13, t, .05); this.fremd.o.frequency.setTargetAtTime(hoehe, t, .05);
  },
  // Wo wir im Takt sind: 1 genau auf dem Schlag, fällt dann ab
  puls() { if (!this.bereit() || !this.schritt) return 0; const q = this.takt - (this.naechster - this.ctx.currentTime) / this.schritt; return Math.exp(-((q / 4 % 1 + 1) % 1) * 4.5); },
  kurve(perfekt) { if (!this.bereit()) return; const t = this.ctx.currentTime; this.zisch(t, .35, 1500, .5); this.pieps(t, 330, .22, .14, 'triangle', 880); if (perfekt) [1047, 1319, 1568].forEach((f, i) => this.pieps(t + .06 + i * .05, f, .18, .13, 'triangle')); },
  knapp() { if (!this.bereit()) return; const t = this.ctx.currentTime; this.zisch(t, .28, 2300, .6); this.pieps(t + .04, 988, .12, .15, 'triangle'); this.pieps(t + .11, 1480, .25, .15, 'triangle'); },
  stufe(n) { if (!this.bereit()) return; const t = this.ctx.currentTime, f = 392 * Math.pow(2, n / 12); [1, 1.25, 1.5, 2].forEach((q, i) => this.pieps(t + i * .045, f * q, .2, .12, 'square', f * q, this.musik)); },
  dose() { if (!this.bereit()) return; const t = this.ctx.currentTime; this.zisch(t, .05, 3000, .7); this.zisch(t + .06, .45, 6500, .35, 'highpass'); this.pieps(t + .1, 420, .3, .15, 'triangle', 1250); },
  rausch() {        // Dreistimmiges Gurren mit Anlauf
    if (!this.bereit()) return; const t = this.ctx.currentTime;
    this.pieps(t, 110, .5, .3, 'sawtooth', 880, this.musik); this.zisch(t, .5, 4000, .3, 'highpass');
    [392, 494, 587].forEach(f => { this.gurrTon(t + .3, .22, f, f * 1.06, .22, true); this.gurrTon(t + .55, .7, f * 1.12, f * 1.35, .26, true); }); this.pieps(t + .5, 150, .5, .8, 'sine', 38);
  },
  // stufe: 1 bis 8, je höher die Kombo, desto mehr Instrumente und Tempo
  beat(stufe, rausch) {
    if (!this.bereit()) return;
    const c = this.ctx, s = this.schritt = 60 / (134 + stufe * 3 + (rausch ? 16 : 0)) / 4;
    if (this.naechster < c.currentTime) this.naechster = c.currentTime + .05;
    while (this.naechster < c.currentTime + .15) {
      const i = this.takt % 16, takt = (this.takt >> 4) % 4, t = this.naechster + (i % 2 && !rausch ? s * .18 : 0), Z = this.musik;
      const grund = [98, 116.54, 130.81, 87.31][takt], voll = rausch || stufe >= 5;
      if (i % 4 === 0 || (i === 10 && voll)) this.pieps(t, 140, .16, 1, 'sine', 42, Z);
      if (i % 8 === 4) { this.zisch(t, .13, 1900, .6, 'bandpass', Z); if (voll) this.zisch(t, .2, 3800, .3, 'bandpass', Z); }
      if (i % 4 === 2 || (stufe >= 2 && i % 2 === 0) || voll) this.zisch(t, i % 4 === 2 ? .07 : .03, 7500, .25, 'highpass', Z);
      if (rausch ? i % 4 !== 0 : [0, 3, 6, 8, 11, 14].includes(i)) this.pieps(t, grund * (i === 11 ? 1.5 : i === 6 ? 2 : 1), .15, rausch ? .42 : .6, rausch ? 'sawtooth' : 'triangle', undefined, Z);
      if (i === 4 || i === 12 || i === 7) for (const q of [4, 5, 6]) this.pieps(t, grund * q, .11, .09, 'triangle', undefined, Z);
      if (stufe >= 3 || rausch) { const a = [4, 6, 8, 10, 12, 10, 8, 6][(this.takt * (rausch ? 1 : .5) | 0) % 8]; if (rausch || i % 2 === 0) this.pieps(t, grund * a, .09, rausch ? .1 : .06, 'square', undefined, Z); }
      this.takt++; this.naechster += s;
    }
  },
};
