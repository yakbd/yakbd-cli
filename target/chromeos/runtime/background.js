// yakbd ChromeOS input-method runtime: a Manifest V3 service worker for chrome.input.ime. The same file serves
// every layout; the layout is the data in layout.js (kbl-spec targets/chromeos.md). It decides by the event's
// code and modifier flags, never by its key (except Num Lock on number-pad keys). MIT-0.
'use strict';

importScripts('layout.js');
const L = self.YAKBD_LAYOUT;
const ime = chrome.input.ime;

const SHIFT = 1, CAPS = 2, CTRLL = 4, CTRLR = 8, ALTL = 16, ALTR = 32;
const CTRLALT = CTRLL | CTRLR | ALTL | ALTR;
const MODIFIER_CODES = new Set(['ShiftLeft', 'ShiftRight', 'ControlLeft', 'ControlRight', 'AltLeft', 'AltRight']);

const owned = new Set(L.owned);
const numLock = new Set(L.numLock);
const backspaceCodes = new Set(L.backspaceCodes);
const customsByCode = new Map();
for (const c of L.customs) {
  for (const code of c.codes) {
    if (!customsByCode.has(code)) customsByCode.set(code, []);
    customsByCode.get(code).push(c);
  }
}

// The window of the context (targets/chromeos.md §4): the beginnings of rules that may still match.
const prefixes = new Set();
let longest = 0;
for (const group of L.simple) for (const t of group) for (const r of t) {
  for (let k = 1; k < r.f.length; k++) prefixes.add(r.f.slice(0, k));
  longest = Math.max(longest, r.f.length - 1);
}
for (const group of L.backspace) for (const t of group) for (const r of t) {
  for (let k = 1; k <= r.f.length; k++) prefixes.add(r.f.slice(0, k));
  longest = Math.max(longest, r.f.length);
}

// State survives a restart of the service worker (chrome.storage.session): the field's context id, the pending
// dead key, the context (the composition's text), whether a composition is shown, held keys, custom locks and
// the keys handled on their way down.
const fresh = () => ({ ctx: null, dead: null, text: '', comp: false, held: {}, locks: {}, down: {} });
let S = fresh();
const ready = chrome.storage.session.get('yakbd').then((r) => { S = Object.assign(fresh(), (r && r.yakbd) || {}); },
  () => {});
const save = () => chrome.storage.session.set({ yakbd: S }).catch(() => {});
let queue = Promise.resolve();
const later = (fn) => { queue = queue.then(() => ready).then(fn).catch((e) => console.error(e)); return queue; };

const call = (fn, args) => {
  try {
    const p = fn.call(ime, args);
    if (p && p.catch) p.catch(() => {});
  } catch (e) {
    console.error(e);
  }
};

function show() {
  if (S.ctx === null) return;
  let c = S.text;
  if (S.dead !== null) {
    const dk = L.deadKeys[S.dead];
    c += dk.show !== undefined ? dk.show : dk.s;
  }
  if (c !== '') {
    call(ime.setComposition, { contextID: S.ctx, text: c, cursor: c.length });
    S.comp = true;
  } else if (S.comp) {
    call(ime.clearComposition, { contextID: S.ctx });
    S.comp = false;
  }
}

function commit(text) {
  if (text === '' || S.ctx === null) return;
  if (S.comp) {
    call(ime.clearComposition, { contextID: S.ctx });
    S.comp = false;
  }
  call(ime.commitText, { contextID: S.ctx, text });
}

// windowCommit commits the context up to the longest end that a rule may still need.
function windowCommit() {
  const n = S.text.length;
  let keep = 0;
  for (let k = Math.min(longest, n); k > 0; k--) {
    if (prefixes.has(S.text.slice(n - k))) { keep = k; break; }
  }
  commit(S.text.slice(0, n - keep));
  S.text = S.text.slice(n - keep);
}

// flush commits the whole context: the insertion point may move.
function flush() {
  commit(S.text);
  S.text = '';
  show();
}

function runGroups(groups) {
  let any = false;
  for (const group of groups) {
    for (const t of group) {
      let best = null;
      for (const r of t) {
        if (S.text.endsWith(r.f) && (best === null || r.f.length > best.f.length)) best = r;
      }
      if (best !== null) {
        S.text = S.text.slice(0, S.text.length - best.f.length) + best.t;
        any = true;
        break;
      }
    }
  }
  return any;
}

function emit(text) {
  S.text += text;
  runGroups(L.simple);
  windowCommit();
  show();
  return true;
}

function backspace() {
  if (runGroups(L.backspace)) {
    windowCommit();
    show();
    return true;
  }
  if (S.text !== '') {
    const cps = Array.from(S.text);
    cps.pop();
    S.text = cps.join('');
    show();
    return true;
  }
  return false; // nothing of ours to delete: the system deletes
}

// out is a value reaching the application after the dead-key machine (SPEC §14.2, §14.3).
function out(v) {
  if (v.t !== undefined) return emit(v.t);
  if (v.b) return backspace();
  if (v.p !== undefined) { flush(); return false; }
  return true;
}

