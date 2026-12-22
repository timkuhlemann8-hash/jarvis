"use strict";
const $ = (id) => document.getElementById(id);
const store = {
  get: (k) => { try { return localStorage.getItem(k); } catch { return null; } },
  set: (k, v) => { try { localStorage.setItem(k, v); } catch { /* privater Modus */ } },
};
const key = new URLSearchParams(location.hash.slice(1)).get("k") || store.get("k") || "";
if (key) store.set("k", key);

async function api(path, body) {
  const r = await fetch(path, {
    method: body ? "POST" : "GET",
    headers: { "X-Jarvis-Token": key, ...(body && { "Content-Type": "application/json" }) },
    body: body && JSON.stringify(body),
  });
  if (r.status === 401) throw new Error("Bitte öffne Jarvis über das Symbol auf dem Desktop.");
  if (!r.ok) throw new Error((await r.text()).trim());
  return r.status === 204 ? null : r.json();
}

/* ---------- Zustand ---------- */
let state = "idle";
const form = createForm($("form3d"), $("talk"));
const idleText = () => (wake ? "Sag „Jarvis“ oder tippe" : "Tippen und sprechen");
function setState(s, text) {
  state = form.state = s;
  if (s === "listening") startMeter(); else stopMeter();
  document.body.dataset.state = s;
  $("status").textContent = text || { idle: idleText(), listening: "Ich höre", thinking: "Einen Moment", speaking: "Tippen zum Unterbrechen" }[s];
  $("orb").setAttribute("aria-label", s === "listening" ? "Aufhören" : s === "speaking" ? "Unterbrechen" : "Sprechen");
}
function showAnswer(text, image) {
  const a = $("answer");
  // Jedes Wort einzeln, damit es beim Sprechen aufleuchten kann.
  a.replaceChildren(...text.split(/(\s+)/).map((w) => {
    if (!w.trim()) return w;
    const e = document.createElement("span"); e.textContent = w; return e;
  }));
  a.className = text.length > 220 || text.includes("\n") ? "long" : text.length > 60 ? "mid" : "";
  $("talk").scrollTop = 0;
  $("shotLink").hidden = !image;
  if (image) { $("shot").src = image; $("shotLink").href = image; }
}

/* ---------- Sprechen ---------- */
const synth = window.speechSynthesis;
let voices = [];
const niceVoices = ["Conrad", "Killian", "Florian", "Markus", "Stefan", "Martin", "Viktor", "Yannick"];
function loadVoices() {
  voices = (synth?.getVoices() || []).filter((v) => v.lang.toLowerCase().startsWith("de"));
}
function voice() {
  const saved = voices.find((v) => v.name === store.get("voice"));
  if (saved) return saved;
  for (const n of niceVoices) { const v = voices.find((x) => x.name.includes(n)); if (v) return v; }
  return voices[0];
}
if (synth) { loadVoices(); synth.addEventListener?.("voiceschanged", loadVoices); }

// Lässt die Wörter der Antwort aufleuchten und gibt der Lichtform den Takt.
let stopWords = () => {};
function followWords(text) {
  stopWords();
  const box = $("answer"), spans = [...box.querySelectorAll("span")], starts = [...text.matchAll(/\S+/g)].map((m) => m.index);
  let next = 0, timer = 0, over = false;
  box.classList.add("voice");
  const one = () => {
    const s = spans[next++];
    s.classList.add("said"); form.word(s.textContent.length);
    if (box.classList.contains("long")) s.scrollIntoView({ block: "nearest" });
  };
  const step = () => {
    if (over || next >= spans.length) return;
    const w = spans[next].textContent;
    one(); timer = setTimeout(step, 90 + w.length * 58 + (/[.,!?:]$/.test(w) ? 260 : 0));
  };
  const done = stopWords = () => {
    if (over) return;
    over = true; clearTimeout(timer); box.classList.remove("voice");
  };
  return { upTo(i) { while (!over && next < spans.length && starts[next] <= i) one(); }, guess: step, done };
}

