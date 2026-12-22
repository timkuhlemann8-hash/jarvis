"use strict";
const $ = (id) => document.getElementById(id);
const store = {
  get: (k) => { try { return localStorage.getItem(k); } catch { return null; } },
  set: (k, v) => { try { localStorage.setItem(k, v); } catch { /* privater Modus */ } },
};
const key = new URLSearchParams(location.hash.slice(1)).get("k") || store.get("k") || "";
if (key) store.set("k", key);

async function api(path, body, method) {
  const r = await fetch(path, {
    method: method || (body ? "POST" : "GET"),
    headers: { "X-Jarvis-Token": key, ...(body && { "Content-Type": "application/json" }) },
    body: body && JSON.stringify(body),
  });
  if (r.status === 401) throw new Error("Bitte öffne Jarvis über das Symbol auf dem Desktop.");
  if (!r.ok) throw new Error((await r.text()).trim());
  return r.status === 204 ? null : r.json();
}

/* ---------- Zustand ---------- */
let state = "idle", busy = false, wake = false, doing = "";
const form = createForm($("form3d"), $("orb"));
const idleText = () => (wake ? "Sag „Jarvis“ oder tippe" : "Tippen und sprechen");
function setState(s, text) {
  if (s === "idle" && busy) s = "thinking"; // die Aufgabe läuft noch
  state = form.state = s;
  if (s === "listening") startMeter(); else stopMeter();
  document.body.dataset.state = s;
  $("status").textContent = text || { idle: idleText(), listening: "Ich höre zu", thinking: doing || "Einen Moment", speaking: "Tippen zum Unterbrechen" }[s];
  const label = s === "listening" ? "Aufhören" : s === "speaking" ? "Unterbrechen" : "Sprechen";
  $("orb").setAttribute("aria-label", label); $("mic").setAttribute("aria-label", label);
}
function setBusy(on) { busy = on; if (on) doing = ""; $("stop").hidden = !on; }
function showAnswer(text) {
  const a = $("answer");
  // Jedes Wort einzeln, damit es beim Sprechen aufleuchten kann.
  a.replaceChildren(...text.split(/(\s+)/).map((w) => {
    if (!w.trim()) return w;
    const e = document.createElement("span"); e.textContent = w; return e;
  }));
  a.className = text.length > 220 || text.includes("\n") ? "long" : text.length > 70 ? "mid" : "";
  $("talk").scrollTop = 0;
}