const matches = (base, v) => (base.d !== undefined ? v.d === base.d
  : base.t === v.t || (v.b === true && base.t === '\b') || (v.p !== undefined && base.t === v.p));

// input is the dead-key machine of SPEC §14.2.
function input(v) {
  if (S.dead === null) {
    if (v.d !== undefined) { S.dead = v.d; show(); return true; }
    return out(v);
  }
  const dk = L.deadKeys[S.dead];
  const e = dk.e.find((x) => matches(x.b, v));
  if (e !== undefined) {
    if (e.r.d !== undefined) { S.dead = e.r.d; show(); return true; }
    S.dead = null;
    return emit(e.r.t);
  }
  S.dead = null;
  const t = v.d !== undefined ? { t: L.deadKeys[v.d].s } : v;
  switch (dk.nm) {
    case 'emitText': return out(t);
    case 'emitSpacing': return emit(dk.s);
    case 'emitNothing': show(); return true;
    default: emit(dk.s); return out(t);
  }
}

// customHeld reports whether one of the codes is held as a custom component's position: then the flag that the
// system sets for that key is not the built-in modifier.
const customHeld = (...codes) => codes.some((c) => customsByCode.has(c) && S.held[c]);

function mask(kd) {
  const h = S.held;
  let m = 0;
  if (kd.shiftKey && !customHeld('ShiftLeft', 'ShiftRight')) m |= SHIFT;
  if (kd.capsLock) m |= CAPS;
  if (h.ControlLeft && !customsByCode.has('ControlLeft')) m |= CTRLL;
  if (h.ControlRight && !customsByCode.has('ControlRight')) m |= CTRLR;
  if (kd.ctrlKey && !(m & (CTRLL | CTRLR)) && !customHeld('ControlLeft', 'ControlRight')) m |= CTRLL;
  if (h.AltRight && !customsByCode.has('AltRight') || kd.altgrKey && !customHeld('AltRight')) m |= ALTR;
  if (h.AltLeft && !customsByCode.has('AltLeft')) m |= ALTL;
  if (kd.altKey && !(m & (ALTL | ALTR)) && !customHeld('AltLeft', 'AltRight')) m |= ALTL;
  for (const c of L.customs) {
    if (c.kind === 'lock' ? S.locks[c.bit] : c.codes.some((code) => h[code])) m |= c.bit;
  }
  return m;
}

// press handles a key going down: true when the runtime handled it (targets/chromeos.md §3).
function press(code, kd) {
  const m = mask(kd);
  if (L.bidi && backspaceCodes.has(code) && (m & SHIFT)) {
    commit(S.text);
    S.text = '';
    commit(S.held.ShiftRight && !S.held.ShiftLeft ? '‏' : '‎');
    show();
    return true;
  }
  if (!owned.has(code)) { flush(); return false; }
  if (numLock.has(code) && ((m & SHIFT) || Array.from(kd.key || '').length !== 1)) { flush(); return false; }
  const vals = L.keys[code];
  const i = vals === undefined ? undefined : vals[String(m)];
  if (i === undefined) {
    // nothing: with Control or Alt the press is a shortcut for the system; otherwise the key is the layout's and
    // the system must not type its own character
    if (m & CTRLALT) { flush(); return false; }
    return true;
  }
  return input(L.values[i]);
}

function key(kd) {
  const code = kd.code;
  const down = kd.type === 'keydown';
  const cs = customsByCode.get(code);
  if (cs !== undefined) {
    const repeat = down && S.held[code] === true;
    for (const c of cs) {
      if (c.kind === 'lock' && down && !repeat) S.locks[c.bit] = !S.locks[c.bit];
    }
    if (down) S.held[code] = true; else delete S.held[code];
    return true;
  }
  if (MODIFIER_CODES.has(code)) {
    if (down) S.held[code] = true; else delete S.held[code];
    return false;
  }
  if (!down) {
    const handled = S.down[code] === true;
    delete S.down[code];
    return handled;
  }
  if (S.ctx === null) return false;
  const handled = press(code, kd);
  if (handled) S.down[code] = true;
  return handled;
}

const reset = () => { S.dead = null; S.text = ''; S.comp = false; S.held = {}; S.down = {}; };

ime.onFocus.addListener((context) => later(() => { reset(); S.ctx = context.contextID; return save(); }));
ime.onBlur.addListener((contextID) => later(() => { if (S.ctx === contextID) S.ctx = null; reset(); return save(); }));
ime.onReset.addListener(() => later(() => { reset(); return save(); }));
ime.onDeactivated.addListener(() => later(() => { reset(); return save(); }));
ime.onKeyEvent.addListener((engineID, kd, requestId) => {
  const id = requestId !== undefined ? requestId : kd.requestId;
  later(() => {
    let handled = false;
    try {
      handled = key(kd);
    } catch (e) {
      console.error(e);
    }
    return save().finally(() => ime.keyEventHandled(id, handled));
  });
  return undefined;
});