let speakRun = 0;
function speak(text) {
  const run = ++speakRun;
  if (!synth || !text) return Promise.resolve(true);
  synth.cancel();
  setState("speaking");
  return new Promise((done) => {
    const u = new SpeechSynthesisUtterance(text);
    u.lang = "de-DE";
    const v = voice();
    if (v) u.voice = v;
    u.rate = 1.05;
    const words = followWords(text);
    let guessing = 0;
    // Die Stimme meldet jedes Wort. Tut sie das nicht, wird der Takt geschätzt.
    u.onstart = () => { guessing = setTimeout(words.guess, 900); };
    u.onboundary = (e) => { if (e.name && e.name !== "word") return; clearTimeout(guessing); words.upTo(e.charIndex); };
    // Manche Browser melden das Ende nicht: spätestens dann geht es weiter.
    const t = setTimeout(end, 4000 + text.length * 110);
    function end() { clearTimeout(t); clearTimeout(guessing); words.done(); if (run === speakRun) setState("idle"); done(run === speakRun); }
    u.onend = u.onerror = end;
    speak.last = u; // verhindert, dass der Browser das Objekt vorzeitig wegräumt
    synth.speak(u);
  });
}
function hush() { speakRun++; synth?.cancel(); stopWords(); setState("idle"); }

/* ---------- Zuhören ---------- */
// Die Lichtform folgt deiner Stimme. Nur wenn das Mikrofon schon erlaubt ist.
let meter = null;
async function startMeter() {
  if (meter) return;
  const m = meter = {};
  try {
    if ((await navigator.permissions.query({ name: "microphone" })).state !== "granted" || meter !== m) return;
    const stream = await navigator.mediaDevices.getUserMedia({ audio: true });
    if (meter !== m) return stream.getTracks().forEach((t) => t.stop());
    m.stream = stream; m.ac = new AudioContext();
    const an = m.ac.createAnalyser(), buf = new Uint8Array(512);
    an.fftSize = 512; m.ac.createMediaStreamSource(stream).connect(an);
    (function read() {
      if (meter !== m) return;
      an.getByteTimeDomainData(buf);
      let sum = 0; for (const x of buf) sum += (x - 128) ** 2;
      form.voice += (Math.min(1, Math.sqrt(sum / 512) / 22) - form.voice) * 0.35;
      requestAnimationFrame(read);
    })();
  } catch { /* dann eben ohne Pegel */ }
}
function stopMeter() {
  const m = meter; meter = null; form.voice = 0;
  if (m) { m.stream?.getTracks().forEach((t) => t.stop()); m.ac?.close(); }
}

const SR = window.SpeechRecognition || window.webkitSpeechRecognition;
const canListen = SR && window.isSecureContext;
let rec = null, wake = store.get("wake") === "1" && Boolean(SR);

function stopRec() { const r = rec; rec = null; if (r) { r.onend = r.onresult = r.onerror = null; r.abort(); } }

function listen(keepAnswer) {
  if (!canListen) {
    $("input").focus();
    $("status").textContent = "Dieser Browser kann nicht zuhören. Installiere Edge oder Chrome.";
    return;
  }
  hush(); stopRec();
  const r = rec = new SR();
  r.lang = "de-DE"; r.interimResults = true;
  let final = "", problem = "";
  r.onresult = (e) => {
    final = "";
    let all = "";
    for (const x of e.results) { all += x[0].transcript; if (x.isFinal) final += x[0].transcript; }
    $("heard").textContent = all;
    form.word(4);
  };
  r.onerror = (e) => { problem = e.error; };
  r.onend = () => {
    if (rec !== r) return;
    rec = null;
    if (final.trim()) return void send(final);
    setState("idle", {
      "not-allowed": "Das Mikrofon ist gesperrt. Erlaube es im Browser.",
      "service-not-allowed": "Das Mikrofon ist gesperrt. Erlaube es im Browser.",
      "audio-capture": "Ich finde kein Mikrofon.",
      network: "Die Spracherkennung braucht Internet.",
    }[problem] || "Ich habe nichts gehört");
    if (!["not-allowed", "service-not-allowed", "audio-capture"].includes(problem)) setTimeout(watch, 600);
  };
  $("heard").textContent = "";
  if (keepAnswer !== true) showAnswer("");
  setState("listening", keepAnswer === true ? "Ja oder Nein?" : "");
  try { r.start(); } catch { rec = null; setState("idle"); }
}

