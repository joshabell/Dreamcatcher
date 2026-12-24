"use strict";
// Dreamcatcher radio portal (no external dependencies).

const $ = (id) => document.getElementById(id);
const state = { status: null, es: null, meterHist: [], peak: -200, sweep: null, packets: 0, audio: null };

// ---------- API ----------
async function api(method, path, body) {
  const opt = { method, headers: { "X-DC": "1" }, credentials: "same-origin" };
  if (body !== undefined) { opt.headers["Content-Type"] = "application/json"; opt.body = JSON.stringify(body); }
  const r = await fetch(path, opt);
  let data = {};
  try { data = await r.json(); } catch (_) { /* empty */ }
  if (r.status === 401 && path !== "/api/login") { showLogin(); throw new Error("login required"); }
  if (!r.ok) throw new Error(data.error || r.statusText);
  return data;
}
function log(msg) {
  const li = document.createElement("li");
  li.textContent = new Date().toTimeString().slice(0, 8) + "  " + msg;
  const ol = $("log"); ol.prepend(li);
  while (ol.children.length > 200) ol.lastChild.remove();
}
async function act(fn, okMsg) {
  try { const r = await fn(); if (okMsg) log(okMsg); return r; }
  catch (e) { log("error: " + e.message); alert(e.message); }
}

// ---------- login ----------
function showLogin() {
  if (state.es) { state.es.close(); state.es = null; }
  $("app").hidden = true; $("login").hidden = false; $("pin").value = ""; $("pin").focus();
}
$("login-form").addEventListener("submit", async (ev) => {
  ev.preventDefault();
  $("login-msg").textContent = "";
  try { await api("POST", "/api/login", { pin: $("pin").value }); startApp(); }
  catch (e) { $("login-msg").textContent = e.message; $("pin").select(); }
});
$("logout-btn").onclick = async () => { await act(() => api("POST", "/api/logout")); showLogin(); };

async function startApp() {
  $("login").hidden = true; $("app").hidden = false;
  connectEvents();
  await refreshStatus();
}

// ---------- events ----------
function connectEvents() {
  if (state.es) state.es.close();
  const es = new EventSource("/api/events");
  state.es = es;
  es.onmessage = (m) => {
    let ev; try { ev = JSON.parse(m.data); } catch (_) { return; }
    switch (ev.type) {
      case "state": setState(ev.data); break;
      case "rssi": onRssi(ev.data); break;
      case "sweep": onSweep(ev.data); break;
      case "packet": onPacket(ev.data); break;
      case "lnb": showLNB(ev.data); break;
      case "log": log(ev.data); break;
    }
  };
  es.onerror = () => { /* the browser reconnects automatically */ };
}
function setState(d) {
  const s = (d && d.state) || "idle";
  const pill = $("state-pill");
  pill.textContent = s; pill.classList.toggle("on", s !== "idle");
  $("meter-start").textContent = s === "meter" ? "Stop" : "Start";
  $("sw-run").textContent = s === "sweep" ? "Stop sweep" : "Run sweep";
  $("lr-rx").textContent = s === "lora-rx" ? "Stop receiving" : "Start receiving";
}
$("stop-btn").onclick = () => act(() => api("POST", "/api/stop"), "radio stopped");

// ---------- tabs ----------
document.querySelectorAll(".tabs button").forEach((b) => {
  b.onclick = () => {
    document.querySelectorAll(".tabs button").forEach((x) => x.classList.toggle("active", x === b));
    document.querySelectorAll(".tab").forEach((t) => { t.hidden = t.id !== "tab-" + b.dataset.tab; });
    if (b.dataset.tab === "status") refreshStatus();
    if (b.dataset.tab === "sweep") drawSweep();
    if (b.dataset.tab === "dish") drawMeterChart();
    window.scrollTo(0, 0);
  };
});

