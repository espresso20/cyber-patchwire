/* PatchWire handheld mode: controller and D-pad navigation for Game Mode on
 * handhelds (ROG Ally, Steam Deck, Legion Go).
 *
 * PW_PAD.start(handheld) runs once at boot. Keyboard arrows and controller
 * input always work; with handheld set the page also takes the console
 * layout (screen tabs on top, a button bar at the bottom) at a 1280x720
 * layout size.
 *
 * Buttons (Xbox layout, as Steam Input presents every pad):
 *   D-pad / left stick  move focus     A      select / press
 *   B                   back           X      turn the mod on or off
 *   Y                   build          Start  launch the game
 *   LB / RB             previous / next screen
 *   right stick         scroll         View   jump to the screen tabs
 */
(function () {
  "use strict";

  const SCREENS = ["mods", "setup", "doctor", "saves", "logs", "settings", "help"];
  const FOCUSABLE = "a[href], button:not([disabled]), input:not([disabled]):not([type=hidden]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex='-1'])";
  const TEXT_TYPES = /^(text|search|url|email|password|number)$/;

  let handheld = false;
  let bar = null;

  /* ---------- helpers ---------- */

  function visible(el) {
    if (!el || el.closest("[hidden]")) return false;
    const r = el.getBoundingClientRect();
    if (r.width < 2 || r.height < 2) return false;
    const st = getComputedStyle(el);
    return st.visibility !== "hidden" && st.display !== "none";
  }

  function screenName() {
    const n = (location.hash || "").replace("#", "").split("/")[0];
    return SCREENS.indexOf(n) >= 0 ? n : "mods";
  }

  // The part of the page that has the controller: an open menu or dialog
  // wins over the screen; otherwise the screen, the strip and the tabs.
  function scope() {
    const menus = Array.prototype.filter.call(
      document.querySelectorAll("[role=menu]:not([hidden]), [role=dialog]:not([hidden]), dialog[open], .pf-menu:not([hidden])"),
      visible);
    if (menus.length) return [menus[menus.length - 1]];
    const out = [];
    const nav = document.querySelector(".nav");
    if (nav) out.push(nav);
    const strip = document.querySelector(".strip-wrap");
    if (strip) out.push(strip);
    const scr = document.getElementById("screen-" + screenName());
    if (scr) out.push(scr);
    return out;
  }

  function candidates() {
    const out = [];
    scope().forEach(function (root) {
      root.querySelectorAll(FOCUSABLE).forEach(function (el) {
        // The mod switches are left out: X turns the mod on or off.
        if (visible(el) && !el.closest(".pad-skip, .mod-sw")) out.push(el);
      });
    });
    return out;
  }

  function isTyping(el) {
    if (!el) return false;
    if (el.isContentEditable || el.tagName === "TEXTAREA") return true;
    return el.tagName === "INPUT" && TEXT_TYPES.test(el.type || "text");
  }

  function focusEl(el) {
    if (!el) return;
    el.focus({ preventScroll: true });
    el.scrollIntoView({ block: "nearest", inline: "nearest" });
    // Moving onto a mod shows it in the details panel, as a console list does.
    if (el.classList.contains("mod-pick") && el.getAttribute("aria-current") !== "true") el.click();
    hints();
  }

  function home() {
    const scr = document.getElementById("screen-" + screenName());
    if (!scr) return;
    const sel = scr.querySelector(".mod-pick[aria-current=true]");
    if (sel && visible(sel)) { focusEl(sel); return; }
    const first = candidates().find(function (el) { return scr.contains(el); });
    focusEl(first);
  }

  /* ---------- spatial navigation ---------- */

  // The next element in a direction: it must lie past the current one on
  // that axis; nearer on the main axis and better lined up wins.
  function move(dir) {
    const cur = document.activeElement;
    if (dir === "right" && cur && cur.classList && cur.classList.contains("mod-pick")) { intoDetail(); return; }
    const list = candidates();
    if (!cur || cur === document.body || list.indexOf(cur) < 0) { home(); return; }
    const a = cur.getBoundingClientRect();
    const ax = a.left + a.width / 2, ay = a.top + a.height / 2;
    let best = null, bestScore = Infinity;
    list.forEach(function (el) {
      if (el === cur) return;
      const b = el.getBoundingClientRect();
      const bx = b.left + b.width / 2, by = b.top + b.height / 2;
      let main, cross, overlap;
      if (dir === "up" || dir === "down") {
        main = dir === "down" ? b.top - a.bottom : a.top - b.bottom;
        if ((dir === "down" ? by - ay : ay - by) <= 1) return;
        overlap = Math.min(a.right, b.right) - Math.max(a.left, b.left);
        cross = overlap > 0 ? 0 : Math.abs(bx - ax);
      } else {
        main = dir === "right" ? b.left - a.right : a.left - b.right;
        if ((dir === "right" ? bx - ax : ax - bx) <= 1) return;
        overlap = Math.min(a.bottom, b.bottom) - Math.max(a.top, b.top);
        cross = overlap > 0 ? 0 : Math.abs(by - ay);
      }
      const score = Math.max(main, 0) + cross * 3;
      if (score < bestScore) { bestScore = score; best = el; }
    });
    if (best) focusEl(best);
    else if (dir === "up" || dir === "down") scrollBy(0, dir === "down" ? 240 : -240);
  }

  /* ---------- actions ---------- */

  function key(name) {
    const t = document.activeElement || document.body;
    t.dispatchEvent(new KeyboardEvent("keydown", { key: name, bubbles: true, cancelable: true }));
  }

  function press() {
    const el = document.activeElement;
    if (!el || el === document.body) { home(); return; }
    if (isTyping(el)) return; // the Steam keyboard (Steam + X) types into it
    if (el.tagName === "SELECT") { step(el, 1); return; }
    if (el.tagName === "INPUT" && (el.type === "checkbox" || el.type === "radio")) { el.click(); return; }
    if (el.tagName === "INPUT" && el.type === "range") return;
    if (el.classList.contains("mod-pick")) { intoDetail(); return; }
    el.click();
    setTimeout(hints, 60);
  }

  // From the mod list into the selected mod's settings.
  function intoDetail() {
    const d = document.getElementById("detail");
    if (!d) return;
    // A setting first; text boxes (note, tags) only when there is nothing else.
    const all = Array.prototype.filter.call(d.querySelectorAll(FOCUSABLE), visible);
    const first = all.find(function (el) { return !isTyping(el) && !el.closest(".mod-notes"); }) || all[0];
    if (first) focusEl(first);
  }

  function back() {
    const el = document.activeElement;
    if (isTyping(el)) { el.blur(); home(); return; }
    const det = document.getElementById("detail");
    if (el && det && det.contains(el) && !document.querySelector("[role=menu]:not([hidden])")) {
      const sel = document.querySelector(".mod-pick[aria-current=true]");
      if (sel) { focusEl(sel); return; }
    }
    const before = document.querySelectorAll("[role=menu]:not([hidden]), .pf-menu:not([hidden])").length;
    key("Escape");
    setTimeout(function () {
      if (!document.activeElement || document.activeElement === document.body || !visible(document.activeElement)) home();
      else if (before === 0 && !el.closest(".mod-list") && screenName() === "mods") home();
      hints();
    }, 30);
  }

  // Left and right change a slider or a drop-down in place.
  function step(el, d) {
    if (el.tagName === "SELECT") {
      const n = el.options.length;
      if (!n) return;
      el.selectedIndex = (el.selectedIndex + d + n) % n;
      el.dispatchEvent(new Event("input", { bubbles: true }));
      el.dispatchEvent(new Event("change", { bubbles: true }));
      return;
    }
    if (d > 0) el.stepUp(); else el.stepDown();
    el.dispatchEvent(new Event("input", { bubbles: true }));
    el.dispatchEvent(new Event("change", { bubbles: true }));
  }

  function adjustable(el) {
    return el && (el.tagName === "SELECT" || (el.tagName === "INPUT" && el.type === "range"));
  }

  function toggleMod() {
    if (screenName() !== "mods") return;
    const el = document.activeElement;
    let row = el && el.closest ? el.closest(".mod-row") : null;
    if (!row) row = document.querySelector(".mod-row.sel");
    const sw = row && row.querySelector(".switch");
    if (sw) sw.click();
  }

  function clickId(id) {
    const b = document.getElementById(id);
    if (b && !b.disabled && visible(b)) b.click();
  }

  function screen(d) {
    const i = SCREENS.indexOf(screenName());
    location.hash = "#" + SCREENS[(i + d + SCREENS.length) % SCREENS.length];
    setTimeout(home, 80);
  }

  function tabs() {
    const cur = document.querySelector(".nav a[aria-current=page]");
    focusEl(cur);
  }

  // The right stick scrolls the panel under the focus, or the page.
  function scrollStick(dy) {
    let el = document.activeElement;
    while (el && el !== document.body) {
      const st = getComputedStyle(el);
      if (/(auto|scroll)/.test(st.overflowY) && el.scrollHeight > el.clientHeight + 2) { el.scrollTop += dy; return; }
      el = el.parentElement;
    }
    scrollBy(0, dy);
  }

  /* ---------- keyboard ---------- */

  const ARROWS = { ArrowUp: "up", ArrowDown: "down", ArrowLeft: "left", ArrowRight: "right" };

  document.addEventListener("keydown", function (e) {
    if (e.defaultPrevented || e.metaKey || e.ctrlKey || e.altKey) return;
    const el = document.activeElement;
    const dir = ARROWS[e.key];
    if (dir) {
      if (isTyping(el) && (dir === "left" || dir === "right")) return;
      if (adjustable(el) && (dir === "left" || dir === "right")) return; // native step
      if (el && el.closest && el.closest("[role=menu], [role=tablist], [role=radiogroup], [role=listbox]")) return; // their own arrows
      e.preventDefault();
      move(dir);
      return;
    }
    if (isTyping(el)) {
      if (e.key === "Escape" && handheld) { e.preventDefault(); el.blur(); home(); }
      return;
    }
    if (e.key === "Enter" && el && el.classList.contains("mod-pick") && handheld) { e.preventDefault(); intoDetail(); return; }
    const det = document.getElementById("detail");
    if (e.key === "Escape" && det && el && det.contains(el)) {
      const sel = document.querySelector(".mod-pick[aria-current=true]");
      if (sel) { e.preventDefault(); e.stopPropagation(); focusEl(sel); return; }
    }
    if (e.key === "PageUp") { e.preventDefault(); screen(-1); }
    else if (e.key === "PageDown") { e.preventDefault(); screen(1); }
  }, true);

  /* ---------- controller ---------- */

  const B = { A: 0, B: 1, X: 2, Y: 3, LB: 4, RB: 5, VIEW: 8, START: 9, UP: 12, DOWN: 13, LEFT: 14, RIGHT: 15 };
  const REPEAT_DELAY = 380, REPEAT_RATE = 110, DEAD = 0.5;
  const held = {};

  function pressed(gp, i) { const b = gp.buttons[i]; return !!b && (b.pressed || b.value > 0.5); }

  // Each button fires once when pressed; directions repeat while held.
  function edge(name, down, now, repeat, fn) {
    const h = held[name];
    if (!down) { delete held[name]; return; }
    if (!h) { held[name] = { t: now + REPEAT_DELAY }; fn(); return; }
    if (repeat && now >= h.t) { h.t = now + REPEAT_RATE; fn(); }
  }

  function dirFn(d) {
    return function () {
      const el = document.activeElement;
      if (adjustable(el) && (d === "left" || d === "right")) { step(el, d === "right" ? 1 : -1); return; }
      move(d);
    };
  }

  // Buttons the app reads from Linux input devices (see internal/gamepad):
  // WebKitGTK gives the Gamepad API nothing in gamescope, so on Linux this is
  // the controller.
  // Each press acts at once, and directions and bumpers repeat on a timer:
  // not on animation frames, which WebKit slows for a window it thinks is in
  // the background.
  const ACTIONS = {
    up: dirFn("up"), down: dirFn("down"), left: dirFn("left"), right: dirFn("right"),
    a: press, b: back, x: toggleMod,
    y: function () { clickId("btn-build"); },
    start: function () { clickId("btn-launch"); },
    view: tabs,
    lb: function () { screen(-1); }, rb: function () { screen(1); }
  };
  const REPEATS = { up: 1, down: 1, left: 1, right: 1, lb: 1, rb: 1 };
  const timers = {};
  let scrollTimer = null, nativeScroll = 0;
  let nativeSeen = false;
  function release(b) { if (timers[b]) { clearTimeout(timers[b]); delete timers[b]; } }
  function onNative(e) {
    if (!e || !e.b) return;
    // The app's own controller reader is Linux only: there a controller gets
    // the controller interface, unless the desktop layout was asked for.
    if (!nativeSeen && !/[?&]desktop\b/.test(location.search)) { location.href = "console.html"; return; }
    if (!nativeSeen) { nativeSeen = true; if (!handheld) enableLayout(); }
    if (e.b === "scroll") {
      nativeScroll = e.v || 0;
      if (nativeScroll && !scrollTimer) {
        scrollTimer = setInterval(function () {
          if (!nativeScroll) { clearInterval(scrollTimer); scrollTimer = null; return; }
          scrollStick(nativeScroll * 22);
        }, 16);
      }
      return;
    }
    const fn = ACTIONS[e.b];
    if (!fn) return;
    release(e.b);
    if (!e.d) return;
    fn();
    if (REPEATS[e.b]) {
      const again = function () { fn(); timers[e.b] = setTimeout(again, REPEAT_RATE); };
      timers[e.b] = setTimeout(again, REPEAT_DELAY);
    }
  }
  if (window.runtime && window.runtime.EventsOn) window.runtime.EventsOn("pad", onNative);

  function poll(now) {
    const pads = navigator.getGamepads ? navigator.getGamepads() : [];
    let gp = null;
    for (let i = 0; i < pads.length; i++) if (pads[i] && pads[i].connected) { gp = pads[i]; break; }
    if (gp && !document.hasFocus()) gp = null; // the browser pad only counts for the window in front
    if (gp && !handheld) enableLayout(); // a pad in use: switch to the console layout
    const p = function (i) { return !!gp && pressed(gp, i); };
    const ax = gp ? gp.axes[0] || 0 : 0, ay = gp ? gp.axes[1] || 0 : 0;
    edge("up", p(B.UP) || ay < -DEAD, now, true, dirFn("up"));
    edge("down", p(B.DOWN) || ay > DEAD, now, true, dirFn("down"));
    edge("left", p(B.LEFT) || ax < -DEAD, now, true, dirFn("left"));
    edge("right", p(B.RIGHT) || ax > DEAD, now, true, dirFn("right"));
    edge("a", p(B.A), now, false, press);
    edge("b", p(B.B), now, false, back);
    edge("x", p(B.X), now, false, toggleMod);
    edge("y", p(B.Y), now, false, function () { clickId("btn-build"); });
    edge("start", p(B.START), now, false, function () { clickId("btn-launch"); });
    edge("view", p(B.VIEW), now, false, tabs);
    edge("lb", p(B.LB), now, true, function () { screen(-1); });
    edge("rb", p(B.RB), now, true, function () { screen(1); });
    const ry = gp ? gp.axes[3] || 0 : 0;
    if (Math.abs(ry) > 0.2) scrollStick(ry * 22);
    requestAnimationFrame(poll);
  }

  /* ---------- handheld layout ---------- */

  function glyph(btn) { return '<i class="pg pg-' + btn.toLowerCase() + '">' + btn + "</i>"; }

  function hint(btn, label) { return '<span class="ph">' + glyph(btn) + "<span>" + label + "</span></span>"; }

  // The bottom bar names what each button does here.
  function hints() {
    if (!bar) return;
    const el = document.activeElement;
    const parts = [];
    if (isTyping(el)) {
      parts.push(hint("STEAM", "+ X Keyboard"), hint("B", "Done"));
    } else {
      const onMod = el && el.classList && el.classList.contains("mod-pick");
      parts.push(hint("A", adjustable(el) ? "Change" : onMod ? "Settings" : "Select"), hint("B", "Back"));
      if (adjustable(el)) parts.push('<span class="ph"><i class="pg pg-d">&#8596;</i><span>Adjust</span></span>');
      if (screenName() === "mods") parts.push(hint("X", "On / off"));
      parts.push(hint("Y", "Build"), hint("&#9776;", "Launch"));
    }
    bar.querySelector(".pb-l").innerHTML = parts.join("");
  }

  // The page is laid out at 1280 CSS pixels wide (the Steam Deck's size), so
  // a 1080p handheld shows it at 1.5x with sharp text.
  function fit() {
    const z = Math.max(1, Math.min(3, window.innerWidth / 1280));
    document.documentElement.style.setProperty("--pad-zoom", String(z));
  }

  function enableLayout() {
    if (handheld) return;
    handheld = true;
    document.body.classList.add("handheld");
    fit();
    window.addEventListener("resize", fit);
    const nav = document.querySelector(".nav");
    if (nav && !nav.querySelector(".pg-lb")) {
      nav.insertAdjacentHTML("afterbegin", '<span class="pad-bump" aria-hidden="true">' + glyph("LB") + "</span>");
      nav.insertAdjacentHTML("beforeend", '<span class="pad-bump" aria-hidden="true">' + glyph("RB") + "</span>");
    }
    bar = document.createElement("div");
    bar.className = "pad-bar";
    bar.setAttribute("aria-hidden", "true");
    bar.innerHTML = '<div class="pb-l"></div><div class="pb-r">' + hint("LB", "") + hint("RB", "Screens") + "</div>";
    document.body.appendChild(bar);
    document.addEventListener("focusin", hints);
    window.addEventListener("hashchange", function () { setTimeout(hints, 50); });
    hints();
    setTimeout(home, 300);
  }

  window.PW_PAD = {
    start: function (isHandheld) {
      if (isHandheld) enableLayout();
      requestAnimationFrame(poll);
    },
    // For tests: feed an event as the app would.
    _move: move, _press: press, _back: back, _screen: screen, _native: onNative
  };
})();
