// chromeos-check: drives a ChromeOS input-method extension written by `yakbd compile -target chromeos` through a
// fake of chrome.input.ime and chrome.storage.session, and checks what a text field would show (committed text
// and composition) against cases.tsv. Usage: node fake.mjs GENDIR, where every GENDIR/<case>/ holds one extension
// folder (with manifest.json) and cases.tsv. Prints one line per mode, layout and case. MIT-0.
import fs from 'node:fs';
import path from 'node:path';
import vm from 'node:vm';

const MODES = ['altgr', 'alt', 'restart'];
const MODIFIERS = new Set(['ShiftLeft', 'ShiftRight', 'ControlLeft', 'ControlRight', 'AltLeft', 'AltRight']);
const CONTEXT = 7;

const event = () => {
  const listeners = [];
  return { addListener: (f) => listeners.push(f), listeners };
};

// startWorker loads background.js (and what it imports) into a fresh realm, as Chrome starts a service worker.
function startWorker(dir, env) {
  const check = (where, id) => {
    if (id !== CONTEXT) env.errors.push(`${where} with contextID ${id}`);
  };
  const ime = {
    onActivate: event(), onDeactivated: event(), onFocus: event(), onBlur: event(), onReset: event(),
    onKeyEvent: event(), onSurroundingTextChanged: event(), onInputContextUpdate: event(),
    commitText: (a) => { check('commitText', a.contextID); env.field.text += a.text; return Promise.resolve(true); },
    setComposition: (a) => {
      check('setComposition', a.contextID);
      if (a.cursor !== a.text.length) env.errors.push(`setComposition cursor ${a.cursor} of ${a.text.length}`);
      env.field.comp = a.text;
      return Promise.resolve(true);
    },
    clearComposition: (a) => { check('clearComposition', a.contextID); env.field.comp = ''; return Promise.resolve(true); },
    keyEventHandled: (id, handled) => {
      const done = env.pending.get(id);
      if (done === undefined) env.errors.push(`keyEventHandled for unknown request ${id}`);
      else { env.pending.delete(id); done(handled); }
    },
  };
  const storage = {
    session: {
      get: (k) => Promise.resolve({ [k]: env.store[k] === undefined ? undefined : structuredClone(env.store[k]) }),
      set: (o) => { for (const k of Object.keys(o)) env.store[k] = structuredClone(o[k]); return Promise.resolve(); },
    },
  };
  const ctx = { chrome: { input: { ime }, storage }, console };
  ctx.self = ctx;
  ctx.importScripts = (...names) => {
    for (const n of names) vm.runInContext(fs.readFileSync(path.join(dir, n), 'utf8'), ctx, { filename: n });
  };
  vm.createContext(ctx);
  vm.runInContext(fs.readFileSync(path.join(dir, 'background.js'), 'utf8'), ctx, { filename: 'background.js' });
  return ime;
}

const drain = () => new Promise((r) => setImmediate(r));

// send delivers one key event and returns whether the runtime handled it.
async function send(ime, env, kd) {
  const id = String(++env.request);
  let result;
  for (const f of ime.onKeyEvent.listeners) result = f('engine', kd, id);
  if (result === undefined) {
    result = await Promise.race([
      new Promise((r) => env.pending.set(id, r)),
      new Promise((r) => setTimeout(() => r('timeout'), 2000)),
    ]);
  }
  if (result === 'timeout') env.errors.push(`no answer to ${kd.type} ${kd.code}`);
  return result === true;
}

// system is what ChromeOS does with a key the runtime passed through: Backspace deletes, any other key is shown
// as ⟨code⟩ so a case can tell it was passed through.
function system(env, code) {
  if (MODIFIERS.has(code) || code === 'CapsLock') return;
  const f = env.field;
  if (code === 'Backspace') {
    if (f.text.endsWith('⟩')) f.text = f.text.slice(0, f.text.lastIndexOf('⟨'));
    else f.text = Array.from(f.text).slice(0, -1).join('');
  } else {
    f.text += `⟨${code}⟩`;
  }
}

async function runCase(dir, mode, keys) {
  const env = { store: {}, field: { text: '', comp: '' }, pending: new Map(), request: 0, errors: [] };
  let ime = startWorker(dir, env);
  for (const f of ime.onActivate.listeners) f('engine', 'normal');
  for (const f of ime.onFocus.listeners) f({ contextID: CONTEXT, type: 'text' });
  await drain();
  if (mode === 'restart') {
    ime = startWorker(dir, env); // the service worker stopped and starts again for the next event
    await drain();
  }
  const held = new Set();
  let caps = false;
  const kd = (type, code) => ({
    type,
    code,
    key: '§', // a key value no layout types: a runtime that reads key fails
    shiftKey: held.has('ShiftLeft') || held.has('ShiftRight'),
    ctrlKey: held.has('ControlLeft') || held.has('ControlRight'),
    altKey: mode === 'alt' ? held.has('AltLeft') || held.has('AltRight') : held.has('AltLeft'),
    altgrKey: mode === 'alt' ? false : held.has('AltRight'),
    capsLock: caps,
  });
  const down = async (code) => {
    if (code === 'CapsLock') caps = !caps;
    held.add(code);
    if (!(await send(ime, env, kd('keydown', code)))) system(env, code);
  };
  const up = async (code) => {
    held.delete(code);
    await send(ime, env, kd('keyup', code));
  };
  for (const tok of keys.split(' ').filter((t) => t !== '')) {
    if (tok.startsWith('+')) await down(tok.slice(1));
    else if (tok.startsWith('-')) await up(tok.slice(1));
    else { await down(tok); await up(tok); }
  }
  await drain();
  return { got: env.field.text + env.field.comp, errors: env.errors };
}

const show = (s) => JSON.stringify(s);

async function main() {
  const gen = process.argv[2];
  let pass = 0;
  let fail = 0;
  for (const name of fs.readdirSync(gen).sort()) {
    const dir = path.join(gen, name);
    if (!fs.statSync(dir).isDirectory()) continue;
    const ext = fs.readdirSync(dir).map((d) => path.join(dir, d)).find((d) => fs.existsSync(path.join(d, 'manifest.json')));
    const casesFile = path.join(dir, 'cases.tsv');
    if (ext === undefined || !fs.existsSync(casesFile)) {
      console.log(`- ${name} - FAIL no extension folder or cases.tsv`);
      fail++;
      continue;
    }
    const cases = fs.readFileSync(casesFile, 'utf8').split('\n').filter((l) => l !== '' && !l.startsWith('#'))
      .map((l) => l.split('\t'));
    for (const mode of MODES) {
      for (const [id, keys, want] of cases) {
        let r;
        try {
          r = await runCase(ext, mode, keys);
        } catch (e) {
          r = { got: '', errors: [String(e)] };
        }
        if (r.got === want && r.errors.length === 0) {
          console.log(`${mode} ${name} ${id} PASS`);
          pass++;
        } else {
          const why = r.errors.length ? ` (${r.errors.join('; ')})` : '';
          console.log(`${mode} ${name} ${id} FAIL want ${show(want)} got ${show(r.got)}${why}`);
          fail++;
        }
      }
    }
  }
  console.log(`total PASS=${pass} FAIL=${fail}`);
}

main();