// ---------- status ----------
function stat(k, v, cls) {
  const d = document.createElement("div"); d.className = "stat";
  const a = document.createElement("div"); a.className = "k"; a.textContent = k;
  const b = document.createElement("div"); b.className = "v" + (cls ? " " + cls : ""); b.textContent = v;
  d.append(a, b); return d;
}
async function refreshStatus() {
  let s; try { s = await api("GET", "/api/status"); } catch (_) { return; }
  state.status = s;
  const c = $("status-cards"); c.replaceChildren();
  const r = s.radio;
  c.append(
    stat("SX1280", r.sx1280_ok ? "OK · fw " + r.sx1280_fw : (r.sx1280_error || "not found"), r.sx1280_ok ? "good" : "bad"),
    stat("RFFC5072 mixer", r.rffc_ok ? "OK" : (r.rffc_error || "not found"), r.rffc_ok ? "good" : "bad"),
    stat("LNB power", s.lnb.ok ? (s.lnb.on ? s.lnb.volts + " V" + (s.lnb.tone ? " + tone" : "") : "off") : "n/a",
      s.lnb.on ? "good" : ""),
    stat("Radio", s.engine.state),
    stat("Transmit", s.tx_enabled ? "enabled (≤ " + s.tx_max_dbm + " dBm)" : "disabled", s.tx_enabled ? "bad" : ""),
    stat("CPU temperature", s.temp_c ? s.temp_c.toFixed(1) + " °C" : "n/a"),
    stat("Uptime", fmtUptime(s.uptime_s)),
    stat("Wi-Fi", (s.ssid || "Dreamcatcher") + (s.wpa ? " (WPA2)" : " (open)")),
  );
  showLNB(s.lnb);
  setState(s.engine);
  setupTx(s);
}
function fmtUptime(t) {
  const d = Math.floor(t / 86400), h = Math.floor(t % 86400 / 3600), m = Math.floor(t % 3600 / 60);
  return (d ? d + "d " : "") + h + "h " + m + "m";
}
setInterval(() => { if (!$("app").hidden && !$("tab-status").hidden) refreshStatus(); }, 5000);

// ---------- LNB ----------
function showLNB(l) {
  if (!l) return;
  const v = l.ok && l.on ? String(l.volts >= 18 ? 18 : 13) : "off";
  document.querySelectorAll("#lnb-seg button").forEach((b) => b.classList.toggle("active", b.dataset.v === v));
  $("lnb-tone").checked = !!(l.ok && l.tone);
  if (!l.ok) { $("lnb-status").textContent = l.error || "LNB controller not available"; return; }
  const parts = [l.on ? "Output on, " + l.volts + " V" : "Output off"];
  if (l.on) parts.push(l.load ? "LNB drawing current" : "no load detected");
  if (l.over_current) parts.push("OVER-CURRENT (short?)");
  if (l.thermal) parts.push("THERMAL SHUTDOWN");
  $("lnb-status").textContent = parts.join(" · ");
}
function setLNB(v) {
  const tone = $("lnb-tone").checked;
  const body = v === "off" ? { on: false } : { on: true, volts: Number(v), tone };
  act(() => api("POST", "/api/lnb", body).then(showLNB), v === "off" ? "LNB power off" : "LNB power " + v + " V");
}
document.querySelectorAll("#lnb-seg button").forEach((b) => { b.onclick = () => setLNB(b.dataset.v); });
$("lnb-tone").onchange = () => {
  const a = document.querySelector("#lnb-seg button.active");
  if (a && a.dataset.v !== "off") setLNB(a.dataset.v);
};

