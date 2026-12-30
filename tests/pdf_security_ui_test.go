//go:build !android

package tests

import (
	"os/exec"
	"testing"
)

func runPDFSecurityUI(t *testing.T, probe string) {
	t.Helper()
	const harness = `
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
function all(node, match) {
  return node.children.flatMap(n => n instanceof Element ? [...(match(n) ? [n] : []), ...all(n, match)] : []);
}
class Element {
  constructor(tag) { this.tag = tag; this.children = []; this.attrs = {}; this.events = {}; this.value = ''; this.classList = new Set(); this.classList.contains = name => this.classList.has(name); }
  removeEventListener(type, cb) { this.events[type] = (this.events[type] || []).filter(fn => fn !== cb); }
  append(...nodes) { for (const n of nodes) { if (n instanceof Element) n.parent = this; this.children.push(n); } }
  replaceChildren(...nodes) { this.children = []; this.append(...nodes); }
  remove() { this.parent.children = this.parent.children.filter(n => n !== this); }
  setAttribute(k,v) { this.attrs[k] = String(v); if (k === 'open') this.open = true; if (k === 'id') this.id = v; }
  getAttribute(k) { return this.attrs[k] ?? null; }
  hasAttribute(k) { return k in this.attrs; }
  removeAttribute(k) { delete this.attrs[k]; if (k === 'open') this.open = false; }
  addEventListener(type, cb) { (this.events[type] ??= []).push(cb); }
  fire(type, extras = {}) {
    const event = {target: this, preventDefault() { this.defaultPrevented = true; }, stopPropagation() {}, ...extras};
    for (const cb of this.events[type] || []) cb(event);
    return event;
  }
  set textContent(t) { this.children = [t]; }
  get textContent() { return this.children.map(n => n instanceof Element ? n.textContent : n).join(''); }
  focus() { document.activeElement = this; }
  querySelectorAll(selector) {
    if (selector === 'dialog[open]') return all(this, n => n.tag === 'dialog' && n.open);
    if (selector.startsWith('[')) return all(this, n => n.hasAttribute(selector.slice(1, -1)));
    return [];
  }
  querySelector(selector) { return this.querySelectorAll(selector)[0]; }
}
const document = new Element('document');
const root = new Element('main'), toast = new Element('div');
document.body = new Element('body'); document.append(document.body); document.body.append(root, toast);
document.createElement = tag => new Element(tag); // Exercise the iOS 15.0–15.3 path.
document.createTextNode = text => text;
document.getElementById = id => id === 'app' ? root : toast;
const calls = [];
const window = {FFW_CONFIG: {logo: '', icons: {}}, addEventListener() {}, scrollTo() {}, ffwNative(_, payload) {
  const {id, method, params} = JSON.parse(payload);
  calls.push({method, params});
  return Promise.resolve().then(() => handler(method, params)).then(result => ({id, result}));
}};
const context = vm.createContext({window, document, Node: Element, HTMLElement: Element, customElements: {define() {}}, setTimeout: () => 0, clearTimeout() {}, console});
const script = fs.readFileSync('frontend/app.js', 'utf8');
const run = code => vm.runInContext(code, context);
const tick = () => new Promise(resolve => setImmediate(resolve));
const open = () => document.querySelectorAll('dialog[open]').at(-1);
const withText = (node, tag, text) => all(node, n => n.tag === tag && n.textContent === text)[0];
const initial = (name = '', needsName = true, advancedInformation = false) => ({settings:{ersteller:name,advancedInformation}, defaults:{}, needsName,
  pdfSecurity:{encryption:{state:'missing'}, signing:{state:'missing'}}});
let handler;
run(fs.readFileSync('frontend/widgets.js', 'utf8'));
`
	if output, err := exec.Command("node", "-e", harness+probe).CombinedOutput(); err != nil {
		t.Fatalf("PDF security frontend probe failed: %v\n%s", err, output)
	}
}