/* ---------- Chat ---------- */
const el = (tag, cls, ...kids) => { const e = document.createElement(tag); if (cls) e.className = cls; e.append(...kids); return e; };
// Links und **fett** in einer Zeile. Alles bleibt Text, nie HTML.
function inline(text) {
  return text.split(/(\[[^\]\n]+\]\(https?:\/\/[^\s)]+\)|https?:\/\/[^\s<>"]+[^\s<>".,;:!?)]|\*\*[^*\n]+\*\*|`[^`\n]+`)/).map((t, i) => {
    if (i % 2 === 0) return t.replace(/\*\*/g, "");
    if (t.startsWith("**")) return el("strong", "", t.slice(2, -2));
    if (t.startsWith("`")) return el("code", "", t.slice(1, -1));
    const m = t.match(/^\[(.+)\]\((.+)\)$/), a = el("a", "", m ? m[1] : t.replace(/^https?:\/\/(www\.)?/, "").slice(0, 60));
    a.href = m ? m[2] : t; a.target = "_blank"; a.rel = "noreferrer";
    return a;
  });
}
function rich(text) {
  const out = [];
  text.split(/^```.*$/m).forEach((part, i) => {
    if (i % 2) {
      const b = el("button", "", "Kopieren"), code = part.replace(/^\n|\n$/g, "");
      b.type = "button";
      b.onclick = () => copy(code, b);
      out.push(el("div", "code", b, el("pre", "", code)));
      return;
    }
    let list = null, para = [];
    const flush = () => { if (para.length) out.push(el("p", "", ...inline(para.join("\n")))); para = []; };
    for (const l of part.split("\n")) {
      const item = l.match(/^\s*(?:[-*•]|\d+[.)])\s+(.*)$/), head = l.match(/^#{1,4}\s+(.*)$/);
      if (item) { flush(); if (!list) out.push(list = el("ul")); list.append(el("li", "", ...inline(item[1]))); continue; }
      list = null;
      if (head) { flush(); out.push(el("h4", "", ...inline(head[1]))); } else if (l.trim()) para.push(l); else flush();
    }
    flush();
  });
  return out;
}
async function copy(text, b) {
  const old = b.textContent;
  try { await navigator.clipboard.writeText(text); b.textContent = "Kopiert"; } catch { b.textContent = "Ging nicht"; }
  setTimeout(() => { b.textContent = old; }, 2000);
}
function addMessage(who, text, more, image) {
  $("empty").hidden = true;
  const m = el("div", "msg " + who, ...(who === "me" ? [text] : [el("p", "", text), ...rich(more || "")]));
  if (image) {
    const i = el("img"), a = el("a", "", i);
    i.src = image; i.alt = "Dein Bildschirm"; a.href = image; a.download = "Bildschirm.jpg"; m.append(a);
  }
  const c = $("chat");
  c.append(m);
  while (c.querySelectorAll(".msg").length > 200) c.querySelector(".msg").remove();
  // Lange Antworten von oben lesen, sonst ans Ende.
  c.scrollTop = m.offsetHeight > c.clientHeight ? m.offsetTop - c.offsetTop : c.scrollHeight;
  if (more) { tab("chat"); if (innerWidth <= 1080) document.body.dataset.panel = "side"; }
}
function tab(name) {
  $("tabChat").setAttribute("aria-selected", name === "chat"); $("tabWork").setAttribute("aria-selected", name === "work");
  $("chat").hidden = name !== "chat"; $("work").hidden = name !== "work";
}
$("tabChat").onclick = () => tab("chat"); $("tabWork").onclick = () => tab("work");
function panel(name) {
  const now = document.body.dataset.panel === name ? "" : name;
  document.body.dataset.panel = now;
  $("showSystem").setAttribute("aria-pressed", now === "system"); $("showSide").setAttribute("aria-pressed", now === "side");
  if (now === "system") stats();
}
$("showSystem").onclick = () => panel("system"); $("showSide").onclick = () => panel("side");

/* ---------- Ablauf ---------- */
function showStep(e) {
  $("noSteps").hidden = true;
  let li = e.id && document.getElementById("s" + e.id);
  if (!li) {
    const d = e.time ? new Date(e.time) : new Date();
    const same = d.toDateString() === new Date().toDateString();
    li = el("li", "", el("span", "", e.text), el("time", "", d.toLocaleString("de-DE", same ? { hour: "2-digit", minute: "2-digit" } : { day: "2-digit", month: "2-digit" })));
    if (e.id) li.id = "s" + e.id;
    $("steps").prepend(li);
    while ($("steps").children.length > 200) $("steps").lastChild.remove();
  }
  li.className = e.state;
  if (e.detail) li.firstChild.append(el("small", "", e.detail));
}
function showPlan(steps) {
  $("planBox").hidden = !steps?.length;
  $("plan").replaceChildren(...(steps || []).map((s) => el("li", { "läuft": "run", fertig: "ok" }[s.state] || "", el("span", "", s.text))));
}

/* ---------- PC-Werte ---------- */
async function stats() {
  if (document.hidden || !key || !$("system").offsetParent) return;
  try {
    const s = await api("api/stats");
    for (const k of ["cpu", "ram", "disk"]) { $(k).textContent = s[k] + " %"; $(k + "Bar").value = s[k]; }
    $("song").textContent = s.music || "Es läuft nichts";
    $("procs").replaceChildren(...(s.procs || []).map((p) => el("li", "", el("b", "", p.name), el("span", "", p.cpu + " %"), el("span", "", p.mb + " MB"))));
  } catch { /* beim nächsten Mal */ }
}
setInterval(stats, 3000); addEventListener("visibilitychange", stats);

/* ---------- Sprechen ---------- */
const synth = window.speechSynthesis;
let voices = [];
const niceVoices = ["FlorianMultilingual", "Conrad", "Killian", "Florian", "Markus", "Stefan", "Martin", "Viktor", "Yannick"];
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
let rec = null;

function stopRec() { const r = rec; rec = null; if (r) { r.onend = r.onresult = r.onerror = null; r.abort(); } }

function listen(hint) {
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
    if (final.trim()) return void (question ? voiceAnswer(final) : send(final));
    if (question) return setState("idle");
    setState("idle", {
      "not-allowed": "Das Mikrofon ist gesperrt. Erlaube es im Browser.",
      "service-not-allowed": "Das Mikrofon ist gesperrt. Erlaube es im Browser.",
      "audio-capture": "Ich finde kein Mikrofon.",
      network: "Die Spracherkennung braucht Internet.",
    }[problem] || "Ich habe nichts gehört");
    if (!["not-allowed", "service-not-allowed", "audio-capture"].includes(problem)) setTimeout(watch, 600);
  };
  $("heard").textContent = "";
  if (!hint) showAnswer("");
  setState("listening", hint || "");
  try { r.start(); } catch { rec = null; setState("idle"); }
}

// Dauerhaft auf „Jarvis“ warten. Neustart nach jeder Pause des Browsers.
let watchTimer = 0, fails = 0;
function watch() {
  clearTimeout(watchTimer);
  if (!wake || !canListen || rec || question || !["idle", "thinking"].includes(state)) return;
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
const pause = (ms) => new Promise((r) => setTimeout(r, ms));
async function run(text) {
  const { id } = await api("api/say", { text });
  for (let misses = 0; ;) {
    try {
      const r = await api("api/reply?id=" + id);
      if (r) return r;
      misses = 0;
    } catch (e) {
      if (!(e instanceof TypeError) || ++misses > 5) throw e;
      await pause(1500);
    }
  }
}
async function send(text, quiet) {
  text = text.trim();
  if (!text) return;
  const beside = busy; // während einer Aufgabe: Stopp, lauter, leiser …
  hush(); stopRec();
  if (!quiet) addMessage("me", text);
  $("heard").textContent = text; showAnswer("");
  if (!beside) { setBusy(true); showPlan(); }
  setState("thinking");
  let reply;
  try { reply = await run(text); }
  catch (e) { reply = { text: e instanceof TypeError ? "Jarvis ist aus. Öffne ihn über das Symbol auf dem Desktop." : e.message }; }
  if (!beside) setBusy(false);
  if (!quiet) addMessage("bot", reply.text, reply.more, reply.image);
  showAnswer(reply.text);
  if (quiet) { setState("idle"); setTimeout(stats, 600); return; }
  const finished = await speak(reply.text);
  if (finished && reply.ask && canListen && !question) listen("Ich höre auf deine Antwort"); else watch();
}
async function stopAll() {
  hush(); stopRec();
  try { await api("api/stop", {}); } catch { /* dann läuft nichts */ }
}
$("stop").onclick = stopAll;

$("orb").onclick = $("mic").onclick = () => {
  if (state === "listening") { stopRec(); setState("idle"); watch(); }
  else if (state === "speaking") { hush(); watch(); }
  else listen();
};
$("form").onsubmit = (e) => {
  e.preventDefault();
  const t = $("input").value;
  if (!t.trim()) return;
  $("input").value = "";
  send(t);
};
document.querySelectorAll("[data-try]").forEach((b) => { b.onclick = () => send(b.textContent); });

/* ---------- Rückfragen ---------- */
let question = null;
async function askUser(e) {
  if (question?.id === e.id) return;
  question = e;
  $("askText").textContent = e.text; $("askDetail").textContent = e.detail || "";
  $("askHint").textContent = canListen ? "Du kannst auch Ja oder Nein sagen." : "";
  hush(); stopRec();
  if ($("settings").open) $("settings").close();
  if (!$("ask").open) $("ask").showModal();
  $("askNo").focus();
  const done = await speak(e.text);
  if (done && question === e && canListen) listen("Ja oder Nein?");
}
async function answerUser(yes) {
  const q = question;
  if (!q) return;
  closeQuestion();
  try { await api("api/confirm", { id: q.id, yes }); } catch { /* schon erledigt */ }
}
function closeQuestion() { question = null; $("heard").textContent = ""; hush(); stopRec(); if ($("ask").open) $("ask").close(); setState("idle"); watch(); }
function voiceAnswer(text) {
  const t = text.toLowerCase().replace(/[.,!?]/g, " ").trim();
  if (/^(?:stopp?|abbrechen)$/.test(t)) { answerUser(false); return stopAll(); }
  if (/^(?:nein|nee|nö|ne|lass|nicht)(?=\s|$)/.test(t)) return answerUser(false);
  if (/^(?:ja|jo|jep|jawohl|okay|ok|klar|mach das|gerne?)(?=\s|$)/.test(t) && !/\b(?:nicht|nein|kein\w*|aber|warte)\b/.test(t)) return answerUser(true);
  listen("Das habe ich nicht verstanden. Ja oder Nein?");
}
$("askYes").onclick = () => answerUser(true); $("askNo").onclick = () => answerUser(false);
$("ask").addEventListener("cancel", (e) => { e.preventDefault(); answerUser(false); });

document.addEventListener("keydown", (e) => {
  if (document.querySelector("dialog[open]") || e.target.matches("input, button, a")) return;
  if (e.code === "Space") { e.preventDefault(); $("orb").click(); }
  if (e.key === "Escape") { if (busy) stopAll(); else if (state !== "idle") { hush(); stopRec(); setState("idle"); watch(); } }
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
    if (e.type === "confirm") return void askUser(e);
    if (e.type === "confirmed") { if (question?.id === e.id) closeQuestion(); return; }
    if (e.type === "step") {
      showStep(e);
      if (e.state === "run") { doing = e.text; if (state === "thinking") $("status").textContent = doing; }
      return;
    }
    if (e.type === "plan") { showPlan(e.plan); if (!$("chat").querySelector(".msg.me:last-child .code")) tab("work"); return; }
    if (e.type === "note") { doing = e.text; if (state === "thinking") $("status").textContent = doing; return; }
    if (e.type === "changed") { loadSettings(); $("spotState").textContent = e.text; return; }
    if (e.type === "update") {
      $("updText").textContent = "Version " + e.text + " ist da."; $("update").hidden = false;
      return;
    }
    if (e.type === "listen") { if (state !== "listening" && !question) listen(); return; }
    addMessage("bot", e.text);
    if (busy || question || state === "listening") { chime(); return; }
    stopRec(); $("heard").textContent = ""; showAnswer(e.text); chime();
    setTimeout(async () => { if (state === "idle") { await speak(e.text); watch(); } }, 1000);
  };
} else showAnswer("Bitte öffne Jarvis über das Symbol auf dem Desktop.");

document.querySelectorAll("[data-say]").forEach((b) => { b.onclick = () => send(b.dataset.say, true); });
$("updBtn").onclick = async () => {
  $("updBtn").disabled = true; $("updText").textContent = "Wird aktualisiert";
  try { await api("api/update", {}); setTimeout(() => { $("updBtn").disabled = false; }, 15000); }
  catch (e) { $("updText").textContent = e.message; $("updBtn").disabled = false; }
};

/* ---------- Einstellungen ---------- */
let last = null;
document.querySelectorAll("[data-close]").forEach((b) => { b.onclick = () => b.closest("dialog").close(); });
function page(name) {
  document.querySelectorAll("[data-page]").forEach((b) => b.setAttribute("aria-selected", b.dataset.page === name));
  document.querySelectorAll(".page").forEach((p) => { p.hidden = p.id !== "p-" + name; });
  document.querySelector(".pages").scrollTop = 0;
}
document.querySelectorAll("[data-page]").forEach((b) => { b.onclick = () => page(b.dataset.page); });
async function openSettings(name) {
  $("setError").textContent = ""; $("spotState").textContent = "";
  try { fillSettings(await api("api/settings")); page(name); $("settings").showModal(); } catch (e) { showAnswer(e.message); }
}
$("openSettings").onclick = () => openSettings("general");
$("addKey").onclick = () => openSettings("links");
function options(box, list, value) {
  box.replaceChildren(...list.map(([v, t]) => new Option(t, v, false, v === value)));
}
// Was auch außerhalb des Einstellungsfensters sichtbar ist.
function apply(s) {
  last = s;
  $("control").checked = s.control; document.body.classList.toggle("off", !s.control);
  $("needKey").hidden = s.hasKey;
  wake = s.wake && Boolean(SR);
}
function spotifyText(s) {
  $("spotBtn").textContent = s.spotify ? "Trennen" : "Verbinden";
  if (s.spotify) $("spotState").textContent = "Spotify ist verbunden.";
}
function fillSettings(s) {
  apply(s); spotifyText(s);
  $("sName").value = s.name; $("sCity").value = s.city; $("sAuto").checked = s.autostart; $("sWake").checked = wake; $("sWake").disabled = !SR;
  $("sKey").value = ""; $("sKey").placeholder = s.hasKey ? "Ist gespeichert" : "sk-ant-…"; $("delKey").hidden = !s.hasKey;
  $("sLimit").value = s.limit; $("spent").textContent = "Diesen Monat bisher ungefähr " + s.spent.toLocaleString("de-DE", { minimumFractionDigits: 2, maximumFractionDigits: 2 }) + " Dollar. Die genaue Summe steht bei Claude.";
  $("sSpot").value = s.spotifyClient; $("redirect").textContent = s.spotifyRedirect;
  options($("sModel"), Object.entries(s.models).sort((a, b) => (b[0].includes("opus") - a[0].includes("opus")) || (b[0].includes("sonnet") - a[0].includes("sonnet"))), s.model);
  options($("sVoice"), voices.length ? voices.map((v) => [v.name, v.name.replace(/^Microsoft | Online \(Natural\)| - German.*$/g, "")]) : [["", "Keine deutsche Stimme gefunden"]], voice()?.name);
  $("rights").replaceChildren(...s.rights.map((r) => {
    const f = el("fieldset", "", el("div", "name", r.name, el("span", "hint", r.info)));
    f.setAttribute("aria-label", r.name);
    f.append(el("div", "pick", ...r.levels.map((l) => {
      const i = el("input"); i.type = "radio"; i.name = "r-" + r.id; i.value = l; i.checked = l === r.level;
      return el("label", "", i, el("span", "", { erlaubt: "Erlaubt", fragen: "Fragen", aus: "Aus" }[l]));
    })));
    return f;
  }));
  showFacts(s.memory);
}
function showFacts(list) {
  $("facts").replaceChildren(...(list || []).map((f) => {
    const b = el("button", "quiet", "Löschen"); b.type = "button";
    b.onclick = async () => { try { showFacts((await api("api/memory?id=" + f.id, undefined, "DELETE")).memory); } catch (e) { $("setError").textContent = e.message; } };
    return el("li", "", el("span", "", f.text), b);
  }));
  if (!list?.length) $("facts").append(el("li", "", el("span", "hint", "Noch nichts.")));
}
async function loadSettings() {
  const s = await api("api/settings");
  if ($("settings").open) { apply(s); spotifyText(s); } else apply(s);
  return s;
}
$("setForm").onsubmit = async (e) => {
  e.preventDefault();
  const rights = {};
  last.rights.forEach((r) => { rights[r.id] = $("setForm").elements["r-" + r.id].value; });
  const body = { name: $("sName").value, city: $("sCity").value, model: $("sModel").value, autostart: $("sAuto").checked, wake: $("sWake").checked, limit: Number($("sLimit").value) || 0, spotifyClient: $("sSpot").value, rights };
  if ($("sKey").value.trim()) body.key = $("sKey").value.trim();
  try {
    apply(await api("api/settings", body));
    if ($("sVoice").value) store.set("voice", $("sVoice").value);
    if (!wake) stopRec();
    $("settings").close(); setState("idle"); watch();
  } catch (err) { $("setError").textContent = err.message; }
};
$("control").onchange = async () => {
  try { apply(await api("api/settings", { control: $("control").checked })); } catch (e) { $("control").checked = !$("control").checked; showAnswer(e.message); }
};
$("tryVoice").onclick = () => {
  synth?.cancel();
  const u = new SpeechSynthesisUtterance("Guten Tag. Ich bin Jarvis und stehe dir zur Verfügung.");
  u.lang = "de-DE"; u.rate = 1.05; u.voice = voices.find((v) => v.name === $("sVoice").value) || null; synth?.speak(u);
};
$("copyRedirect").onclick = () => copy($("redirect").textContent, $("copyRedirect"));
$("spotBtn").onclick = async () => {
  $("setError").textContent = "";
  try {
    if (last.spotify) { fillSettings(await api("api/spotify", { off: true })); $("spotState").textContent = "Spotify ist getrennt."; return; }
    apply(await api("api/settings", { spotifyClient: $("sSpot").value }));
    await api("api/spotify", {});
    $("spotState").textContent = "Melde dich jetzt im Browser bei Spotify an.";
  } catch (e) { $("setError").textContent = e.message; }
};
$("delKey").onclick = async () => {
  try { apply(await api("api/settings", { key: "" })); $("delKey").hidden = true; $("sKey").placeholder = "sk-ant-…"; } catch (e) { $("setError").textContent = e.message; }
};
$("quit").onclick = async () => {
  try { await api("api/quit", {}); } catch { /* ist schon weg */ }
  $("settings").close(); stopRec(); wake = false; showAnswer("Jarvis ist aus. Du kannst das Fenster schließen."); setState("idle", " "); window.close();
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
$("copyCheck").onclick = () => copy(report, $("copyCheck"));

/* ---------- Start ---------- */
(async () => {
  setState("idle");
  if (!key) return;
  try {
    let s = await loadSettings();
    if (!s.wake && store.get("wake") === "1") apply(s = await api("api/settings", { wake: true })); // aus Version 2 übernehmen
    store.set("wake", "0");
    const h = new Date().getHours(), hi = h < 5 || h >= 18 ? "Guten Abend" : h < 11 ? "Guten Morgen" : "Guten Tag";
    if (!$("answer").textContent && state === "idle" && !busy) showAnswer(hi + (s.name ? ", " + s.name : "") + ". Was soll ich tun?");
    for (const e of await api("api/log")) showStep({ text: e.what, state: e.ok ? "ok" : "fail", detail: e.result, time: e.time });
  } catch (e) { showAnswer(e instanceof TypeError ? "Jarvis ist aus. Öffne ihn über das Symbol auf dem Desktop." : e.message); }
  stats(); setState(state); watch();
})();