// ---------- meter ----------
$("meter-start").onclick = () => {
  if ($("state-pill").textContent === "meter") return act(() => api("POST", "/api/stop"));
  const l = state.status && state.status.lnb;
  if (l && l.ok && !l.on && !confirm("LNB power is off. Start the meter anyway?")) return;
  state.meterHist = []; state.peak = -200;
  act(() => api("POST", "/api/meter", { mode: "mixed", freq_mhz: Number($("meter-freq").value) }),
    "meter at " + $("meter-freq").value + " MHz IF");
};
$("meter-reset").onclick = () => { state.peak = -200; $("meter-peakv").textContent = "--"; };
const RSSI_MIN = -110, RSSI_MAX = -30;
const pct = (v) => Math.max(0, Math.min(100, (v - RSSI_MIN) / (RSSI_MAX - RSSI_MIN) * 100));
function onRssi(d) {
  const v = d.dbm;
  $("meter-dbm").textContent = v.toFixed(1);
  $("meter-bar").style.width = pct(v) + "%";
  if (v > state.peak) { state.peak = v; $("meter-peakv").textContent = v.toFixed(1); }
  $("meter-peak").style.left = "calc(" + pct(state.peak) + "% - 1px)";
  state.meterHist.push(v); if (state.meterHist.length > 200) state.meterHist.shift();
  if (!$("tab-dish").hidden) drawMeterChart();
  beep(v);
}
function beep(v) {
  if (!$("meter-beep").checked) { if (state.audio) { state.audio.gain.gain.value = 0; } return; }
  if (!state.audio) {
    const ctx = new (window.AudioContext || window.webkitAudioContext)();
    const osc = ctx.createOscillator(), gain = ctx.createGain();
    osc.connect(gain); gain.connect(ctx.destination); osc.start();
    state.audio = { ctx, osc, gain };
  }
  state.audio.gain.gain.value = 0.05;
  state.audio.osc.frequency.value = 200 + pct(v) * 12;
}
$("meter-beep").onchange = () => beep(state.meterHist.at(-1) ?? RSSI_MIN);

// ---------- charts ----------
function css(name) { return getComputedStyle(document.documentElement).getPropertyValue(name).trim(); }
function prep(canvas) {
  const dpr = window.devicePixelRatio || 1, w = canvas.clientWidth, h = canvas.clientHeight;
  canvas.width = w * dpr; canvas.height = h * dpr;
  const g = canvas.getContext("2d"); g.setTransform(dpr, 0, 0, dpr, 0, 0);
  return { g, w, h };
}
function drawMeterChart() {
  const { g, w, h } = prep($("meter-chart"));
  g.clearRect(0, 0, w, h);
  const hist = state.meterHist; if (hist.length < 2) return;
  const lo = Math.min(...hist) - 2, hi = Math.max(...hist) + 2;
  g.strokeStyle = css("--chart-line"); g.lineWidth = 2; g.beginPath();
  hist.forEach((v, i) => {
    const x = i / 199 * w, y = h - (v - lo) / (hi - lo) * h;
    i ? g.lineTo(x, y) : g.moveTo(x, y);
  });
  g.stroke();
}
function onSweep(d) { state.sweep = d; drawSweep(); if (d.complete) log("sweep pass " + (d.pass + 1) + " complete"); }
function drawSweep(marker) {
  const cv = $("sw-chart"), { g, w, h } = prep(cv);
  const L = 44, B = 24, T = 8, R = 8, pw = w - L - R, ph = h - T - B;
  g.clearRect(0, 0, w, h);
  g.font = "11px sans-serif"; g.fillStyle = css("--muted"); g.strokeStyle = css("--chart-grid"); g.lineWidth = 1;
  const d = state.sweep;
  const f0 = Number($("sw-start").value), f1 = Number($("sw-stop").value);
  let lo = -110, hi = -40;
  if (d && d.dbm.length) { lo = Math.floor(Math.min(...d.dbm) / 5) * 5 - 5; hi = Math.ceil(Math.max(...d.dbm) / 5) * 5 + 5; }
  for (let i = 0; i <= 5; i++) {
    const y = T + ph * i / 5; g.beginPath(); g.moveTo(L, y); g.lineTo(w - R, y); g.stroke();
    g.fillText(String(Math.round(hi - (hi - lo) * i / 5)), 4, y + 4);
  }
  for (let i = 0; i <= 4; i++) {
    const x = L + pw * i / 4; g.beginPath(); g.moveTo(x, T); g.lineTo(x, T + ph); g.stroke();
    const t = String(Math.round(f0 + (f1 - f0) * i / 4)); g.fillText(t, x - g.measureText(t).width / 2, h - 6);
  }
  if (!d || d.freqs.length < 2) return;
  const X = (f) => L + (f - f0) / (f1 - f0) * pw, Y = (v) => T + (hi - v) / (hi - lo) * ph;
  g.strokeStyle = css("--chart-line"); g.lineWidth = 2; g.beginPath();
  d.freqs.forEach((f, i) => { i ? g.lineTo(X(f), Y(d.dbm[i])) : g.moveTo(X(f), Y(d.dbm[i])); });
  g.stroke();
  let pi = 0; d.dbm.forEach((v, i) => { if (v > d.dbm[pi]) pi = i; });
  g.fillStyle = css("--chart-peak"); g.beginPath(); g.arc(X(d.freqs[pi]), Y(d.dbm[pi]), 4, 0, 7); g.fill();
  if (marker !== undefined) {
    g.strokeStyle = css("--chart-peak"); g.beginPath(); g.moveTo(X(d.freqs[marker]), T); g.lineTo(X(d.freqs[marker]), T + ph); g.stroke();
  }
  $("sw-info").textContent = "Peak " + d.dbm[pi].toFixed(1) + " dBm at " + d.freqs[pi].toFixed(1) + " MHz";
}
$("sw-chart").addEventListener("click", (ev) => {
  const d = state.sweep; if (!d || !d.freqs.length) return;
  const rect = ev.target.getBoundingClientRect(), L = 44, R = 8;
  const f0 = Number($("sw-start").value), f1 = Number($("sw-stop").value);
  const f = f0 + (ev.clientX - rect.left - L) / (rect.width - L - R) * (f1 - f0);
  let best = 0; d.freqs.forEach((x, i) => { if (Math.abs(x - f) < Math.abs(d.freqs[best] - f)) best = i; });
  drawSweep(best);
  $("sw-info").textContent = d.freqs[best].toFixed(1) + " MHz: " + d.dbm[best].toFixed(1) + " dBm";
});
window.addEventListener("resize", () => { drawSweep(); drawMeterChart(); });