func TestPDFSecurityUISettingsKeepProtectionIndependent(t *testing.T) {
	runPDFSecurityUI(t, `
let persisted = {encryption:{state:'missing'}, signing:{state:'invalid'}};
handler = (method, params) => {
  if (method === 'init') return initial('Ada Muster', false, true);
  if (method === 'reports') return [];
  if (method === 'settings.save') {
    persisted = {encryption:{state:params.settings.pdfEncryptionEnabled ? 'missing' : 'disabled'},
      signing:{state:params.settings.pdfSigningEnabled ? 'invalid' : 'disabled'}};
    return persisted.encryption; // Legacy settings.save response.
  }
  if (method === 'pdfSecurity.status') return persisted;
  throw Error(method);
};
(async () => {
  run(script); await tick(); run('showSettings()');
  const security = all(root, n => n.tag === 'details' && n.children[0].textContent === 'PDF-Sicherheit')[0];
  assert.ok(security, 'expected a common PDF security section');
  const subsections = all(security, n => n.tag === 'details');
  assert.deepEqual(subsections.map(n => n.children[0].textContent), ['PDF-Verschlüsselung', 'PDF-Signatur']);
  const [encrypt, sign] = all(security, n => n.getAttribute('type') === 'checkbox');
  assert.equal(encrypt.checked, true); assert.equal(sign.checked, true);
  encrypt.checked = false; encrypt.fire('change'); await run('flush()');
  assert.equal(calls.at(-1).method, 'pdfSecurity.status');
  assert.deepEqual([calls.at(-2).params.settings.pdfEncryptionEnabled,calls.at(-2).params.settings.pdfSigningEnabled], [false,true]);
  sign.checked = false; sign.fire('change'); await run('flush()');
  assert.deepEqual([calls.at(-2).params.settings.pdfEncryptionEnabled,calls.at(-2).params.settings.pdfSigningEnabled], [false,false]);
  encrypt.checked = true; encrypt.fire('change'); await run('flush()');
  assert.deepEqual([calls.at(-2).params.settings.pdfEncryptionEnabled,calls.at(-2).params.settings.pdfSigningEnabled], [true,false]);
  assert.equal(root.querySelector('[data-pdf-encryption]').getAttribute('data-security-state'), 'missing');
  const signing = root.querySelector('[data-pdf-signing]');
  assert.equal(signing.getAttribute('data-security-state'), 'disabled');
  signing.fire('click'); assert.match(open().textContent, /Ausgeschaltet/);
  window.FFWBack(); assert.equal(open(), undefined);
})().catch(err => { console.error(err); process.exitCode = 1 });`)
}

func TestPDFSecurityUIIdentityActionsClearPasswords(t *testing.T) {
	runPDFSecurityUI(t, `
handler = method => {
  if (method === 'init') return initial('Ada Muster', false, true);
  if (method === 'reports') return [];
  if (method === 'identity.import') return {encryption:{state:'missing'}, signing:{state:'valid',name:'Importierte Identität'}};
  if (method === 'identity.backup' || method === 'identity.sharePublic') return {};
  throw Error(method);
};
(async () => {
  run(script); await tick();
  run('identityPasswordDialog(true, "data:application/x-pkcs12;base64,dGVzdA==")');
  let dialog = open(), form = all(dialog, n => n.tag === 'form')[0];
  let [password] = all(form, n => n.getAttribute('type') === 'password');
  assert.ok(withText(form, 'button', 'Identität ersetzen'), 'submit explicitly confirms replacement');
  password.value = 'fixture'; form.fire('submit'); assert.equal(password.value, '');
  await tick();
  assert.deepEqual(calls.at(-1), {method:'identity.import',params:{data:'data:application/x-pkcs12;base64,dGVzdA==',password:'fixture'}});
  assert.equal(root.querySelector('[data-pdf-signing]').getAttribute('data-security-state'), 'valid');
  run('showSettings()');
  withText(root, 'button', 'Signaturidentität sichern (.p12)').fire('click'); await tick();
  dialog = open(); form = all(dialog, n => n.tag === 'form')[0];
  const inputs = all(form, n => n.getAttribute('type') === 'password');
  assert.equal(inputs.length, 2);
  form.fire('submit'); await tick(); assert.equal(calls.at(-1).method, 'identity.import');
  inputs[0].value = 'fixture'; inputs[1].value = 'mismatch';
  form.fire('submit'); assert.ok(inputs.every(n => n.value === '')); await tick();
  assert.equal(calls.at(-1).method, 'identity.import');
  inputs.forEach(n => n.value = 'fixture'); form.fire('submit');
  assert.ok(inputs.every(n => n.value === ''));
  await tick(); assert.deepEqual(calls.at(-1),{method:'identity.backup',params:{password:'fixture'}});
  withText(root, 'button', 'Öffentliches Signaturzertifikat teilen').fire('click');
  await tick(); assert.deepEqual(calls.at(-1),{method:'identity.sharePublic',params:{}});
})().catch(err => { console.error(err); process.exitCode = 1 });`)
}