// Dauerhaft auf „Jarvis“ warten. Neustart nach jeder Pause des Browsers.
let watchTimer = 0, fails = 0;
function watch() {
  clearTimeout(watchTimer);
  if (!wake || !canListen || rec || state !== "idle") return;
  const r = rec = new SR();
  r.lang = "de-DE"; r.continuous = true; r.interimResults = false;
  const began = Date.now();
  r.onresult = (e) => {
    const said = e.results[e.results.length - 1][0].transcript;
    const m = said.match(/\b(?:jarvis|dscharwis|javis|jarwis|travis)\b[\s,.!?]*(.*)$/i);
    if (!m) return;
    stopRec();
    if (m[1].trim()) { $("heard").textContent = m[1]; send(m[1]); } else listen();
  };
  r.onerror = (e) => {
    if (["not-allowed", "service-not-allowed", "audio-capture"].includes(e.error)) {
      wake = false; setState("idle", "Das Mikrofon ist gesperrt oder fehlt");
    }
  };
  r.onend = () => {
    if (rec !== r) return;
    rec = null;
    fails = Date.now() - began < 1500 ? fails + 1 : 0;
    watchTimer = setTimeout(watch, Math.min(30000, 300 * 2 ** fails));
  };
  try { r.start(); } catch { rec = null; }
}

/* ---------- Befehl schicken ---------- */
let busy = false;
async function send(text, quiet) {
  text = text.trim();
  if (!text || busy) return;
  busy = true;
  hush(); stopRec();
  $("heard").textContent = text; showAnswer("");
  setState("thinking");
  let reply;
  try { reply = await api("api/say", { text }); }
  catch (e) { reply = { text: e instanceof TypeError ? "Jarvis ist aus. Öffne ihn über das Symbol auf dem Desktop." : e.message }; }
  busy = false;
  showAnswer(reply.text, reply.image);
  if (quiet) { setState("idle"); return; }
  const finished = await speak(reply.text);
  if (finished && reply.ask && canListen) listen(true); else if (state === "idle") watch();
}

$("orb").onclick = () => {
  if (state === "listening") { stopRec(); setState("idle"); watch(); }
  else if (state === "speaking") { hush(); watch(); }
  else if (state === "idle") listen();
};
$("form").onsubmit = (e) => {
  e.preventDefault();
  const t = $("input").value;
  if (!t.trim() || busy) return;
  $("input").value = "";
  send(t);
};
document.addEventListener("keydown", (e) => {
  if (document.querySelector("dialog[open]") || e.target.matches("input, button, a")) return;
  if (e.code === "Space") { e.preventDefault(); $("orb").click(); }
});

/* ---------- Meldungen vom PC ---------- */
function chime() {
  try {
    const ac = chime.ac ||= new AudioContext();
    [660, 880, 660, 880].forEach((f, i) => {
      const o = ac.createOscillator(), g = ac.createGain(), t = ac.currentTime + i * 0.22;
      o.frequency.value = f; o.connect(g).connect(ac.destination);
      g.gain.setValueAtTime(0.0001, t); g.gain.exponentialRampToValueAtTime(0.25, t + 0.02); g.gain.exponentialRampToValueAtTime(0.0001, t + 0.2);
      o.start(t); o.stop(t + 0.21);
    });
  } catch { /* ohne Ton */ }
}
let seen = "", offline = false, gone = 0;
if (key) {
  const es = new EventSource("api/events?k=" + encodeURIComponent(key));
  es.onerror = () => {
    // Bei einem Update ist Jarvis nur ein paar Sekunden weg.
    gone ||= setTimeout(() => { offline = true; $("heard").textContent = ""; showAnswer("Jarvis ist aus. Öffne ihn über das Symbol auf dem Desktop."); }, 10000);
    if (es.readyState === 2) setTimeout(() => location.reload(), 3000);
  };
  es.onmessage = (m) => {
    const e = JSON.parse(m.data);
    if (e.type === "version") {
      clearTimeout(gone); gone = 0;
      $("ver").textContent = "Version " + e.text;
      if (store.get("v") !== e.text) { store.set("v", e.text); if (seen && seen !== e.text) location.reload(); }
      seen = e.text;
      if (offline) { offline = false; showAnswer("Was soll ich tun?"); }
      return;
    }
    if (e.type === "update") {
      $("updText").textContent = "Version " + e.text + " ist da."; $("update").hidden = false;
      return;
    }
    if (e.type === "listen") { if (!busy && state !== "listening") listen(); return; }
    if (busy || state === "listening") { chime(); showAnswer(e.text); return; }
    stopRec(); $("heard").textContent = ""; showAnswer(e.text); chime();
    setTimeout(async () => { if (state === "idle") { await speak(e.text); watch(); } }, 1000);
  };
} else showAnswer("Bitte öffne Jarvis über das Symbol auf dem Desktop.");