// ---------- sweep ----------
const PRESETS = { ku: ["mixed", 950, 1450, 2], if: ["mixed", 950, 2150, 4], ism: ["direct", 2400, 2500, 0.5] };
document.querySelectorAll("[data-preset]").forEach((b) => {
  b.onclick = () => {
    const [m, a, z, s] = PRESETS[b.dataset.preset];
    $("sw-mode").value = m; $("sw-start").value = a; $("sw-stop").value = z; $("sw-step").value = s;
    state.sweep = null; drawSweep();
  };
});
$("sw-run").onclick = () => {
  if ($("state-pill").textContent === "sweep") return act(() => api("POST", "/api/stop"));
  state.sweep = null; drawSweep();
  act(() => api("POST", "/api/sweep", {
    mode: $("sw-mode").value, start_mhz: Number($("sw-start").value), stop_mhz: Number($("sw-stop").value),
    step_mhz: Number($("sw-step").value), average: Number($("sw-avg").value), continuous: $("sw-cont").checked,
  }), "sweep started");
};

// ---------- LoRa ----------
for (let sf = 5; sf <= 12; sf++) $("lr-sf").add(new Option("SF" + sf, sf, false, sf === 12));
function loraParams() {
  return { sf: Number($("lr-sf").value), bw: Number($("lr-bw").value), cr: $("lr-cr").value,
    preamble: Number($("lr-pre").value), crc: $("lr-crc").checked, invert_iq: $("lr-iq").checked };
}
$("lr-mode").onchange = () => { $("lr-freq").value = $("lr-mode").value === "direct" ? 2425 : 1200; };
$("lr-rx").onclick = () => {
  if ($("state-pill").textContent === "lora-rx") return act(() => api("POST", "/api/stop"));
  act(() => api("POST", "/api/lora/rx", { mode: $("lr-mode").value, freq_mhz: Number($("lr-freq").value), lora: loraParams() }),
    "listening at " + $("lr-freq").value + " MHz");
};
function onPacket(p) {
  state.packets++; $("lr-count").textContent = state.packets;
  const li = document.createElement("li");
  const meta = document.createElement("div"); meta.className = "meta";
  meta.textContent = p.time + " · " + p.len + " B · RSSI " + p.rssi + " dBm · SNR " + p.snr + " dB" + (p.crc_error ? " · CRC ERROR" : "");
  if (p.crc_error) meta.classList.add("bad");
  const body = document.createElement("code");
  body.textContent = $("lr-hex").checked ? p.hex : p.text;
  body.dataset.hex = p.hex; body.dataset.text = p.text;
  li.append(meta, body);
  const ul = $("lr-list"); ul.prepend(li);
  while (ul.children.length > 300) ul.lastChild.remove();
}
$("lr-hex").onchange = () => document.querySelectorAll("#lr-list code").forEach((c) => {
  c.textContent = $("lr-hex").checked ? c.dataset.hex : c.dataset.text;
});
function setupTx(s) {
  const on = s.tx_enabled;
  $("tx-send").disabled = !on; $("tx-text").disabled = !on; $("tx-pwr").disabled = !on;
  $("tx-pwr").max = s.tx_max_dbm;
  if (Number($("tx-pwr").value) > s.tx_max_dbm) $("tx-pwr").value = s.tx_max_dbm;
  $("tx-pwr-v").textContent = $("tx-pwr").value;
  $("tx-note").textContent = on
    ? "Transmit is enabled. Use a dummy load or cable link unless you are licensed. Direct mode only; LNB power must be off."
    : "Transmit is disabled. To enable: set RADIO_TX_ENABLED=1 (and RADIO_TX_MAX_DBM) in /data/etc/portal.conf and restart the portal.";
}
$("tx-pwr").oninput = () => { $("tx-pwr-v").textContent = $("tx-pwr").value; };
$("tx-send").onclick = () => {
  if ($("lr-mode").value !== "direct") return alert("Transmit works in direct mode only.");
  act(() => api("POST", "/api/lora/tx", { mode: "direct", freq_mhz: Number($("lr-freq").value), lora: loraParams(),
    text: $("tx-text").value, power_dbm: Number($("tx-pwr").value) }), "packet sent");
};