func TestPDFSecurityUIOnlyAcceptsWarningsDisplayedForEachShareAttempt(t *testing.T) {
	runPDFSecurityUI(t, `
const warnings = [{code:'encryption.missing',message:'Der Bericht wird unverschlüsselt geteilt.'}];
let attempt = 0;
handler = (method, params) => {
  if (method === 'init') return initial('Ada Muster', false);
  if (method === 'reports') return [];
  if (method === 'pdfSecurity.status') return new Promise(() => {}); // Never block a warning or retry on readback.
  if (method !== 'export') throw Error(method);
  if (params.action !== 'share') return {};
  if (++attempt === 3) return {confirmation:'changed',encrypted:false,signed:false};
  if (attempt === 4) return {shared:true,encrypted:false,signed:false};
  return {confirmation:'proposal-' + attempt,warnings,encrypted:false,signed:true};
};
(async () => {
  run(script); await tick();
  assert.equal(run('settings.advancedInformation'), false, 'share warnings remain active with advanced information off');
  await run('exportPDF({id:"report"}, "print")');
  assert.deepEqual(calls.at(-1), {method:'export',params:{id:'report',action:'print'}});
  const start = () => run('exportPDF({id:"report"}, "share")');
  const share = () => calls.filter(c => c.method === 'export' && c.params.action === 'share').map(c => c.params);
  const first = start(); await tick();
  let dialog = open(); assert.ok(dialog, 'warnings must interrupt sharing');
  warnings.forEach(w => assert.ok(dialog.textContent.includes(w.message)));
  assert.match(dialog.textContent, /Verschlüsselung: Nein/);
  assert.match(dialog.textContent, /Digitale Signatur: Ja/);
  assert.equal(document.activeElement.textContent, 'Abbrechen');
  assert.equal(dialog.fire('keydown', {key:'Enter'}).defaultPrevented, true);
  withText(dialog, 'button', 'Abbrechen').fire('click'); await first;
  assert.deepEqual(share(), [{id:'report',action:'share'}]);
  const second = start(); await tick();
  withText(open(), 'button', 'Trotzdem teilen').fire('click'); await tick();
  dialog = open(); assert.ok(dialog, 'a revised proposal without warnings must ask again');
  assert.match(dialog.textContent, /Verschlüsselung: Nein/);
  assert.match(dialog.textContent, /Digitale Signatur: Nein/);
  assert.ok(!dialog.textContent.includes(warnings[0].message));
  withText(dialog, 'button', 'Trotzdem teilen').fire('click'); await second;
  assert.deepEqual(share().map(p => p.confirmation), [undefined,undefined,'proposal-2','changed']);
  assert.equal(open(), undefined);
})().catch(err => { console.error(err); process.exitCode = 1 });`)
}

func TestPDFSecurityUIKeepsFallbackBackgroundBlockedAcrossOverlappingDialogs(t *testing.T) {
	runPDFSecurityUI(t, `
handler = method => method === 'init' ? initial('Ada Muster', false) : [];
(async () => {
  run(script); await tick();
  run('showSecurityDetails("signing")');
  const older = open();
  const warning = run('pdfSecurityWarning({encrypted:true,signed:false,warnings:[{code:"signing.invalid",message:"Ohne Signatur teilen."}]})');
  assert.notEqual(open(), older);
  withText(older, 'button', 'Schließen').fire('click');
  assert.equal(root.hasAttribute('inert'), true, 'the remaining warning still blocks the background');
  window.FFWBack(); await warning;
  assert.equal(root.hasAttribute('inert'), false);
  assert.equal(root.hasAttribute('aria-hidden'), false);
})().catch(err => { console.error(err); process.exitCode = 1 });`)
}

func TestPDFSecurityUIRequiresNameBeforeHome(t *testing.T) {
	runPDFSecurityUI(t, `
handler = method => {
  if (method === 'init') return initial();
  if (method === 'identity.setup') return initial('Ada Muster', false);
  if (method === 'reports') return [];
  throw Error(method);
};
(async () => {
  run(script);
  await tick();
  const dialog = open(); assert.ok(dialog, 'init must present the required name modal');
  assert.deepEqual(calls.map(c => c.method), ['init']);
  assert.equal(window.FFWBack(), true); assert.equal(open(), dialog, 'System Back must not dismiss');
  assert.equal(dialog.fire('keydown', {key:'Escape'}).defaultPrevented, true);
  assert.equal(open(), dialog, 'Escape must not dismiss');
  const form = all(dialog, n => n.tag === 'form')[0];
  const input = all(form, n => n.tag === 'input')[0];
  assert.ok(input.hasAttribute('required'));
  input.value = '   '; form.fire('submit'); await tick();
  assert.equal(calls.length, 1, 'blank name must not submit');
  input.value = '  Ada Muster  '; input.fire('input'); form.fire('submit'); form.fire('submit');
  await tick();
  assert.deepEqual(calls.slice(1), [{method:'identity.setup',params:{name:'Ada Muster'}},{method:'reports',params:{}}]);
  assert.equal(open(), undefined);
  assert.match(root.textContent, /Ersteller: Ada Muster/);
  assert.doesNotMatch(root.textContent, /PDF-Signatur/, 'home status notice is hidden by default and does not block home');
})().catch(err => { console.error(err); process.exitCode = 1 });`)
}
