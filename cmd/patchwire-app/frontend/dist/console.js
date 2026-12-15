/* PatchWire controller interface: the page Game Mode opens (console.html).
 *
 * Every screen is a list on the left and a panel on the right. The focus is
 * always on one row, so a controller can reach everything and skips nothing:
 *   Up/Down   move through the rows          A / Right  open the row, or do it
 *   B / Left  back to the list               X          the row's second action
 *   Y         build                          Start      launch the game
 *   LB/RB     previous / next screen         right stick scroll the panel
 * Left and Right change a value on a slider or a choice. Dangerous actions
 * ask for A to be held. The same Go bindings serve this page and the desktop
 * page (index.html); input comes from the app's own controller reader (the
 * "pad" event), the keyboard, the browser Gamepad API and touch.
 */
(function () {
  "use strict";

  /* ---------- helpers ---------- */

  const $ = function (id) { return document.getElementById(id); };
  function h(tag, attrs) {
    const el = document.createElement(tag);
    Object.keys(attrs || {}).forEach(function (k) {
      const v = attrs[k];
      if (v === null || v === undefined || v === false) return;
      if (k === "text") el.textContent = v;
      else if (k === "class") el.className = v;
      else if (k.slice(0, 2) === "on") el.addEventListener(k.slice(2), v);
      else el.setAttribute(k, v === true ? "" : v);
    });
    for (let i = 2; i < arguments.length; i++) {
      const c = arguments[i];
      if (c === null || c === undefined || c === false) continue;
      if (Array.isArray(c)) c.forEach(function (x) { if (x) el.appendChild(typeof x === "string" ? document.createTextNode(x) : x); });
      else el.appendChild(typeof c === "string" ? document.createTextNode(c) : c);
    }
    return el;
  }
  function go() {
    const app = window.go && window.go.app && window.go.app.App;
    if (!app) throw new Error("This page runs inside the PatchWire app.");
    return app;
  }
  function msgOf(e) { return e && e.message ? e.message : String(e); }
  function bytes(n) {
    if (!n) return "0 B";
    const u = ["B", "KB", "MB", "GB"]; let i = 0;
    while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
    return (i ? n.toFixed(1) : n) + " " + u[i];
  }
  function when(iso) {
    if (!iso) return "";
    const d = new Date(iso);
    if (isNaN(d)) return iso;
    return d.toLocaleDateString(undefined, { month: "short", day: "numeric" }) + " " + d.toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit" });
  }
  function formatValue(s, v) {
    if (typeof v === "boolean") return v ? "On" : "Off";
    if (s.type === "int") return String(Math.trunc(v)) + (s.unit || "");
    let t = Number(v).toFixed(2).replace(/0+$/, "");
    if (t.endsWith(".")) t += "0";
    return t + (s.unit || "");
  }
  function summaryOf(m) {
    const first = m.settings && m.settings[0];
    if (!first) return m.summary || "";
    return (m.summary || "").split("{value}").join(formatValue(first, m.values[first.key]));
  }
  function para(lines) { return (lines || []).filter(Boolean).map(function (t) { return h("p", { text: t }); }); }

  /* ---------- layout scale: 1280 CSS pixels wide ---------- */

  function fit() {
    const z = Math.max(0.75, Math.min(3, window.innerWidth / 1280));
    document.documentElement.style.setProperty("--zoom", String(z));
  }
  window.addEventListener("resize", fit);
  fit();

  /* ---------- state ---------- */

  const ui = {
    screen: 0,
    pane: "list", // list, panel or read (scrolling a panel with no rows)
    li: 0, // focused list row
    pi: 0, // focused panel row
    rows: [], // list rows of the screen
    items: [], // rows in the panel
    modal: null, // open dialog: { onBtn(btn, down) }
    busy: false,
    status: null
  };

  /* ---------- dialogs ---------- */

  function close() { if (ui.modal) { ui.modal.el.remove(); ui.modal = null; } render(); }

  // confirm shows a question. With hold set, A must be held for a second:
  // for actions that change or delete files.
  function confirm(title, body, opts) {
    opts = opts || {};
    return new Promise(function (resolve) {
      const bar = h("i");
      const dlg = h("div", { class: "dlg" + (opts.hold ? " danger" : "") },
        h("h2", { text: title }),
        h("div", { class: "body" }, typeof body === "string" ? para([body]) : body),
        opts.hold ? h("div", { class: "hold" }, bar) : null,
        h("div", { class: "acts" },
          h("span", { class: "h" }, h("i", { class: "g a", text: "A" }), h("span", { text: opts.hold ? "Hold to " + (opts.yes || "confirm") : (opts.yes || "Confirm") })),
          h("span", { class: "h" }, h("i", { class: "g b", text: "B" }), h("span", { text: opts.no || "Cancel" }))));
      const el = h("div", { class: "veil" }, dlg);
      document.body.appendChild(el);
      let start = 0, raf = 0;
      function done(v) { cancelAnimationFrame(raf); close(); resolve(v); }
      function tick() {
        const p = Math.min(1, (performance.now() - start) / 1000);
        bar.style.width = (p * 100) + "%";
        if (p >= 1) { done(true); return; }
        raf = requestAnimationFrame(tick);
      }
      const body0 = dlg.querySelector(".body");
      ui.modal = {
        el: el,
        onBtn: function (b, down) {
          if (b === "a") {
            if (!opts.hold) { if (down) done(true); return; }
            if (down) { start = performance.now(); raf = requestAnimationFrame(tick); } else { cancelAnimationFrame(raf); bar.style.width = "0"; }
          } else if (b === "b" && down) done(false);
          else if ((b === "up" || b === "down") && down) body0.scrollTop += b === "down" ? 80 : -80;
          else if (b === "scroll") body0.scrollTop += down * 22;
        }
      };
      el.addEventListener("click", function (e) { if (e.target === el) done(false); });
    });
  }

  function info(title, body) { return confirm(title, body, { yes: "OK", no: "Close" }); }

  // ask reads a line of text. On a handheld, Steam + X opens the keyboard.
  function ask(title, note, value, opts) {
    opts = opts || {};
    return new Promise(function (resolve) {
      const input = h("input", { class: "field", type: opts.secret ? "password" : "text", value: value || "", spellcheck: "false", autocomplete: "off" });
      const el = h("div", { class: "veil" }, h("div", { class: "dlg" }, h("h2", { text: title }),
        h("div", { class: "body" }, note ? h("p", { text: note }) : null, input, h("p", { class: "hint", text: "Steam + X opens the on-screen keyboard. Enter or A saves." })),
        h("div", { class: "acts" },
          h("span", { class: "h" }, h("i", { class: "g a", text: "A" }), h("span", { text: opts.yes || "Save" })),
          h("span", { class: "h" }, h("i", { class: "g b", text: "B" }), h("span", { text: "Cancel" })))));
      document.body.appendChild(el);
      function done(v) { close(); resolve(v); }
      input.addEventListener("keydown", function (e) {
        if (e.key === "Enter") { e.preventDefault(); done(input.value.trim()); }
        else if (e.key === "Escape") { e.preventDefault(); done(null); }
        e.stopPropagation();
      });
      ui.modal = { el: el, onBtn: function (b, down) { if (!down) return; if (b === "a") done(input.value.trim()); else if (b === "b") done(null); } };
      setTimeout(function () { input.focus(); input.select(); }, 30);
    });
  }

  // why shows the plain-language explanation for a setup step or a doctor
  // check (explain.js), for its state.
  function explainFor(kind, key, state) {
    const ex = window.PW_EXPLAIN || {};
    let e = (ex[kind] || {})[key];
    if (!e && kind === "checks") {
      (ex.patterns || []).some(function (p) { if (new RegExp(p[0]).test(key)) { e = (ex.checks || {})[p[1]]; return true; } return false; });
    }
    if (!e) return [];
    const out = [];
    if (e.what) out.push(h("div", { class: "why" }, h("b", { text: "What this is" }), e.what));
    const st = e[state];
    if (st) out.push(h("div", { class: "why " + (state === "fail" || state === "blocked" ? "fail" : state === "warn" || state === "needed" ? "warn" : "") }, h("b", { text: state === "ok" || state === "done" ? "All good" : "Why you see this" }), st));
    return out;
  }

  // pick asks for one of several options; resolves to its value or null.
  function pick(title, options, note) {
    return new Promise(function (resolve) {
      let i = 0;
      const list = h("div", { class: "body" });
      function draw() {
        list.textContent = "";
        if (note) list.appendChild(h("p", { text: note }));
        options.forEach(function (o, k) {
          const r = h("div", { class: "row" + (k === i ? " sel" : ""), onclick: function () { i = k; done(o.value); } },
            h("div", { class: "tx" }, h("div", { class: "t", text: o.title }), o.sub ? h("div", { class: "s", text: o.sub }) : null));
          list.appendChild(r);
        });
        const sel = list.querySelector(".row.sel");
        if (sel) sel.scrollIntoView({ block: "nearest" });
      }
      const el = h("div", { class: "veil" }, h("div", { class: "dlg" }, h("h2", { text: title }), list,
        h("div", { class: "acts" },
          h("span", { class: "h" }, h("i", { class: "g a", text: "A" }), h("span", { text: "Choose" })),
          h("span", { class: "h" }, h("i", { class: "g b", text: "B" }), h("span", { text: "Cancel" })))));
      document.body.appendChild(el);
      function done(v) { close(); resolve(v); }
      ui.modal = {
        el: el,
        onBtn: function (b, down) {
          if (!down) return;
          if (b === "up") { i = Math.max(0, i - 1); draw(); } else if (b === "down") { i = Math.min(options.length - 1, i + 1); draw(); } else if (b === "a" && options.length) done(options[i].value);
          else if (b === "b") done(null);
        }
      };
      draw();
    });
  }

  // busy shows a spinner while the promise runs; input waits.
  function busy(text, p) {
    const el = h("div", { class: "veil" }, h("div", { class: "busy" }, h("div", { class: "spin" }), h("div", { text: text })));
    document.body.appendChild(el);
    ui.busy = true;
    return Promise.resolve(p).finally(function () { ui.busy = false; el.remove(); });
  }

  // logErr keeps a failure in errors.log (Logs, Activity), so it can be read
  // after the message is gone.
  function logErr(where, text) {
    try { go().LogError(where, String(text)).catch(function () {}); } catch (e) { /* not in the app */ }
  }

  let toastTimer = 0;
  function toast(text, bad) {
    if (bad) logErr(SCREENS[ui.screen] ? SCREENS[ui.screen].title : "PatchWire", text);
    const old = document.querySelector(".toast"); if (old) old.remove();
    const el = h("div", { class: "toast" + (bad ? " bad" : ""), text: text });
    document.body.appendChild(el);
    clearTimeout(toastTimer);
    toastTimer = setTimeout(function () { el.remove(); }, bad ? 6000 : 3500);
  }

  // act runs a call that changes something: a spinner, then a toast or the
  // error, then fresh data.
  async function act(text, fn, ok) {
    try {
      const r = await busy(text, fn());
      if (r && r.ok === false) logErr(text, [r.line].concat(r.output || []).join("\n"));
      if (r && r.ok === false) await info("Did not work", [].concat(para([r.line]), r.output && r.output.length ? h("div", { class: "lines", text: r.output.join("\n") }) : []));
      else toast(ok || (r && r.line) || "Done.");
      return r;
    } catch (e) {
      toast(msgOf(e), true);
      return null;
    } finally {
      await refresh();
    }
  }

  /* ---------- build and launch ---------- */

  function showBuild(r, title) {
    if (r.ok) { toast(r.line || (r.skipped ? "Nothing changed since the last build." : "Build OK.")); return Promise.resolve(); }
    const kids = para([r.error]);
    (r.problems || []).slice(0, 12).forEach(function (p) {
      kids.push(h("p", {}, h("b", { text: (p.mod ? p.mod + ": " : "") + (p.title || p.kind || "") + " " }), p.sentence || p.raw || ""));
    });
    if (!r.problems || !r.problems.length) kids.push(h("div", { class: "lines", text: (r.output || []).slice(-40).join("\n") }));
    const err = (r.error || "") + " " + (r.output || []).join(" ");
    if (/red4ext\/plugins\//.test(r.error || "")) kids.unshift(h("div", { class: "why fail" }, h("b", { text: "A framework is broken, not your mods" }), "Script mods all compile together, so one framework whose scripts do not compile stops every build. Remove it on the Frameworks screen, then build again."));
    else if (/scc not found|could not run scc|no such file.*scc/i.test(err)) kids.unshift(h("div", { class: "why fail" }, h("b", { text: "How to fix" }), "The script compiler is missing or did not run. Open Setup, choose redscript compiler, and Install redscript. Then build again."));
    kids.push(h("p", { class: "hint", text: "This is saved in errors.log: Logs, Activity." }));
    const bad = [];
    (r.problems || []).forEach(function (p) { if (p.mod && !bad.some(function (b) { return b.id === p.mod; })) bad.push({ id: p.mod, title: p.title || p.mod }); });
    if (!bad.length || /red4ext\/plugins\//.test(r.error || "")) return info(title, kids);
    const names = bad.map(function (b) { return b.title; }).join(", ");
    kids.splice(kids.length - 1, 0, h("div", { class: "why warn" }, h("b", { text: "Your other mods are off until this is fixed" }),
      "Script mods all compile together, so the game now runs without any of them. Turn off " + names + " and build again, so the rest work."));
    return confirm(title, kids, { yes: "Turn off and build", no: "Leave it" }).then(async function (yes) {
      if (!yes) return;
      for (const b of bad) { try { await go().SetEnabled(b.id, false); } catch (e) { toast(msgOf(e), true); return; } }
      try { const again = await busy("Building", go().Build()); await showBuild(again, "Build failed"); } catch (e) { toast(msgOf(e), true); }
      toast("Turned off " + names + ". Uninstall it from its page in Mods if you don't want it.");
    });
  }

  // uninstall deletes a downloaded mod after a held confirm, then builds so it
  // leaves the game too. It says whether the mod was removed.
  async function uninstall(id, title) {
    if (!(await confirm("Uninstall " + title + "?", "Its files leave PatchWire and the game folder, and PatchWire builds again without it. Your saves are not touched.", { hold: true, yes: "uninstall" }))) return false;
    try { await busy("Uninstalling " + title, go().RemoveDownload(id)); } catch (e) { toast(msgOf(e), true); return false; }
    try { const r = await busy("Building", go().Build()); if (r.ok) toast("Uninstalled " + title + "."); else await showBuild(r, "Uninstalled, but the build failed"); } catch (e) { toast(msgOf(e), true); }
    await refresh();
    return true;
  }

  async function build() {
    try { const r = await busy("Building", go().Build()); await showBuild(r, "Build failed"); } catch (e) { toast(msgOf(e), true); }
    await refresh();
  }

  async function launch() {
    if (!(await confirm("Launch Cyberpunk 2077?", "PatchWire builds your mods first if anything changed, then starts the game through Steam.", { yes: "Launch" }))) return;
    try {
      const r = await busy("Launching", go().Launch());
      if (r.ok) toast(r.line || "Starting the game."); else await showBuild(r, "Not launched");
    } catch (e) { toast(msgOf(e), true); }
    await refresh();
  }

  /* ---------- screens ---------- */
  // A screen has load() for its data, list() for its rows, and its rows have
  // panel() for the right side. A row: { title, sub, value, pill, slider,
  // cls, a, x, adjust(dir), hints, panel }.

  function pill(text, cls) { return { text: text, cls: cls }; }

  const data = {};

  /* --- Mods --- */
  const modsScreen = {
    id: "mods", title: "Mods", note: "X turns a mod on or off. Build to apply.",
    load: async function () {
      data.mods = await go().ListMods();
      try { data.launch = await go().LaunchOptions(); } catch (e) { data.launch = null; }
    },
    list: function () {
      const mods = data.mods || [];
      const groups = [["Built in", mods.filter(function (m) { return !m.downloaded && !m.player_made; })],
        ["Downloaded", mods.filter(function (m) { return m.downloaded; })],
        ["Your scripts", mods.filter(function (m) { return m.player_made; })]];
      const rows = [];
      groups.forEach(function (g) {
        if (!g[1].length) return;
        rows.push({ section: g[0] });
        g[1].forEach(function (m) { rows.push(modRow(m)); });
      });
      if (!rows.length) rows.push({ section: "No mods found" });
      if (data.launch && data.launch.available) {
        rows.push({ section: "Game launch" });
        rows.push(skipRow(data.launch));
        rows.push(launcherRow(data.launch));
      }
      return rows;
    }
  };

  function modRow(m) {
    return {
      key: "mod:" + m.id,
      title: m.title,
      sub: needsOf(m).blocked.length ? "Needs " + needsOf(m).blocked.map(function (x) { return x.title; }).join(" and ") + (needsOf(m).blocked.length > 1 ? ", which aren't" : ", which isn't") + " ready for this game version." :
        needsOf(m).missing.length ? "Needs " + needsOf(m).missing.map(function (x) { return x.title; }).join(" and ") + ". " + summaryOf(m) :
        m.update ? "Update ready: " + m.update.version + ". " + summaryOf(m) : summaryOf(m),
      pill: needsOf(m).blocked.length ? pill("Can't run", "fail") : m.update ? pill("Update", "warn") : m.enabled ? pill("On", "on") : pill("Off", "off"),
      cls: m.enabled ? "" : "dim",
      x: function () { toggleMod(m); },
      hints: [["a", "Settings"], ["x", m.enabled ? "Turn off" : needsOf(m).blocked.length ? "Why not" : "Turn on"]],
      panel: function () { return modPanel(m); }
    };
  }

  // Skip start screen is a Steam launch option, shown as a mod. Steam keeps
  // the setting, so changing it while Steam runs restarts Steam.
  function skipRow(l) {
    return {
      key: "launch:skip", title: "Skip start screen",
      sub: "Goes straight to the main menu, past the 'press any key' screen.",
      pill: l.skipStartScreen ? pill("On", "on") : pill("Off", "off"),
      cls: l.skipStartScreen ? "" : "dim",
      x: function () { toggleSkip(l); },
      hints: [["a", "About"], ["x", l.skipStartScreen ? "Turn off" : "Turn on"]],
      panel: function () {
        const body = [h("h2", { text: "Skip start screen" }), h("div", { class: "meta", text: "Steam launch option · " + (l.skipStartScreen ? "On" : "Off") })];
        body.push.apply(body, para(["Skips the 'press any key' screen, so the game goes straight to the main menu. The intro videos before it still play.",
          "This is not a script: it is the -skipStartScreen launch option, which PatchWire sets in Steam for you. It takes effect at once; no build needed."]));
        body.push(h("div", { class: "why warn" }, h("b", { text: "Steam restarts" }), "Steam only saves launch options when it closes. So changing this closes Steam for a few seconds, which also closes PatchWire. Open PatchWire again from your library afterwards."));
        body.push(h("p", { class: "hint", text: "Launch options now: " + (l.options || "(none)") }));
        return { body: body, items: [] };
      }
    };
  }

  function launcherRow(l) {
    return {
      key: "launch:launcher", title: "Skip launcher",
      sub: "Starts the game directly, without CD Projekt's launcher window.",
      pill: l.skipLauncher ? pill("On", "on") : pill("Off", "off"),
      cls: l.skipLauncher ? "" : "dim",
      x: function () { toggleLaunch("Skip launcher", !l.skipLauncher, l, function (on) { return go().SetSkipLauncher(on); }); },
      hints: [["a", "About"], ["x", l.skipLauncher ? "Turn off" : "Turn on"]],
      panel: function () {
        const body = [h("h2", { text: "Skip launcher" }), h("div", { class: "meta", text: "Steam launch option · " + (l.skipLauncher ? "On" : "Off") })];
        body.push.apply(body, para(["Every launch through Steam first opens CD Projekt's launcher (REDlauncher), where you press Play. With this on, the game starts directly.",
          "It is the --launcher-skip launch option, which PatchWire sets in Steam for you. The launcher also shows CD Projekt news and handles their account link; neither is needed to play."]));
        body.push(h("div", { class: "why warn" }, h("b", { text: "Steam restarts" }), "Steam only saves launch options when it closes. So changing this closes Steam for a few seconds, which also closes PatchWire. Open PatchWire again from your library afterwards."));
        body.push(h("p", { class: "hint", text: "Launch options now: " + (l.options || "(none)") }));
        return { body: body, items: [] };
      }
    };
  }

  function toggleSkip(l) {
    return toggleLaunch("Skip start screen", !l.skipStartScreen, l, function (on) { return go().SetSkipStartScreen(on); });
  }

  async function toggleLaunch(name, on, l, set) {
    if (l.steamRunning) {
      const ok = await confirm((on ? "Turn on " : "Turn off ") + name + "?",
        "Steam must restart to save this. Steam and PatchWire close for a few seconds; open PatchWire again from your library.", { yes: "Restart Steam" });
      if (!ok) return;
    }
    try {
      const r = await set(on);
      toast(r.line);
    } catch (e) { toast(msgOf(e), true); }
    await refresh();
  }

  // needsOf splits a mod's frameworks into the ones it can't have yet and the
  // ones Turn on can install.
  function needsOf(m) {
    const n = m.needs || [];
    return {
      blocked: n.filter(function (x) { return x.state === "not ready"; }),
      missing: n.filter(function (x) { return x.state === "missing"; })
    };
  }

  async function toggleMod(m) {
    const nd = needsOf(m);
    if (!m.enabled && nd.blocked.length) {
      await info("Can't turn on " + m.title + " yet", para([m.title + " needs " + nd.blocked.map(function (x) { return x.title + " " + x.version; }).join(" and ") + ", which doesn't compile with this version of the game.", "Turning it on would stop every script mod from loading. Try again when a new release comes out: PatchWire checks it before adding anything."]));
      return;
    }
    if (!m.enabled && nd.missing.length) {
      const names = nd.missing.map(function (x) { return x.title; }).join(" and ");
      if (!(await confirm("Install " + names + "?", para([m.title + " needs " + names + ", which the game doesn't have.", "PatchWire installs " + (nd.missing.length > 1 ? "them" : "it") + ", checks that " + (nd.missing.length > 1 ? "they compile" : "it compiles") + ", then turns " + m.title + " on. If it doesn't compile, everything is put back."]), { yes: "Install and turn on" }))) return;
      try {
        const r = await busy("Installing " + names, go().TurnOnWithNeeds(m.id));
        if (r.ok) toast(r.line); else { logErr("Turn on", [r.line].concat(r.output || []).join("\n")); await info(r.line, para(r.output || [])); }
      } catch (e) { toast(msgOf(e), true); }
      await refresh();
      return;
    }
    try { await go().SetEnabled(m.id, !m.enabled); m.enabled = !m.enabled; toast(m.title + (m.enabled ? " on." : " off.") + " Build to apply."); } catch (e) { toast(msgOf(e), true); }
    await refresh();
  }

  function modPanel(m) {
    const body = [h("h2", { text: m.title }), h("div", { class: "meta", text: (m.downloaded ? "Downloaded" : m.player_made ? "Your script" : "Built in") + (m.download && m.download.version ? " · v" + m.download.version : "") + (m.download && m.download.nexus_id ? " · Nexus mod " + m.download.nexus_id : "") })];
    // A downloaded mod's summary only repeats the line above ("downloaded · v1 · Nexus mod 7").
    if (!(m.downloaded && /^downloaded · /.test(m.summary || "") && !(m.about && m.about.length))) body.push.apply(body, para(m.about && m.about.length ? m.about : [m.summary]));
    (m.warnings || []).forEach(function (w) { body.push(h("p", { class: "hint", text: "⚠ " + w })); });
    if (m.update) body.push(h("div", { class: "why warn" }, h("b", { text: "Update on Nexus" }), "Version " + m.update.version + " is out" + (m.download && m.download.version ? "; you have " + m.download.version : "") + ". Update keeps the mod on or off and keeps its settings."));
    if (m.note) body.push(h("div", { class: "why" }, h("b", { text: "Your note" }), m.note));
    if ((m.needs || []).length) {
      const NEED = { "installed": ["Installed", "ok"], "missing": ["Not installed", "warn"], "not ready": ["Not ready", "fail"] };
      body.push(h("div", { class: "sec", text: "It needs" }));
      m.needs.forEach(function (n) {
        const st = NEED[n.state] || [n.state, "info"];
        body.push(h("div", { class: "need" }, h("span", { class: "pill " + st[1], text: st[0] }), h("span", { text: n.title + (n.version ? " " + n.version + ": doesn't compile with this game version yet" : "") })));
      });
      const nd = needsOf(m);
      if (nd.blocked.length) body.push(h("div", { class: "why fail" }, h("b", { text: "Can't run yet" }), "Until a working release of " + nd.blocked.map(function (x) { return x.title; }).join(" and ") + " comes out, this mod can't be turned on. Uninstall it, or keep it off and try again after an update."));
      else if (nd.missing.length && !m.enabled) body.push(h("p", { class: "hint", text: "Turn on installs what it needs first and checks that it compiles." }));
    }
    const items = [];
    if (m.update) items.push({ title: "Update to " + m.update.version, sub: "Downloads it from Nexus Mods.", pill: pill("Update", "warn"), hints: [["a", "Update"]], a: function () { updateOne(m); } });
    items.push({
      title: m.enabled ? "Turn off" : needsOf(m).blocked.length ? "Can't turn on yet" : "Turn on", pill: m.enabled ? pill("On", "on") : needsOf(m).blocked.length ? pill("Not ready", "fail") : pill("Off", "off"),
      a: function () { toggleMod(m); }, hints: [["a", m.enabled ? "Turn off" : "Turn on"]]
    });
    (m.settings || []).forEach(function (s) { items.push(settingItem(m, s)); });
    items.push({ title: m.note ? "Edit note" : "Add a note", sub: m.note || "", hints: [["a", "Edit"]],
      a: async function () {
        const t = await ask("Note for " + m.title, "Up to 500 characters. PatchWire keeps it; the mod is not changed.", m.note || "");
        if (t === null) return;
        try { m.note = await go().SetModNote(m.id, t); toast("Note saved."); } catch (e) { toast(msgOf(e), true); }
        render();
      } });
    if (m.downloaded) {
      items.push({
        title: "Uninstall", sub: "Deletes " + m.title + " from PatchWire and the game.", cls: "danger", hints: [["a", "Uninstall"]],
        a: async function () {
          if (!(await uninstall(m.id, m.title))) return;
          ui.pane = "list";
        }
      });
    }
    return { body: body, items: items };
  }

  function settingItem(m, s) {
    const v = m.values[s.key];
    if (s.type === "bool") {
      return {
        title: s.label, sub: s.help, pill: v ? pill("On", "on") : pill("Off", "off"),
        a: function () { setValue(m, s, !v); }, y: function () { resetValue(m, s); },
        hints: [["a", "Change"], ["y", "Default"]]
      };
    }
    const min = s.min !== undefined && s.min !== null ? s.min : 0;
    const max = s.max !== undefined && s.max !== null ? s.max : Math.max(1, v * 2);
    return {
      title: s.label, sub: s.help, value: formatValue(s, v), slider: (v - min) / (max - min || 1),
      adjust: function (d) {
        const step = s.step || (s.type === "int" ? 1 : 0.05);
        let nv = Math.round((v + d * step) / step) * step;
        nv = Math.min(max, Math.max(min, Number(nv.toFixed(6))));
        if (nv !== v) setValue(m, s, nv);
      },
      y: function () { resetValue(m, s); },
      hints: [["dp", "◀ ▶", "Change"], ["y", "Default"]]
    };
  }

  async function setValue(m, s, v) {
    try { const r = await go().SetValue(m.id, s.key, v); m.values[s.key] = r && r.value !== undefined ? r.value : v; } catch (e) { toast(msgOf(e), true); }
    render();
    refreshStatus();
  }
  async function resetValue(m, s) {
    try { const r = await go().ResetValue(m.id, s.key); m.values[s.key] = r && r.value !== undefined ? r.value : s.default; } catch (e) { toast(msgOf(e), true); }
    render();
  }

  /* --- Setup --- */
  const STEP = { done: "Done", needed: "Needed", blocked: "Blocked", unknown: "?" };
  const setupScreen = {
    id: "setup", title: "Setup", note: "What is left between a fresh install and a modded game.",
    badge: function () { return (data.steps || []).filter(function (s) { return s.state !== "done"; }).length; },
    load: async function () { data.steps = await go().SetupSteps(); },
    list: function () {
      return (data.steps || []).map(function (s, i) {
        return {
          key: "step:" + s.key, title: (i + 1) + ". " + s.title, sub: s.detail, pill: pill(STEP[s.state] || s.state, s.state),
          hints: [["a", "Open"]], panel: function () { return stepPanel(s); }
        };
      });
    }
  };

  function stepPanel(s) {
    const body = [h("h2", { text: s.title }), h("div", { class: "meta", text: STEP[s.state] || s.state })];
    body.push.apply(body, para([s.detail]));
    body.push.apply(body, explainFor("steps", s.key, s.state));
    if (s.what) body.push.apply(body, para([s.what]));
    if (s.todo && s.todo.length) body.push(h("ol", {}, s.todo.map(function (t) { return h("li", { text: t }); })));
    if (s.copy) body.push(h("p", {}, "Steam launch options: ", h("b", { class: "mono", text: s.copy })), h("p", { class: "hint", text: "In Game Mode: the game's page, the gear, Properties, Launch Options." }));
    const items = [];
    if (s.action === "build") items.push({ title: "Build now", a: build, hints: [["a", "Build"]] });
    if (s.action === "find_game") {
      items.push({
        title: "Find the game", sub: "Looks in every Steam library.", hints: [["a", "Search"]],
        a: async function () {
          const found = await busy("Looking for the game", go().FindGames());
          if (!found || !found.length) { toast("The game was not found in any Steam library.", true); return; }
          const dir = await pick("Choose the game", found.map(function (g) { return { title: g.source + (g.version ? " · " + g.version : ""), sub: g.path, value: g.path }; }));
          if (dir) await act("Saving", function () { return go().SetGameDir(dir); });
        }
      });
    }
    if (s.action === "install_redscript") {
      items.push({
        title: "Install redscript", sub: "Downloads the checked build and puts it in the game folder.", hints: [["a", "Install"]],
        a: async function () {
          let lines = [];
          try { lines = await go().InstallRedscriptPreview(); } catch (e) { lines = []; }
          if (await confirm("Install redscript?", para(Array.isArray(lines) ? lines : [String(lines)]), { yes: "Install" })) await act("Installing redscript", function () { return go().InstallRedscript(); });
        }
      });
    }
    if (s.key === "game_update") {
      items.push({ title: "Refresh the stock backup", sub: "After a game update: keeps the new game's own scripts.", hints: [["a", "Refresh"]],
        a: function () { return act("Refreshing", function () { return go().RefreshStock(); }); } });
      items.push({ title: "Launch without mods", sub: "Plays the updated game with no mods until they are fixed.", hints: [["a", "Launch"]],
        a: function () { return act("Launching", function () { return go().LaunchWithoutMods(); }); } });
    }
    return { body: body, items: items };
  }

  /* --- Doctor --- */
  const CHECK = { ok: "OK", warn: "Warn", fail: "Fail", info: "Info" };
  const doctorScreen = {
    id: "doctor", title: "Doctor", note: "Checks that find why mods or the game do not work.",
    badge: function () { return (data.checks || []).filter(function (c) { return c.state === "warn" || c.state === "fail"; }).length; },
    load: async function () { data.checks = await go().DoctorChecks(); },
    list: function () {
      const rows = [{ section: "Checks" }];
      (data.checks || []).forEach(function (c, i) {
        rows.push({ key: "check:" + i + c.title, title: c.title, sub: c.detail, pill: pill(CHECK[c.state] || c.state, c.state), hints: [["a", "Details"]],
          panel: function () {
            const body = [h("h2", { text: c.title }), h("div", { class: "meta", text: CHECK[c.state] || c.state })];
            body.push.apply(body, para([c.detail]));
            body.push.apply(body, explainFor("checks", c.title, c.state));
            body.push.apply(body, para(c.extra || []));
            if (c.files && c.files.length) body.push(h("div", { class: "lines", text: c.files.map(function (f) { return f.name + "  " + f.path; }).join("\n") }));
            return { body: body, items: [] };
          } });
      });
      rows.push({ section: "Repair" });
      rows.push({ key: "bisect", title: "Find the broken mod", sub: "Switches mods off in halves until the one causing a crash is found.", hints: [["a", "Open"]],
        panel: bisectPanel });
      rows.push({ key: "reset", title: "Reset to stock", sub: "Puts the game's original scripts back. Mods and settings stay in PatchWire.", cls: "danger", hints: [["a", "Reset"]],
        a: async function () {
          let lines = [];
          try { lines = await go().ResetPreview(); } catch (e) { lines = []; }
          if (await confirm("Reset to stock?", [h("p", { text: "This puts back:" }), h("div", { class: "lines", text: (lines || []).join("\n") })], { hold: true, yes: "reset" })) await act("Resetting", function () { return go().Reset(); });
        },
        panel: function () { return { body: [h("h2", { text: "Reset to stock" })].concat(para(["Puts the game's original scripts back from the backup, and takes PatchWire's built mods out of the game. Your mods and their settings stay in PatchWire: build again to put them back."])), items: [] }; } });
      rows.push({ key: "uninstall", title: "Uninstall everything", sub: "Removes everything PatchWire put in the game folder.", cls: "danger", hints: [["a", "Uninstall"]],
        a: async function () {
          if (await confirm("Uninstall everything?", "Removes every file PatchWire put in the game folder and restores the stock scripts. Your mods, settings and save backups stay in PatchWire's own folder.", { hold: true, yes: "uninstall" })) await act("Uninstalling", function () { return go().Uninstall(); });
        },
        panel: function () { return { body: [h("h2", { text: "Uninstall everything" })].concat(para(["Removes every file PatchWire put in the game folder and puts the stock scripts back. PatchWire's own folder, with your mods, settings and save backups, stays."])), items: [] }; } });
      return rows;
    }
  };

  /* --- Saves --- */
  const REASON = { manual: "Manual", "pre-build": "Before a build", "pre-restore": "Before a restore", "game-update": "Game update" };
  const savesScreen = {
    id: "saves", title: "Saves", note: "Backups of your saved games.",
    load: async function () {
      const r = await Promise.all([go().SavesInfo(), go().ListBackups()]);
      data.saves = r[0]; data.backups = r[1] || [];
    },
    list: function () {
      const sv = data.saves || {};
      const rows = [{ section: (sv.count || 0) + " saves · " + bytes(sv.sizeBytes) }];
      rows.push({ key: "bbb", title: "Back up before each build", pill: sv.backupBeforeBuild ? pill("On", "on") : pill("Off", "off"), hints: [["a", "Change"]],
        a: async function () { try { await go().SetBackupBeforeBuild(!sv.backupBeforeBuild); } catch (e) { toast(msgOf(e), true); } await refresh(); },
        panel: function () { return { body: [h("h2", { text: "Back up before each build" })].concat(para(["Copies your saves before every build, so a broken mod can never cost you a save. Old automatic backups are pruned."])), items: [] }; } });
      rows.push({ key: "now", title: "Back up now", hints: [["a", "Back up"]],
        a: function () { return act("Backing up", function () { return go().BackupNow(""); }, "Saves backed up."); },
        panel: function () { return { body: [h("h2", { text: "Back up now" })].concat(para(["Copies every save to PatchWire's backup folder."])), items: [] }; } });
      rows.push({ section: "Backups" });
      const backups = data.backups || [];
      if (!backups.length) rows.push({ section: data.backups ? "No backups yet" : "Reading..." });
      backups.forEach(function (b) {
        rows.push({ key: "bk:" + b.id, title: when(b.created), sub: (REASON[b.reason] || b.reason) + (b.label ? " · " + b.label : "") + " · " + b.saveCount + " saves · " + bytes(b.zipBytes || b.sizeBytes),
          hints: [["a", "Open"]], panel: function () { return backupPanel(b); } });
      });
      return rows;
    }
  };

  function backupPanel(b) {
    const body = [h("h2", { text: when(b.created) }), h("div", { class: "meta", text: (REASON[b.reason] || b.reason) + " · " + b.saveCount + " saves · " + bytes(b.zipBytes || b.sizeBytes) })];
    body.push.apply(body, para(["Restoring backs up your current saves first, so it can be undone."]));
    return {
      body: body,
      items: [
        { title: "Restore all saves", hints: [["a", "Restore"]],
          a: async function () {
            if (await confirm("Restore this backup?", "Your saves are replaced by the " + b.saveCount + " in this backup. The current ones are backed up first.", { hold: true, yes: "restore" }))
              await act("Restoring", function () { return go().RestoreBackup(b.id); }, "Saves restored.");
          } },
        { title: "Restore one save", hints: [["a", "Choose"]],
          a: async function () {
            const list = await busy("Reading the backup", go().ListBackupSaves(b.id));
            const name = await pick("Restore one save", (list || []).map(function (s) {
              return { title: (s.questLabel || s.name), sub: s.kind + " · level " + Math.round(s.level || 0) + " · " + when(s.timestamp), value: s.name };
            }));
            if (name && await confirm("Restore " + name + "?", "This save is replaced by the copy in the backup. The current one is backed up first.", { hold: true, yes: "restore" }))
              await act("Restoring", function () { return go().RestoreOneSave(b.id, name); }, "Save restored.");
          } },
        { title: "Delete this backup", cls: "danger", hints: [["a", "Delete"]],
          a: async function () {
            if (await confirm("Delete this backup?", "It cannot be undone.", { hold: true, yes: "delete" })) { await act("Deleting", function () { return go().DeleteBackup(b.id); }, "Backup deleted."); ui.pane = "list"; }
          } }
      ]
    };
  }

  /* --- Logs --- */
  const logsScreen = {
    id: "logs", title: "Logs", note: "Open a log, then scroll it with the D-pad.",
    load: async function () { data.logs = await go().LogSources(); },
    list: function () {
      const rows = [];
      (data.logs || []).forEach(function (src) {
        rows.push({ section: src.title });
        if (!src.files || !src.files.length) { rows.push({ key: "nolog:" + src.id, title: "Nothing here yet", sub: src.dir, cls: "dim", panel: function () { return { body: [h("h2", { text: src.title }), h("p", { text: "No files in " + src.dir + " yet." })], items: [] }; } }); return; }
        src.files.slice(0, 8).forEach(function (f) {
          rows.push({ key: "log:" + src.id + f.name, title: f.name, sub: when(f.modified) + " · " + bytes(f.size), hints: [["a", "Read"]], read: true,
            panel: function () { return logPanel(src, f); } });
        });
      });
      return rows;
    }
  };

  const logCache = {};
  function logPanel(src, f) {
    const k = src.id + "/" + f.name;
    const body = [h("h2", { text: src.title }), h("div", { class: "meta", text: f.name })];
    const r = logCache[k];
    if (!r) {
      body.push(h("p", { class: "hint", text: "Reading..." }));
      go().ReadLog(src.id, f.name, 400).then(function (x) { logCache[k] = x; render(); }).catch(function (e) { logCache[k] = { error: msgOf(e) }; render(); });
    } else if (r.error) body.push(h("p", { text: r.error }));
    else {
      (r.facts || []).forEach(function (x) { body.push(h("p", {}, h("b", { text: x.label + ": " }), x.value)); });
      const pre = h("div", { class: "lines" });
      (r.lines || []).forEach(function (l) { pre.appendChild(h("div", { class: l.level || "", text: l.text })); });
      if (r.cut) body.push(h("p", { class: "hint", text: "The last " + (r.lines || []).length + " of " + r.total + " lines." }));
      body.push(pre);
    }
    return { body: body, items: [] };
  }

  /* --- Settings --- */
  const settingsScreen = {
    id: "settings", title: "Settings", note: "",
    load: async function () {
      const r = await Promise.all([go().SettingsInfo(), go().GameOptions().catch(function () { return null; }), go().StorageInfo(), go().Platform()]);
      data.settings = r[0]; data.gameOpts = r[1]; data.storage = r[2]; data.platform = r[3];
    },
    list: function () {
      const st = data.settings || {}, go2 = data.gameOpts, sto = data.storage || { rows: [] };
      const rows = [{ section: "Game" }];
      if (go2 && !go2.unavailable) {
        rows.push({ key: "censor", title: "Censor nudity", pill: go2.censorNudity ? pill("On", "on") : pill("Off", "off"), hints: [["a", "Change"]],
          a: async function () { try { await go().SetCensorNudity(!go2.censorNudity); } catch (e) { toast(msgOf(e), true); } await refresh(); },
          panel: function () { return { body: [h("h2", { text: "Censor nudity" })].concat(para(["The game's own setting, changed in its settings file. Close the game first."])), items: [] }; } });
      }
      rows.push({ key: "bbb2", title: "Back up saves before each build", pill: st.backupBeforeBuild ? pill("On", "on") : pill("Off", "off"), hints: [["a", "Change"]],
        a: async function () { try { await go().SetBackupBeforeBuild(!st.backupBeforeBuild); } catch (e) { toast(msgOf(e), true); } await refresh(); } });
      rows.push({ section: "Nexus Mods" });
      rows.push({ key: "nexus", title: st.hasKey ? "Account: " + (st.account ? st.account.name : "connected") : "Add your Nexus key", sub: st.hasKey ? (st.account && st.account.premium ? "Premium: install and update from the Nexus screen. " : "Free account: browse and check updates. ") + "A replaces the key." : "Lets PatchWire browse Nexus, install mods and check for updates.", hints: [["a", st.hasKey ? "Replace" : "Add"]],
        a: async function () {
          const key = await ask("Nexus Mods API key", "On nexusmods.com: your account, Site preferences, API Keys (Personal API Key). Paste it here; in Desktop Mode, Ctrl+V works.", "", { secret: true });
          if (!key) return;
          try { const acc = await busy("Checking the key", go().SaveNexusKey(key)); toast("Signed in as " + (acc && acc.name ? acc.name : "your account") + "."); } catch (e) { toast(msgOf(e), true); }
          await refresh();
        },
        panel: function () { return { body: [h("h2", { text: "Nexus Mods key" })].concat(para(["PatchWire uses your personal API key to browse Nexus Mods, download the mods you install (Premium accounts only: Nexus's rule for apps), and ask which of your mods have newer versions. The key is only ever sent to Nexus Mods, and is kept in a private file in ~/.config/patchwire, readable only by you."])), items: [] }; } });
      if (st.hasKey) {
        rows.push({ key: "auto", title: "Check for mod updates", pill: st.autoCheck ? pill("On", "on") : pill("Off", "off"), hints: [["a", "Change"], ["x", "Check now"]],
          a: async function () { try { await go().SetNexusAutoCheck(!st.autoCheck); } catch (e) { toast(msgOf(e), true); } await refresh(); },
          x: function () { return act("Checking Nexus", function () { return go().CheckModUpdates(); }, "Checked."); } });
      }
      rows.push({ section: "Storage" });
      sto.rows.forEach(function (r) { rows.push({ key: "sto:" + r.id, title: r.title, sub: r.dir, value: bytes(r.bytes), cls: r.exists ? "" : "dim" }); });
      if (sto.oldLogCount) {
        rows.push({ key: "oldlogs", title: "Delete old build logs", sub: sto.oldLogCount + " logs older than " + sto.oldLogDays + " days · " + bytes(sto.oldLogBytes), hints: [["a", "Delete"]],
          a: async function () { if (await confirm("Delete old build logs?", sto.oldLogCount + " logs, " + bytes(sto.oldLogBytes) + ".", { yes: "Delete" })) await act("Deleting", function () { return go().DeleteOldBuildLogs(); }, "Deleted."); } });
      }
      rows.push({ section: "PatchWire" });
      rows.push({ key: "desk", title: "Desktop layout", sub: "The full layout, for a mouse and keyboard.", hints: [["a", "Switch"]],
        a: function () { location.href = "index.html?desktop"; } });
      rows.push({ key: "about", title: "PatchWire " + (st.version || ""), sub: (data.platform ? data.platform.name : "") + " · fan-made, not affiliated with CD PROJEKT RED", cls: "dim",
        panel: function () { return { body: [h("h2", { text: "Controls" }), h("div", { class: "lines", text: CONTROLS })], items: [] }; } });
      return rows;
    }
  };


  /* --- Find the broken mod (bisect) --- */
  function bisectPanel() {
    const b = data.bisect;
    const body = [h("h2", { text: "Find the broken mod" })];
    const items = [];
    if (!b) {
      go().BisectStatus().then(function (x) { data.bisect = x; render(); }).catch(function (e) { data.bisect = { state: "start", error: msgOf(e) }; render(); });
      body.push(h("p", { class: "hint", text: "Reading..." }));
      return { body: body, items: items };
    }
    async function step(fn, text) {
      try { data.bisect = await busy(text, fn()); if (data.bisect.error) logErr("Find the broken mod", data.bisect.error + "\n" + (data.bisect.output || []).join("\n")); } catch (e) { toast(msgOf(e), true); }
      await refresh();
    }
    if (b.notice) body.push(h("div", { class: "why" }, h("b", { text: "Note" }), b.notice));
    if (b.error) body.push(h("div", { class: "why fail" }, h("b", { text: "The round did not build" }), b.error));
    if (b.state === "start") {
      body.push.apply(body, para(["Use this when the game crashes or misbehaves and you do not know which mod is to blame.",
        "PatchWire saves your current setup, turns half of your mods off and builds. You play a little and say whether the problem is still there. After about " + (b.rounds || "a few") + " rounds it names the mod. Your setup is put back at the end."]));
      if (b.blocked) body.push(h("div", { class: "why warn" }, h("b", { text: "Not yet" }), b.blocked));
      else items.push({ title: "Start the search", hints: [["a", "Start"]], a: function () { return step(function () { return go().BisectStart(); }, "Setting up round 1"); } });
    } else if (b.state === "round") {
      body.push(h("div", { class: "meta", text: "Round " + b.round + " of about " + b.total }));
      body.push.apply(body, para([b.allOff ? "All mods are off this round." : "These mods are on this round:"]));
      if (!b.allOff) body.push(h("div", { class: "lines", text: (b.on || []).map(function (m) { return m.title; }).join("\n") }));
      body.push(h("div", { class: "why" }, h("b", { text: "What to do" }), "Launch the game and try what went wrong before. Then come back and answer."));
      if (b.error) items.push({ title: "Build this round again", hints: [["a", "Build"]], a: function () { return step(function () { return go().BisectContinue(); }, "Building"); } });
      items.push({ title: "Launch the game to test", hints: [["a", "Launch"]], a: launch });
      items.push({ title: "The problem is still there", hints: [["a", "Answer"]], a: function () { return step(function () { return go().BisectAnswer("broken"); }, "Next round"); } });
      items.push({ title: "The problem is gone", hints: [["a", "Answer"]], a: function () { return step(function () { return go().BisectAnswer("works"); }, "Next round"); } });
      items.push({ title: "I can't tell", sub: "Ends the search without a guess.", hints: [["a", "Answer"]], a: function () { return step(function () { return go().BisectAnswer("skip"); }, "Ending"); } });
      items.push({ title: "Stop and put my mods back", cls: "danger", hints: [["a", "Stop"]], a: async function () {
        if (await confirm("Stop the search?", "Your mods go back to how they were before the search.", { yes: "Stop" })) await step(function () { return go().BisectCancel(); }, "Putting your mods back");
      } });
    } else if (b.state === "result") {
      if (b.notAMod) body.push(h("div", { class: "why warn" }, h("b", { text: "Not a mod" }), "The problem happened with every mod off, so it is not caused by a PatchWire mod. Check the game itself: Doctor checks, and Steam's Verify integrity of game files."));
      else if (b.culprit && b.culprit.id) body.push(h("div", { class: "why fail" }, h("b", { text: "Found it" }), b.culprit.title + " is the most likely cause."));
      else body.push.apply(body, para(["The search ended without a result."]));
      if (b.culprit && b.culprit.id) items.push({ title: "Put my mods back, " + b.culprit.title + " off", hints: [["a", "Finish"]], a: function () { return step(function () { return go().BisectRestore(true); }, "Putting your mods back"); } });
      items.push({ title: "Put all my mods back", hints: [["a", "Finish"]], a: function () { return step(function () { return go().BisectRestore(false); }, "Putting your mods back"); } });
    } else {
      body.push.apply(body, para(["State: " + b.state]));
      items.push({ title: "Stop and put my mods back", hints: [["a", "Stop"]], a: function () { return step(function () { return go().BisectCancel(); }, "Putting your mods back"); } });
    }
    return { body: body, items: items };
  }

  /* --- Add mods: archives in the downloads folder --- */
  const VERDICT = { ok: ["Ready", "ok"], update: ["Update", "warn"], installed: ["Installed", "off"], refused: ["Can't add", "fail"] };
  const addScreen = {
    id: "add", title: "Add mods", note: "Mod archives in your downloads folder.",
    load: async function () {
      data.folder = await go().ModsFolder();
      data.downloads = data.folder ? await go().ScanDownloads(data.folder) : [];
    },
    list: function () {
      const folderHelp = function () { return { body: [h("h2", { text: "Downloads folder" })].concat(para([
        "PatchWire looks here for mod archives (.zip, .7z, .rar) you downloaded from Nexus Mods.",
        "With Nexus Premium, the Nexus screen installs mods for you. Otherwise: in Desktop Mode, open Nexus Mods in a browser, choose Manual download, and save to this folder. Back in Game Mode the mod shows up here."])), items: [] }; };
      const rows = [];
      if (!data.folder) {
        rows.push({ section: "Choose where your downloads are" });
        rows.push({ key: "usedl", title: "Use my Downloads folder", sub: "Where browsers save files.", hints: [["a", "Use"]], panel: folderHelp,
          a: function () { return act("Saving", function () { return go().UseDownloadsFolder(); }, "Looking in Downloads."); } });
        rows.push({ key: "mkdl", title: "Make a Cyberpunk Mods folder", sub: "Inside Downloads, just for mods.", hints: [["a", "Make"]], panel: folderHelp,
          a: function () { return act("Making the folder", function () { return go().CreateModsFolder(); }, "Made Downloads/Cyberpunk Mods."); } });
      } else {
        rows.push({ key: "folder", title: "Folder", sub: data.folder, hints: [["a", "Change"]], panel: folderHelp,
          a: async function () {
            try { const d = await go().PickModsFolder(); if (d) toast("Looking in " + d + "."); } catch (e) { toast(msgOf(e), true); }
            await refresh();
          } });
      }
      const dl = data.downloads || [];
      const order = { ok: 0, update: 1, refused: 2, installed: 3 };
      dl.slice().sort(function (a, b) { return (order[a.verdict] || 9) - (order[b.verdict] || 9); }).forEach(function (r) {
        const v = VERDICT[r.verdict] || [r.verdict, "info"];
        rows.push({ key: "dl:" + r.file, title: r.name || r.filename, sub: (r.version ? "v" + r.version + " · " : "") + (r.kind || "") + " · " + bytes(r.size),
          pill: pill(v[0], v[1]), cls: r.verdict === "installed" ? "dim" : "", hints: [["a", r.verdict === "ok" || r.verdict === "update" ? "Install" : "Details"]],
          a: r.verdict === "ok" || r.verdict === "update" ? function () { installDownload(r); } : null,
          panel: function () { return downloadPanel(r); } });
      });
      if (!dl.length && data.folder) rows.push({ section: "No mod archives in this folder yet" });
      return rows;
    }
  };

  function downloadPanel(r) {
    const body = [h("h2", { text: r.name || r.filename }), h("div", { class: "meta", text: r.filename + (r.nexus_id ? " · Nexus " + r.nexus_id : "") })];
    if (r.verdict === "refused") body.push(h("div", { class: "why fail" }, h("b", { text: "Why it can't be added" }), (r.reasons || []).join(" ")));
    else if (r.reasons && r.reasons.length) body.push.apply(body, para(r.reasons));
    if (r.requires && r.requires.length) body.push(h("div", { class: "why warn" }, h("b", { text: "Needs" }), r.requires.join(", ") + ". Install them from Frameworks."));
    if (r.other_game) body.push(h("p", { class: "hint", text: "This looks like a mod for a different game." }));
    body.push(h("p", { class: "hint", text: (r.files || []).length + " files. New mods start off: turn them on in Mods." }));
    const items = [];
    if (r.verdict === "ok" || r.verdict === "update") items.push({ title: r.verdict === "update" ? "Install this update" : "Install", hints: [["a", "Install"]], a: function () { installDownload(r); } });
    return { body: body, items: items };
  }

  async function installDownload(r) {
    try {
      const m = await busy("Installing", go().InstallDownload(r.file));
      toast((m && (m.name || m.title) ? (m.name || m.title) : "The mod") + " is installed and off. Turn it on in Mods, then build.");
    } catch (e) { toast(msgOf(e), true); }
    await refresh();
  }

  /* --- Nexus: browse, search, install, update --- */
  // The list is the search box, the list picker, the updates of installed
  // mods, then the mods. A mod's panel loads its files and what it needs when
  // the row is first focused, and offers Install (or Update).
  const NX_LISTS = [["trending", "Hot this month"], ["popular", "Most popular"], ["latest", "Newest"], ["updated", "Recently updated"]];
  const NX_SORTS = [["relevance", "Best match"], ["endorsements", "Most endorsed"], ["downloads", "Most downloaded"], ["updated", "Recently updated"], ["new", "Newest"]];
  const nx = { list: 0, sort: 0, query: "", mods: null, total: 0, error: "", details: {}, loading: {} };

  function compact(n) {
    if (n >= 1e6) return (n / 1e6).toFixed(1) + "M";
    if (n >= 1e3) return (n / 1e3).toFixed(1) + "k";
    return String(n || 0);
  }
  function day(iso) {
    if (!iso) return "";
    const d = new Date(iso);
    return isNaN(d) || d.getFullYear() < 2000 ? "" : d.toLocaleDateString(undefined, { year: "numeric", month: "short", day: "numeric" });
  }

  async function nxLoad() {
    nx.error = "";
    try {
      if (nx.query) {
        const r = await go().NexusSearch(nx.query, NX_SORTS[nx.sort][0]);
        nx.mods = r.mods || []; nx.total = r.total || 0;
      } else {
        nx.mods = await go().NexusBrowse(NX_LISTS[nx.list][0]) || []; nx.total = nx.mods.length;
      }
    } catch (e) { nx.mods = []; nx.total = 0; nx.error = msgOf(e); }
  }

  const nexusScreen = {
    id: "nexus", title: "Nexus", note: "Find mods on Nexus Mods and install them.",
    badge: function () { return ui.status && ui.status.modUpdates ? ui.status.modUpdates : 0; },
    load: async function () {
      const r = await Promise.all([go().SettingsInfo(), go().ListMods(), nxLoad()]);
      data.settings = r[0]; data.mods = r[1];
    },
    list: function () {
      const st = data.settings || {};
      const rows = [];
      if (!st.hasKey) {
        rows.push({ section: "Connect your Nexus account" });
        rows.push({ key: "nx:key", title: "Add your Nexus key", sub: "Needed to browse and install. Search works without it.", hints: [["a", "Add"]],
          a: addNexusKey, panel: keyHelpPanel });
      }
      rows.push({ section: "Find mods" });
      rows.push({ key: "nx:search", title: nx.query ? "Search: " + nx.query : "Search Nexus", sub: nx.query ? "A changes the words, X clears the search." : "Type a few words from the mod's name.",
        hints: nx.query ? [["a", "Change"], ["x", "Clear"]] : [["a", "Search"]],
        a: searchNexus, x: nx.query ? function () { nx.query = ""; ui.li = 0; refresh(); } : null,
        panel: function () { return { body: [h("h2", { text: "Search Nexus" })].concat(para(["Finds Cyberpunk 2077 mods whose name holds every word you type. \"stash filter\" finds Stash Filters.",
          "Steam + X opens the on-screen keyboard. Mods marked as adult content are not shown."])), items: [] }; } });
      if (nx.query) {
        rows.push({ key: "nx:sort", title: "Sort", value: NX_SORTS[nx.sort][1], hints: [["dp", "◀ ▶", "Change"]],
          adjust: function (d) { nx.sort = (nx.sort + d + NX_SORTS.length) % NX_SORTS.length; refresh(); },
          a: function () { nx.sort = (nx.sort + 1) % NX_SORTS.length; refresh(); } });
      } else {
        rows.push({ key: "nx:list", title: "Show", value: NX_LISTS[nx.list][1], hints: [["dp", "◀ ▶", "Change"]],
          adjust: function (d) { nx.list = (nx.list + d + NX_LISTS.length) % NX_LISTS.length; refresh(); },
          a: function () { nx.list = (nx.list + 1) % NX_LISTS.length; refresh(); } });
      }
      const ups = (data.mods || []).filter(function (m) { return m.update; });
      if (st.hasKey) {
        rows.push({ section: "Your mods" });
        rows.push({ key: "nx:updates", title: ups.length ? (ups.length === 1 ? "1 update ready" : ups.length + " updates ready") : "Your mods are up to date",
          sub: ups.length ? ups.map(function (m) { return m.title; }).join(", ") : (st.lastChecked ? "Checked " + when(st.lastChecked) + ". X checks again." : "X checks now."),
          pill: ups.length ? pill("Update", "warn") : null, cls: ups.length ? "" : "dim",
          hints: ups.length ? [["a", "Update all"], ["x", "Check again"]] : [["x", "Check now"]],
          a: ups.length ? function () { updateAll(ups); } : null,
          x: function () { return act("Checking Nexus for updates", function () { return go().CheckModUpdates(); }, "Checked your mods."); },
          panel: function () { return updatesPanel(ups); } });
      }
      rows.push({ section: nx.query ? (nx.total > (nx.mods || []).length ? "Results: " + (nx.mods || []).length + " of " + nx.total : "Results") : NX_LISTS[nx.list][1] });
      if (nx.error) rows.push({ key: "nx:err", title: "Couldn't reach Nexus", sub: nx.error, cls: "dim", hints: [["a", "Try again"]], a: refresh });
      else if (!(nx.mods || []).length) rows.push({ section: nx.query ? "Nothing found. Try fewer or shorter words." : "Nothing to show." });
      (nx.mods || []).forEach(function (m) { rows.push(nexusRow(m)); });
      return rows;
    }
  };

  function keyHelpPanel() {
    return { body: [h("h2", { text: "Your Nexus key" })].concat(para([
      "PatchWire talks to Nexus Mods with your personal API key. On nexusmods.com: your account, Site preferences, API Keys. Copy the Personal API Key and paste it here.",
      "Installing straight from Nexus needs a Premium account: that is Nexus's rule for apps. With a free account you can still browse, check for updates, and add mods you download yourself on the Add mods screen."])), items: [] };
  }

  async function addNexusKey() {
    const key = await ask("Nexus Mods API key", "On nexusmods.com: your account, Site preferences, API Keys (Personal API Key). In Desktop Mode, Ctrl+V pastes.", "", { secret: true });
    if (!key) return;
    try { const acc = await busy("Checking the key", go().SaveNexusKey(key)); toast("Signed in as " + (acc && acc.name ? acc.name : "your account") + (acc && acc.premium ? " · Premium." : ".")); } catch (e) { toast(msgOf(e), true); }
    await refresh();
  }

  async function searchNexus() {
    const q = await ask("Search Nexus", "Words from the mod's name.", nx.query, { yes: "Search" });
    if (q === null) return;
    nx.query = q; ui.li = 0;
    await busy("Searching Nexus", refresh());
  }

  function nexusRow(m) {
    const facts = [compact(m.endorsements) + " endorsements"];
    if (m.category) facts.push(m.category);
    return {
      key: "nx:mod:" + m.id, title: m.name, sub: m.summary || facts.join(" · "),
      value: compact(m.endorsements) + " ♥",
      pill: m.update ? pill("Update", "warn") : m.installed ? pill("Installed", "ok") : m.framework ? pill("Framework", "info") : null,
      hints: m.framework ? [["a", "Details"]] : [["a", "Details"], ["x", m.update ? "Update" : m.installed ? "Reinstall" : "Install"]],
      x: m.framework ? null : function () { installNexus(m, null); },
      panel: function () { return nexusPanel(m); }
    };
  }

  // details loads a mod's files and needs once; the panel redraws when they arrive.
  function details(id) {
    if (nx.details[id] || nx.loading[id]) return nx.details[id];
    nx.loading[id] = true;
    go().NexusDetails(id).then(function (d) { nx.details[id] = d; }).catch(function (e) { nx.details[id] = { error: msgOf(e) }; })
      .finally(function () { delete nx.loading[id]; render(); });
    return null;
  }

  function nexusPanel(m) {
    const body = [];
    if (m.pictureUrl) body.push(h("img", { class: "shot", src: m.pictureUrl, alt: "", onerror: function (e) { e.target.remove(); } }));
    body.push(h("h2", { text: m.name }));
    const meta = [m.author ? "by " + m.author : "", m.version ? "v" + m.version : "", day(m.updated) ? "updated " + day(m.updated) : "", m.category || ""].filter(Boolean);
    body.push(h("div", { class: "meta", text: meta.join(" · ") }));
    body.push(h("div", { class: "stats" },
      h("span", {}, h("b", { text: compact(m.endorsements) }), " endorsements"),
      m.downloads ? h("span", {}, h("b", { text: compact(m.downloads) }), " downloads") : null));
    if (m.summary) body.push(h("p", { text: m.summary }));
    const items = [];
    if (m.framework) {
      body.push(h("div", { class: "why" }, h("b", { text: "A framework" }), "Other mods are built on this. PatchWire installs it from its official release on the Frameworks screen, and adds it for you when a mod needs it."));
      return { body: body, items: items };
    }
    const d = details(m.id);
    if (!d) { body.push(h("p", { class: "hint", text: "Reading its files and what it needs…" })); return { body: body, items: items }; }
    if (d.error) { body.push(h("div", { class: "why fail" }, h("b", { text: "Couldn't read this mod" }), d.error)); return { body: body, items: [{ title: "Try again", hints: [["a", "Retry"]], a: function () { delete nx.details[m.id]; render(); } }] }; }

    if (d.installed) {
      const st = m.update ? "Version " + m.update + " is out; you have " + (d.installedVersion || "an older one") + "." : "Installed" + (d.installedVersion ? ", version " + d.installedVersion : "") + ". Find it on the Mods screen.";
      body.push(h("div", { class: "why " + (m.update ? "warn" : "") }, h("b", { text: m.update ? "Update ready" : "You have this" }), st));
    }
    const needs = d.needs || [];
    if (needs.length) {
      const NEED = { "installed": ["Installed", "ok"], "will install": ["Added for you", "info"], "not ready": ["Not ready", "fail"], "missing": ["Installs with it", "info"], "optional": ["Optional", "off"], "outside": ["Not on Nexus", "warn"] };
      body.push(h("div", { class: "sec", text: "It needs" }));
      needs.forEach(function (n) {
        const s = NEED[n.state] || [n.state, "info"];
        body.push(h("div", { class: "need" }, h("span", { class: "pill " + s[1], text: s[0] }), h("span", { text: n.name + (n.notes ? ": " + n.notes : "") + (n.state === "outside" && n.url ? " (" + n.url + ")" : "") })));
      });
      const notReady = needs.filter(function (n) { return n.state === "not ready"; });
      if (notReady.length) body.push(h("div", { class: "why warn" }, h("b", { text: "Can't work yet" }), notReady.map(function (n) { return n.name + " " + n.faultVersion; }).join(" and ") + " didn't compile with this version of the game when PatchWire last tried, so it can't add " + (notReady.length > 1 ? "them" : "it") + " yet. Install tries the newest release again and puts everything back if it still fails."));
      if (needs.some(function (n) { return n.state === "missing"; })) body.push(h("p", { class: "hint", text: "Install adds the mods marked Installs with it first. If one of them can't be installed, this mod isn't either. Optional ones are left out: install them from their own pages if you want them." }));
      if (needs.some(function (n) { return n.state === "outside"; })) body.push(h("p", { class: "hint", text: "Mods marked Not on Nexus come from elsewhere. PatchWire can't check or install them." }));
    } else if (d.needsErr) body.push(h("p", { class: "hint", text: "Couldn't read what it needs: " + d.needsErr }));
    if (!d.premium) body.push(h("div", { class: "why warn" }, h("b", { text: "Needs Nexus Premium" }), "Nexus only lets apps download for Premium accounts. With a free account, download it from " + d.url + " and add it on the Add mods screen."));

    const files = d.files || [];
    const file = files.filter(function (f) { return f.id === d.fileId; })[0];
    const verb = m.update ? "Update to " + m.update : d.installed ? "Reinstall" : "Install";
    const blocked = needs.filter(function (n) { return n.state === "not ready"; });
    if (blocked.length) {
      items.push({ title: "Can't install yet", sub: "Waiting on " + blocked.map(function (n) { return n.name; }).join(" and ") + ".", pill: pill("Not ready", "fail"), hints: [["a", "Why"]],
        a: function () { info("Can't install " + m.name + " yet", para([m.name + " needs " + blocked.map(function (n) { return n.name + " " + n.faultVersion; }).join(" and ") + ", which doesn't compile with this version of the game.", "When a new release comes out, this button turns back into Install: PatchWire checks it before adding anything."])); } });
    } else if (file) {
      items.push({ title: verb, sub: file.name + (file.version ? " " + file.version : "") + " · " + bytes(file.size), hints: [["a", verb]],
        a: function () { installNexus(m, file.id); } });
    } else if (files.length) {
      items.push({ title: verb + "…", sub: files.length + " files to choose from", hints: [["a", "Choose"]], a: function () { installNexus(m, null); } });
    } else body.push(h("p", { class: "hint", text: "This mod has no files to download right now." }));
    if (d.installed) items.push({ title: "Uninstall", sub: "Deletes " + m.name + " from PatchWire and the game.", cls: "danger", hints: [["a", "Uninstall"]],
      a: async function () { if (await uninstall(d.installed, m.name)) { delete nx.details[m.id]; ui.pane = "list"; await refresh(); } } });
    if (file && files.length > 1 && !blocked.length) items.push({ title: "Choose another file", sub: files.length + " files: optional parts, other versions", hints: [["a", "Choose"]], a: function () { installNexus(m, null, true); } });
    body.push(h("p", { class: "hint", text: d.url }));
    return { body: body, items: items };
  }

  // installNexus installs a mod: fileId picks the file; null picks the main
  // one, or asks when there is no obvious one (always with choose set).
  async function installNexus(m, fileId, choose) {
    let d = nx.details[m.id];
    if (fileId === null) {
      if (!d || d.error) {
        try { d = nx.details[m.id] = await busy("Reading " + m.name, go().NexusDetails(m.id)); } catch (e) { toast(msgOf(e), true); return; }
      }
      const files = d.files || [];
      if (!files.length) { toast(m.name + " has no files to download.", true); return; }
      if (d.fileId && !choose) fileId = d.fileId;
      else {
        fileId = await pick("Which file?", files.map(function (f) {
          return { title: f.name + (f.version ? " " + f.version : ""), sub: (f.category || "").toLowerCase() + " · " + bytes(f.size) + (day(f.uploaded) ? " · " + day(f.uploaded) : ""), value: f.id };
        }), "This mod comes in several files. Main files are the mod itself; optional files add to it.");
        if (fileId === null) return;
      }
    }
    if (d && !d.premium) { await info("Needs Nexus Premium", "Nexus only lets apps download for Premium accounts. With a free account, download " + m.name + " from " + d.url + " and add it on the Add mods screen."); return; }
    const blocked = d ? (d.needs || []).filter(function (n) { return n.state === "not ready"; }) : [];
    if (blocked.length) { await info("Can't install " + m.name + " yet", para([m.name + " needs " + blocked.map(function (n) { return n.name + " " + n.faultVersion; }).join(" and ") + ", which doesn't compile with this version of the game.", "Try again when a new release comes out."])); return; }
    const outside = d ? (d.needs || []).filter(function (n) { return n.state === "outside"; }) : [];
    if (outside.length && !(await confirm("It needs something PatchWire can't check", para([m.name + " also needs " + outside.map(function (n) { return n.name + (n.url ? " (" + n.url + ")" : ""); }).join(", ") + ", which isn't on Nexus.", "PatchWire can't check or install that. Install " + m.name + " anyway?"]), { yes: "Install anyway" }))) return;
    let r;
    try { r = await busy((m.update ? "Updating " : "Installing ") + m.name, go().NexusInstall(m.id, fileId)); } catch (e) { toast(msgOf(e), true); await refresh(); return; }
    delete nx.details[m.id];
    if (!r.ok) { logErr("Nexus install", [r.line].concat(r.output || []).join("\n")); delete nx.details[m.id]; await info(r.line, para(r.output || [])); await refresh(); return; }
    const notes = (r.output || []).filter(Boolean);
    if (r.mod && !r.enabled) {
      if (await confirm(r.line, para(notes.concat(["Turn it on and build now, so it is in your next game?"])), { yes: "Turn on and build", no: "Later" })) {
        try { for (const id of [r.mod].concat(r.also || [])) await go().SetEnabled(id, true); } catch (e) { toast(msgOf(e), true); await refresh(); return; }
        await build();
        return;
      }
      toast(m.name + " is installed and off. Turn it on in Mods.");
    } else if (r.mod) {
      if (await confirm(r.line, para(notes.concat(["Build now, so the change is in your next game?"])), { yes: "Build", no: "Later" })) {
        try { for (const id of r.also || []) await go().SetEnabled(id, true); } catch (e) { toast(msgOf(e), true); }
        await build(); return;
      }
    } else toast(r.line);
    await refresh();
  }

  function updatesPanel(ups) {
    const body = [h("h2", { text: ups.length ? "Updates" : "Up to date" })];
    if (!ups.length) body.push.apply(body, para(["None of the mods you installed from Nexus has a newer version, as far as the last check knows. X checks again now.", "PatchWire also checks once a day when the app starts (Settings, Check for mod updates)."]));
    ups.forEach(function (m) { body.push(h("p", {}, h("b", { text: m.title }), " " + (m.download && m.download.version ? m.download.version + " → " : "→ ") + m.update.version)); });
    const items = [];
    if (ups.length) items.push({ title: "Update all", sub: "Downloads and installs each new version. Mods stay on or off as they are.", hints: [["a", "Update all"]], a: function () { updateAll(ups); } });
    return { body: body, items: items };
  }

  async function updateAll(ups) {
    if (!(await confirm("Update " + (ups.length === 1 ? ups[0].title : ups.length + " mods") + "?", para(ups.map(function (m) { return m.title + ": " + (m.download && m.download.version ? m.download.version + " → " : "") + m.update.version; }).concat(["Each downloads from Nexus and replaces the installed version. Your settings and the on/off state stay."])), { yes: "Update" }))) return;
    let r;
    try { r = await busy("Updating your mods", go().NexusUpdateAll()); } catch (e) { toast(msgOf(e), true); await refresh(); return; }
    if (!r.ok) { logErr("Nexus update", [r.line].concat(r.output || []).join("\n")); await info("Some updates failed", para([r.line].concat(r.output || []))); await refresh(); return; }
    nx.details = {};
    if (await confirm(r.line, para(r.output || []), { yes: "Build now", no: "Later" })) { await build(); return; }
    await refresh();
  }

  // updateOne updates one downloaded mod from the Mods screen.
  async function updateOne(m) {
    await installNexus({ id: m.update.nexusId, name: m.title, update: m.update.version }, null);
  }

  /* --- Profiles --- */
  const profilesScreen = {
    id: "profiles", title: "Profiles", note: "Saved sets of mods and their settings.",
    load: async function () { data.profiles = await go().ProfilesState(); },
    list: function () {
      const st = data.profiles || { profiles: [] };
      const rows = [{ section: st.active ? "Active: " + st.active + (st.edited ? " (edited)" : "") : "No profile active" }];
      if (st.active && st.edited) rows.push({ key: "psave", title: "Save changes to " + st.active, hints: [["a", "Save"]],
        a: function () { return act("Saving", function () { return go().SaveProfile(); }, "Saved " + st.active + "."); } });
      rows.push({ key: "pnew", title: "Save current mods as a new profile", hints: [["a", "Name it"]],
        a: async function () {
          const name = await ask("New profile", "A name for the mods and settings you have now.", "");
          if (name) await act("Saving", function () { return go().SaveProfileAs(name, ""); }, "Saved " + name + ".");
        } });
      if (st.canUndo) rows.push({ key: "undo", title: "Undo to the last working build", sub: "Puts back the mods of your last build that worked.", hints: [["a", "Undo"]],
        a: async function () {
          let plan = null;
          try { plan = await go().PreviewUndo(); } catch (e) { toast(msgOf(e), true); return; }
          if (await confirm("Undo to the last working build?", planBody(plan), { yes: "Undo" })) await act("Undoing", function () { return go().UndoToLastWorking(); }, "Done. Build to apply.");
        } });
      rows.push({ section: "Profiles" });
      (st.profiles || []).forEach(function (p) {
        rows.push({ key: "p:" + p.name, title: p.name, sub: p.on + " of " + p.mods + " mods on" + (p.note ? " · " + p.note : ""), pill: p.active ? pill("Active", "on") : null, hints: [["a", "Open"]],
          panel: function () { return profilePanel(p); } });
      });
      if (!(st.profiles || []).length) rows.push({ section: "None saved yet" });
      return rows;
    }
  };

  function planBody(plan) {
    const out = para([plan && plan.summary]);
    const ch = (plan && plan.changes) || [];
    if (ch.length) out.push(h("div", { class: "lines", text: ch.map(function (c) { return typeof c === "string" ? c : (c.title || c.mod || c.id || "") + (c.what ? ": " + c.what : c.change ? ": " + c.change : ""); }).join("\n") }));
    ((plan && plan.missing) || []).forEach(function (m) { out.push(h("p", { class: "hint", text: "Missing: " + (m.title || m.id || m.name || JSON.stringify(m)) })); });
    return out;
  }

  function profilePanel(p) {
    const body = [h("h2", { text: p.name }), h("div", { class: "meta", text: p.on + " of " + p.mods + " mods on · saved " + when(p.updated || p.created) })];
    if (p.note) body.push.apply(body, para([p.note]));
    return { body: body, items: [
      { title: "Switch to this profile", hints: [["a", "Switch"]],
        a: async function () {
          let plan = null;
          try { plan = await go().PreviewProfile(p.name); } catch (e) { toast(msgOf(e), true); return; }
          if (await confirm("Switch to " + p.name + "?", planBody(plan), { yes: "Switch" })) await act("Switching", function () { return go().ApplyProfile(p.name); }, "Switched to " + p.name + ". Build to apply.");
        } },
      { title: "Delete this profile", cls: "danger", hints: [["a", "Delete"]],
        a: async function () {
          if (await confirm("Delete " + p.name + "?", "Your mods stay as they are; only the saved profile goes.", { hold: true, yes: "delete" })) { await act("Deleting", function () { return go().DeleteProfile(p.name); }, "Deleted."); ui.pane = "list"; }
        } }
    ] };
  }

  /* --- Frameworks (Linux) --- */
  const frameworksScreen = {
    id: "frameworks", title: "Frameworks", note: "The mod loaders that bigger mods need.",
    linuxOnly: true,
    badge: function () { return (data.frameworks || []).filter(function (f) { return f.needed && !f.installed; }).length + (data.fwProblems || []).length; },
    load: async function () {
      const r = await Promise.all([go().FrameworkList(), go().FrameworkProblems()]);
      data.frameworks = r[0] || []; data.fwProblems = r[1] || [];
    },
    list: function () {
      const fw = data.frameworks || [];
      const rows = [];
      const missing = fw.filter(function (f) { return f.needed && !f.installed; });
      if (missing.length) rows.push({ key: "fwneed", title: "Install what your mods need", sub: missing.map(function (f) { return f.title; }).join(", "), pill: pill(missing.length + " missing", "warn"), hints: [["a", "Install"]],
        a: function () { return installFw([], missing.map(function (f) { return f.title; }).join(", ")); },
        panel: function () { return { body: [h("h2", { text: "Install what your mods need" })].concat(para(["Downloads " + missing.map(function (f) { return f.title; }).join(", ") + " from their official GitHub releases, checks each download, and puts it in the game folder. Close the game first."])), items: [] }; } });
      (data.fwProblems || []).forEach(function (t, i) {
        rows.push({ key: "fwp" + i, title: "Can't start yet", sub: t, pill: pill("Fix", "fail"), hints: [["a", "Fix"]], panel: loaderPanel,
          a: function () { return guarded("Fixing", function () { return go().FixFrameworkLoaders(); }); } });
      });
      if (fw.some(function (f) { return f.installed && f.managed; })) rows.push({ key: "fwup", title: "Update all", sub: "Moves every framework PatchWire installed to its latest release.", hints: [["a", "Update"]],
        a: function () { return guarded("Updating", function () { return go().UpdateFrameworks(); }); } });
      rows.push({ section: "Frameworks" });
      fw.forEach(function (f) {
        const pl = f.installed ? pill(f.version ? "v" + f.version : "Installed", "on") : f.needed ? pill("Needed", "warn") : pill("Not installed", "off");
        rows.push({ key: "fw:" + f.name, title: f.title, sub: f.about, pill: pl, cls: f.installed || f.needed ? "" : "dim", hints: [["a", "Open"]], panel: function () { return fwPanel(f); } });
      });
      if (!fw.length) rows.push({ section: "Frameworks are for the Linux (Proton) game." });
      return rows;
    }
  };

  function loaderPanel() {
    return { body: [h("h2", { text: "Let the game load frameworks" })].concat(
      para(data.fwProblems || []),
      [h("div", { class: "why" }, h("b", { text: "Why" }), "Cyber Engine Tweaks and RED4ext load through two Windows files the game folder holds (version.dll and winmm.dll). Proton uses its own copies unless told to use the game's, so the frameworks never start."),
        h("div", { class: "why" }, h("b", { text: "The fix" }), "A tells Proton, in the game's own Proton settings, to load the game's copies first. No Steam launch option is needed, and nothing else changes. Close the game first.")]), items: [] };
  }

  function fwPanel(f) {
    const body = [h("h2", { text: f.title }), h("div", { class: "meta", text: f.installed ? "Installed" + (f.version ? " · v" + f.version : "") + (f.managed ? " by PatchWire" : "") : "Not installed" })];
    body.push.apply(body, para([f.about]));
    if (f.neededBy && f.neededBy.length) body.push(h("div", { class: "why warn" }, h("b", { text: "Needed by" }), f.neededBy.join(", ")));
    const items = [];
    if (!f.installed) items.push({ title: "Install " + f.title, hints: [["a", "Install"]], a: function () { return installFw([f.name], f.title); } });
    if (f.installed && f.managed) items.push({ title: "Remove " + f.title, cls: "danger", hints: [["a", "Remove"]],
      a: async function () {
        if (await confirm("Remove " + f.title + "?", "Mods that need it stop working until it is installed again.", { hold: true, yes: "remove" })) await guarded("Removing", function () { return go().RemoveFramework(f.name); });
      } });
    if (f.installed && !f.managed) body.push(h("p", { class: "hint", text: "Installed by something other than PatchWire, so PatchWire leaves it alone." }));
    return { body: body, items: items };
  }

  async function installFw(names, what) {
    if (!(await confirm("Install " + what + "?", "Downloads from the official GitHub releases and checks each file. Close the game first.", { yes: "Install" }))) return;
    await guarded("Installing " + what, function () { return go().InstallFrameworks(names); });
  }

  // guarded runs a framework action and shows what it did.
  async function guarded(text, fn) {
    const r = await act(text, fn);
    if (r && r.ok !== false && r.output && r.output.length) await info("Done", h("div", { class: "lines", text: r.output.join("\n") }));
  }

  /* --- Help --- */
  const HELP = [
    ["Controls", [CONTROLS_TEXT()]],
    ["Getting started", ["1. Setup: work down the list until every step says Done. The redscript compiler step installs the Linux compiler PatchWire builds with.",
      "2. Mods: every mod starts off. Pick one, press X to turn it on, and A to tune its settings.",
      "3. Press Y to build, then Menu to launch. Building puts your chosen mods into the game.",
      "Skip start screen (Mods, Game launch) skips the 'press any key' screen. Changing it restarts Steam."]],
    ["Finding mods on Nexus", ["The Nexus screen shows the hottest mods of the month, the most popular ever, and new and updated mods (◀ ▶ on Show switches), and Search finds mods by name. Add your Nexus key first: Settings, or the first row there.",
      "Open a mod to see what it is and what it needs. With Nexus Premium, Install (or X on the list) downloads it, checks it, adds any frameworks it needs, and offers to turn it on and build.",
      "Install adds the Nexus mods it needs first, and turns them on with it. If one of them can't be installed, the mod isn't either. Optional ones are left out.",
      "A framework's newest release sometimes doesn't work with a new game version yet. Install checks that the frameworks it adds compile; if one doesn't, it takes it out again, leaves the mod uninstalled and your game as it was, and the mod page says Not ready until a release that works comes out.",
      "Updates: the Nexus screen and the Mods screen show mods with a newer version. Update all, or Update on one mod, keeps your settings and the on/off state.",
      "Uninstall is on a mod's page, in Mods or on the Nexus screen. It deletes the mod and builds again without it."]],
    ["Adding mods yourself", ["Without Premium, download the mod with Manual download into your downloads folder (easiest in Desktop Mode with a browser).",
      "Open Add mods: archives PatchWire can install say Ready. A installs. New mods start off; turn them on in Mods and build.",
      "Some mods need frameworks such as Cyber Engine Tweaks or RED4ext. PatchWire says so, and Frameworks installs them."]],
    ["Frameworks", ["Frameworks are loaders that bigger mods build on. Frameworks installs, updates and removes them from their official releases.",
      "Cyber Engine Tweaks and RED4ext need Proton to load the game's own DLLs. Installing them sets that up; if Frameworks says one can't start, press Fix there."]],
    ["Builds and launching", ["A build compiles the script mods that are on and copies archive mods into the game. Y builds; Menu builds if needed and launches.",
      "If a build fails, the message says why, and the details stay in errors.log: Logs, Activity.",
      "Script mods all compile together, so while one mod fails the game runs without any of them. When a failure names mods, Turn off and build switches those off and builds the rest."]],
    ["Your saves", ["PatchWire backs up your saves before each build (Saves, Back up before each build). Restore puts a backup back; your current saves are backed up first, so it can be undone."]],
    ["When something breaks", ["Doctor runs every check; open one to see what it means.",
      "Find the broken mod (in Doctor) turns mods off in halves until it finds the one causing a crash.",
      "Reset to stock puts the game's own scripts back. Every failure is kept in errors.log, under Logs, Activity."]],
    ["Profiles", ["A profile is a saved set of mods and settings. Save one before experimenting; switching back is one press. Undo to the last working build puts back the mods of your last good build."]]
  ];
  function CONTROLS_TEXT() { return ""; }
  const helpScreen = {
    id: "help", title: "Help", note: "How PatchWire works on a handheld.",
    load: async function () {},
    list: function () {
      return HELP.map(function (pg, i) {
        return { key: "help:" + i, title: pg[0], hints: [["a", "Read"]],
          panel: function () { return { body: [h("h2", { text: pg[0] })].concat(i === 0 ? [h("div", { class: "lines", text: CONTROLS })] : para(pg[1])), items: [] }; } };
      });
    }
  };

  const CONTROLS = [
    "D-pad / left stick   move", "A / Right            open, select", "B / Left             back",
    "X                    mod on or off", "Y                    build", "Menu (Start)         launch the game",
    "LB / RB              screens", "Right stick          scroll", "Steam + X            keyboard"
  ].join("\n");

  const ALL_SCREENS = [modsScreen, nexusScreen, addScreen, profilesScreen, setupScreen, doctorScreen, frameworksScreen, savesScreen, logsScreen, settingsScreen, helpScreen];
  let SCREENS = ALL_SCREENS.filter(function (s) { return !s.linuxOnly; });

  /* ---------- rendering ---------- */

  function focusable(rows) { return rows.map(function (r, i) { return r.section ? -1 : i; }).filter(function (i) { return i >= 0; }); }

  function rowEl(r, sel, cur, onclick) {
    if (r.section) return h("div", { class: "sec", text: r.section });
    const right = [];
    if (r.slider !== undefined) right.push(h("div", { class: "slider" }, h("i", { style: "width:" + Math.round(Math.max(0, Math.min(1, r.slider)) * 100) + "%" })));
    if (r.value) right.push(h("div", { class: "v", text: r.value }));
    if (r.pill) right.push(h("span", { class: "pill " + r.pill.cls, text: r.pill.text }));
    return h("div", { class: "row" + (r.cls ? " " + r.cls : "") + (sel ? " sel" : "") + (cur ? " cur" : ""), onclick: onclick },
      h("div", { class: "tx" }, h("div", { class: "t", text: r.title }), r.sub ? h("div", { class: "s", text: r.sub }) : null), right);
  }

  function hintEl(k) {
    if (k[0] === "dp") return h("span", { class: "h" }, h("i", { class: "g dp", text: k[1] }), h("span", { text: k[2] }));
    return h("span", { class: "h" }, h("i", { class: "g " + k[0], text: k[0].toUpperCase() }), h("span", { text: k[1] }));
  }

  function clampFocus() {
    const f = focusable(ui.rows);
    if (!f.length) { ui.li = -1; return; }
    if (f.indexOf(ui.li) < 0) ui.li = f.find(function (i) { return i >= ui.li; }) !== undefined ? f.find(function (i) { return i >= ui.li; }) : f[f.length - 1];
  }

  function render() {
    const scr = SCREENS[ui.screen];
    // tabs
    const tabs = $("tabs"); tabs.textContent = "";
    SCREENS.forEach(function (s, i) {
      const n = s.badge ? s.badge() : 0;
      tabs.appendChild(h("span", { class: "tab" + (i === ui.screen ? " on" : ""), onclick: function () { switchTo(i); } }, s.title, n ? h("span", { class: "n", text: String(n) }) : null));
    });
    // list
    try { ui.rows = scr.list(); } catch (e) { ui.rows = [{ section: "Could not show this screen: " + msgOf(e) }]; }
    clampFocus();
    const list = $("list"); list.textContent = "";
    list.appendChild(h("div", { class: "head" }, h("h1", { text: scr.title }), h("span", { text: scr.note })));
    ui.rows.forEach(function (r, i) {
      list.appendChild(rowEl(r, ui.pane === "list" && i === ui.li, ui.pane !== "list" && i === ui.li, function () {
        if (r.section) return;
        if (ui.li === i && ui.pane === "list") press("a"); else { ui.li = i; ui.pane = "list"; render(); }
      }));
    });
    // panel
    const row = ui.rows[ui.li];
    const side = $("side"); side.textContent = "";
    ui.items = [];
    if (row && row.panel) {
      let p;
      try { p = row.panel(); } catch (e) { p = { body: [h("p", { text: msgOf(e) })], items: [] }; }
      ui.items = p.items || [];
      if (ui.pi >= ui.items.length) ui.pi = Math.max(0, ui.items.length - 1);
      const box = h("div", { class: "panel" + (ui.pane !== "list" ? " in" : "") }, p.body);
      if (ui.items.length) {
        const wrap = h("div", { class: "items" });
        ui.items.forEach(function (it, i) {
          wrap.appendChild(rowEl(it, ui.pane === "panel" && i === ui.pi, false, function () {
            if (ui.pane === "panel" && ui.pi === i) press("a"); else { ui.pane = "panel"; ui.pi = i; render(); }
          }));
        });
        box.appendChild(wrap);
      }
      side.appendChild(box);
    }
    if (ui.pane === "panel" && !ui.items.length) ui.pane = "read";
    // keep the focus in view
    const sel = (ui.pane === "panel" ? side : list).querySelector(".row.sel");
    if (sel) sel.scrollIntoView({ block: "nearest" });
    if (ui.pane === "list") side.scrollTop = 0;
    // hints
    const hints = $("hints"); hints.textContent = "";
    const focused = ui.pane === "panel" ? ui.items[ui.pi] : ui.pane === "list" ? row : null;
    let hs = focused && focused.hints ? focused.hints.slice() : [];
    if (ui.pane === "list" && row && row.panel && !row.a && !hs.some(function (x) { return x[0] === "a"; })) hs.unshift(["a", "Open"]);
    if (ui.pane === "read") hs = [["dp", "▲ ▼", "Scroll"]];
    if (ui.pane !== "list") hs.push(["b", "Back"]);
    if (!hs.some(function (x) { return x[0] === "y"; })) hs.push(["y", "Build"]);
    hs.push(["start", "Launch"]);
    hs.forEach(function (k) { hints.appendChild(k[0] === "start" ? h("span", { class: "h" }, h("i", { class: "g", text: "☰" }), h("span", { text: "Launch" })) : hintEl(k)); });
    renderChips();
  }

  function renderChips() {
    const c = $("chips"); c.textContent = "";
    const s = ui.status;
    if (!s) return;
    const bs = { ok: ["Built", "ok"], pending: ["Build pending", "warn"], failed: ["Build failed", "bad"], never: ["Not built", "warn"] }[s.buildState] || [s.buildState, ""];
    c.append(h("span", {}, "Game ", h("b", { text: s.game || "?" })), h("span", {}, "Mods ", h("b", { text: s.modsOn + "/" + s.modsTotal })), h("span", { class: bs[1], text: bs[0] }));
  }

  /* ---------- data ---------- */

  async function refreshStatus() {
    try { ui.status = await go().Status(); } catch (e) { /* shown elsewhere */ }
    renderChips();
  }

  async function refresh() {
    const scr = SCREENS[ui.screen];
    try { await scr.load(); } catch (e) { toast(msgOf(e), true); }
    await refreshStatus();
    render();
  }

  async function switchTo(i) {
    ui.screen = (i + SCREENS.length) % SCREENS.length;
    ui.pane = "list"; ui.li = 0; ui.pi = 0;
    render();
    await refresh();
  }

  /* ---------- input ---------- */

  function moveList(d) {
    const f = focusable(ui.rows);
    if (!f.length) return;
    let k = f.indexOf(ui.li);
    k = Math.max(0, Math.min(f.length - 1, k + d));
    if (f[k] !== ui.li) { ui.li = f[k]; ui.pi = 0; render(); }
  }

  function enterPanel() {
    const row = ui.rows[ui.li];
    if (!row || !row.panel) return false;
    ui.pane = ui.items.length ? "panel" : "read";
    ui.pi = 0;
    render();
    return true;
  }

  function scrollSide(px) { $("side").scrollTop += px; }

  // press handles one button press; held directions repeat through it.
  function press(b) {
    if (ui.busy) return;
    const row = ui.rows[ui.li];
    const item = ui.pane === "panel" ? ui.items[ui.pi] : null;
    switch (b) {
      case "up": case "down": {
        const d = b === "down" ? 1 : -1;
        if (ui.pane === "list") moveList(d);
        else if (ui.pane === "read") scrollSide(d * 90);
        else { const n = Math.max(0, Math.min(ui.items.length - 1, ui.pi + d)); if (n !== ui.pi) { ui.pi = n; render(); } else if (d > 0) scrollSide(90); }
        return;
      }
      case "right":
        if (item && item.adjust) { item.adjust(1); return; }
        if (ui.pane === "list" && row && row.adjust) { row.adjust(1); return; }
        if (ui.pane === "list") enterPanel();
        return;
      case "left":
        if (item && item.adjust) { item.adjust(-1); return; }
        if (ui.pane === "list" && row && row.adjust) { row.adjust(-1); return; }
        if (ui.pane !== "list") { ui.pane = "list"; render(); }
        return;
      case "a":
        if (ui.pane === "list") { if (row && row.a) row.a(); else enterPanel(); } else if (item && item.a) item.a();
        return;
      case "b":
        if (ui.pane !== "list") { ui.pane = "list"; render(); }
        return;
      case "x": {
        const t = item && item.x ? item : row;
        if (t && t.x) t.x();
        return;
      }
      case "y":
        if (item && item.y) item.y(); else if (ui.pane === "list" && row && row.y) row.y(); else build();
        return;
      case "start": launch(); return;
      case "lb": switchTo(ui.screen - 1); return;
      case "rb": switchTo(ui.screen + 1); return;
      case "view": refresh(); return;
    }
  }

  // Button state from every source goes through here: presses act at once,
  // directions and bumpers repeat while held.
  const REPEAT = { up: 1, down: 1, left: 1, right: 1, lb: 1, rb: 1 };
  const timers = {};
  let scrollV = 0, scrollTimer = 0;
  function btn(b, down) {
    if (b === "scroll") {
      scrollV = down;
      if (scrollV && !scrollTimer) scrollTimer = setInterval(function () {
        if (!scrollV) { clearInterval(scrollTimer); scrollTimer = 0; return; }
        if (ui.modal) ui.modal.onBtn("scroll", scrollV); else scrollSide(scrollV * 24);
      }, 16);
      return;
    }
    if (timers[b]) { clearTimeout(timers[b]); delete timers[b]; }
    if (ui.modal) { ui.modal.onBtn(b, down); return; }
    if (!down) return;
    press(b);
    if (REPEAT[b]) {
      const again = function () { if (!ui.modal) press(b); timers[b] = setTimeout(again, 110); };
      timers[b] = setTimeout(again, 380);
    }
  }

  // The app's controller reader (internal/gamepad).
  if (window.runtime && window.runtime.EventsOn) {
    window.runtime.EventsOn("pad", function (e) { if (e && e.b) btn(e.b, e.b === "scroll" ? (e.v || 0) : !!e.d); });
    window.runtime.EventsOn("mods:changed", function () { if (SCREENS[ui.screen] === modsScreen) refresh(); });
  }

  // Keyboard, for a desktop or a keyboard cover.
  const KEYS = { ArrowUp: "up", ArrowDown: "down", ArrowLeft: "left", ArrowRight: "right", Enter: "a", " ": "a", Escape: "b", Backspace: "b",
    x: "x", y: "y", PageUp: "lb", PageDown: "rb", l: "start", F5: "view" };
  document.addEventListener("keydown", function (e) {
    if (e.target && e.target.tagName === "INPUT") return;
    const b = KEYS[e.key]; if (!b) return;
    e.preventDefault();
    if (e.repeat) return;
    btn(b, true);
  });
  document.addEventListener("keyup", function (e) { if (e.target && e.target.tagName === "INPUT") return; const b = KEYS[e.key]; if (b) btn(b, false); });

  // The browser Gamepad API: macOS and windows that have the focus.
  const GP = [["a", 0], ["b", 1], ["x", 2], ["y", 3], ["lb", 4], ["rb", 5], ["view", 8], ["start", 9], ["up", 12], ["down", 13], ["left", 14], ["right", 15]];
  const gpState = {};
  function poll() {
    const pads = navigator.getGamepads ? navigator.getGamepads() : [];
    let gp = null;
    for (let i = 0; i < pads.length; i++) if (pads[i] && pads[i].connected) { gp = pads[i]; break; }
    if (gp) {
      const ax = gp.axes[0] || 0, ay = gp.axes[1] || 0;
      GP.forEach(function (m) {
        let d = !!(gp.buttons[m[1]] && (gp.buttons[m[1]].pressed || gp.buttons[m[1]].value > 0.5));
        if (m[0] === "up") d = d || ay < -0.5; if (m[0] === "down") d = d || ay > 0.5;
        if (m[0] === "left") d = d || ax < -0.5; if (m[0] === "right") d = d || ax > 0.5;
        if (d !== !!gpState[m[0]]) { gpState[m[0]] = d; btn(m[0], d); }
      });
      const ry = Math.abs(gp.axes[3] || 0) > 0.2 ? gp.axes[3] : 0;
      if ((ry !== 0) !== (gpState.scroll !== 0 && gpState.scroll !== undefined)) { gpState.scroll = ry; btn("scroll", ry); }
    }
    requestAnimationFrame(poll);
  }
  requestAnimationFrame(poll);

  /* ---------- start ---------- */

  window.addEventListener("error", function (e) { toast(e.message || "Something went wrong.", true); });
  window.addEventListener("unhandledrejection", function (e) { toast(msgOf(e.reason), true); });

  render();
  refresh();
  // Frameworks only on Linux; badges for the other screens.
  go().Platform().then(function (pl) {
    if (pl && pl.linux) {
      SCREENS = ALL_SCREENS;
      ui.screen = SCREENS.indexOf(modsScreen);
      frameworksScreen.load().then(render).catch(function () {});
    }
    render();
  }).catch(function () {});
  Promise.all([setupScreen.load().catch(function () {}), doctorScreen.load().catch(function () {})]).then(render);

  window.PW_CONSOLE = { press: press, btn: btn }; // for tests
})();