document.querySelectorAll("#remote button").forEach((b) => { b.onclick = () => send(b.dataset.say, true); });
$("updBtn").onclick = async () => {
  $("updBtn").disabled = true; $("updText").textContent = "Wird aktualisiert";
  try { await api("api/update", {}); setTimeout(() => { $("updBtn").disabled = false; }, 15000); }
  catch (e) { $("updText").textContent = e.message; $("updBtn").disabled = false; }
};

/* ---------- Einstellungen ---------- */
document.querySelectorAll("[data-close]").forEach((b) => { b.onclick = () => b.closest("dialog").close(); });
$("openSettings").onclick = async () => {
  $("setError").textContent = "";
  try { fillSettings(await api("api/settings")); $("settings").showModal(); } catch (e) { showAnswer(e.message); }
};
function options(el, list, value) {
  el.replaceChildren(...list.map(([v, t]) => new Option(t, v, false, v === value)));
}
function fillSettings(s) {
  $("sName").value = s.name; $("sCity").value = s.city; $("sAuto").checked = s.autostart; $("sWake").checked = wake; $("sWake").disabled = !SR;
  $("sKey").value = ""; $("sKey").placeholder = s.hasKey ? "Ist gespeichert" : "sk-ant-…"; $("delKey").hidden = !s.hasKey;
  options($("sModel"), Object.entries(s.models).sort((a, b) => (b[0].includes("opus") - a[0].includes("opus")) || (b[0].includes("sonnet") - a[0].includes("sonnet"))), s.model);
  options($("sVoice"), voices.length ? voices.map((v) => [v.name, v.name.replace(/^Microsoft | Online \(Natural\)| - German.*$/g, "")]) : [["", "Keine deutsche Stimme gefunden"]], voice()?.name);
}
$("setForm").onsubmit = async (e) => {
  e.preventDefault();
  const body = { name: $("sName").value, city: $("sCity").value, model: $("sModel").value, autostart: $("sAuto").checked };
  if ($("sKey").value.trim()) body.key = $("sKey").value.trim();
  try {
    await api("api/settings", body);
    if ($("sVoice").value) store.set("voice", $("sVoice").value);
    wake = $("sWake").checked; store.set("wake", wake ? "1" : "0");
    if (!wake) stopRec();
    $("settings").close(); setState("idle"); watch();
  } catch (err) { $("setError").textContent = err.message; }
};
$("delKey").onclick = async () => {
  try { await api("api/settings", { key: "" }); $("delKey").hidden = true; $("sKey").placeholder = "sk-ant-…"; } catch (e) { $("setError").textContent = e.message; }
};
$("quit").onclick = async () => {
  try { await api("api/quit", {}); } catch { /* ist schon weg */ }
  $("settings").close(); stopRec(); wake = false; showAnswer("Jarvis ist aus. Du kannst das Fenster schließen."); setState("idle", ""); window.close();
};

/* ---------- Selbsttest ---------- */
let report = "";
$("check").onclick = async () => {
  $("check").disabled = true; $("check").textContent = "Test läuft";
  try {
    const r = await api("api/check", {});
    r.lines.push({ name: "Spracherkennung", ok: Boolean(canListen), info: canListen ? "vorhanden" : "fehlt" }, { name: "Deutsche Stimme", ok: voices.length > 0, info: voice()?.name || "fehlt" });
    $("lines").replaceChildren(...r.lines.map((l) => {
      const li = document.createElement("li"), d = document.createElement("div"), s = document.createElement("span");
      li.className = l.ok ? "" : "bad"; s.textContent = l.info; d.append(l.name + " ", s); li.append(d);
      return li;
    }));
    report = `Jarvis ${r.version}\n` + r.lines.map((l) => `${l.ok ? "ok    " : "FEHLER"} ${l.name}: ${l.info}`).join("\n") + "\n\nLetzte Befehle:\n" + r.log;
    $("result").hidden = false;
  } catch (e) { $("setError").textContent = e.message; }
  $("check").disabled = false; $("check").textContent = "Selbsttest starten";
};
$("copyCheck").onclick = async () => {
  try { await navigator.clipboard.writeText(report); $("copyCheck").textContent = "Kopiert"; } catch { $("copyCheck").textContent = "Kopieren ging nicht"; }
  setTimeout(() => { $("copyCheck").textContent = "Ergebnis kopieren"; }, 2000);
};

setState("idle"); watch();