// ---------- expert ----------
document.querySelectorAll("[data-raw]").forEach((b) => {
  b.onclick = () => { const [op, p, n] = b.dataset.raw.split("|"); $("raw-op").value = op; $("raw-params").value = p; $("raw-read").value = n; };
});
$("raw-send").onclick = () => act(async () => {
  const r = await api("POST", "/api/sx1280/raw", { opcode: $("raw-op").value, params: $("raw-params").value, read: Number($("raw-read").value) });
  $("raw-out").textContent = r.response.match(/../g).join(" ");
});
$("mx-read").onclick = () => act(async () => {
  const r = await api("GET", "/api/mixer/regs");
  $("mx-table").replaceChildren(...r.regs.map((v, i) => {
    const s = document.createElement("span");
    s.textContent = i.toString(16).padStart(2, "0") + ": " + v.toString(16).padStart(4, "0"); return s;
  }));
});
$("mx-write").onclick = () => {
  const reg = parseInt($("mx-reg").value, 16), val = parseInt($("mx-val").value, 16);
  if (isNaN(reg) || isNaN(val)) return alert("Enter hex register and value");
  if (!confirm("Write 0x" + val.toString(16) + " to mixer register 0x" + reg.toString(16) + "?")) return;
  act(() => api("POST", "/api/mixer/reg", { reg, value: val }), "mixer register written");
};

// ---------- boot ----------
(async () => {
  try {
    const r = await fetch("/api/session", { credentials: "same-origin" }).then((x) => x.json());
    r.authenticated ? startApp() : showLogin();
  } catch (_) { showLogin(); }
})();
