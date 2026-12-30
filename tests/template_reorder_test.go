package tests

import (
	"encoding/json"
	"math"
	"os/exec"
	"slices"
	"testing"

	"ffw-einsatzbericht/internal/reporttemplate"
	"ffw-einsatzbericht/internal/webapp"
)

func TestTemplateMoveThroughBridgePersistsOnlyMovedRow(t *testing.T) {
	dir := t.TempDir()
	open := func() *webapp.App {
		t.Helper()
		app, err := webapp.New(dir, resources)
		if err != nil {
			t.Fatal(err)
		}
		return app
	}
	call := func(app *webapp.App, method string, params any, result any) {
		t.Helper()
		raw, err := json.Marshal(map[string]any{"id": 1, "method": method, "params": params})
		if err != nil {
			t.Fatal(err)
		}
		var reply struct {
			Error  string
			Result json.RawMessage
		}
		if err := json.Unmarshal([]byte(app.Handle(string(raw))), &reply); err != nil {
			t.Fatal(err)
		}
		if reply.Error != "" {
			t.Fatalf("%s: %s", method, reply.Error)
		}
		if result != nil {
			if err := json.Unmarshal(reply.Result, result); err != nil {
				t.Fatal(err)
			}
		}
	}
	type row struct {
		Ref        reporttemplate.Ref
		Active     bool
		Historical bool
	}
	rows := func(app *webapp.App) []row {
		t.Helper()
		var state struct{ Templates []reporttemplate.Template }
		call(app, "init", nil, &state)
		result := make([]row, len(state.Templates))
		for i, template := range state.Templates {
			if template.Order != i {
				t.Fatalf("order for %s: got %d, want %d", template.ID, template.Order, i)
			}
			result[i] = row{template.Ref(), template.Active, template.Historical}
		}
		return result
	}
	app := open()
	before := rows(app)
	if len(before) < 4 || !slices.ContainsFunc(before, func(item row) bool { return item.Historical && !item.Active }) {
		t.Fatal("expected active and historical templates")
	}
	last := len(before) - 1
	for _, tc := range []struct{ from, to, delta int }{
		{0, last, last}, {last, 1, 1 - last}, {1, last, math.MaxInt}, {last, 0, math.MinInt},
	} {
		moved := before[tc.from]
		call(app, "template.move", map[string]any{"template": moved.Ref, "direction": tc.delta}, nil)
		want := slices.Insert(slices.Delete(slices.Clone(before), tc.from, tc.from+1), tc.to, moved)
		if got := rows(app); !slices.Equal(got, want) {
			t.Fatalf("move %d to %d: got %+v, want %+v", tc.from, tc.to, got, want)
		}
		app = open()
		if got := rows(app); !slices.Equal(got, want) {
			t.Fatalf("reopened: got %+v, want %+v", got, want)
		}
		before = want
	}
}

func TestProductionTemplateManagementReorder(t *testing.T) {
	// Exercise actual event handlers and RPC decisions; native input and CSS
	// geometry are checked separately in a browser.
	script := `
const assert = require('node:assert/strict');
const src = require('node:fs').readFileSync('frontend/app.js', 'utf8');
const document = new EventTarget(), window = new EventTarget();
let scrollOffset = 0, boundsReads = 0;
const fire = (target, type, attrs) => target.dispatchEvent(Object.assign(new Event(type), attrs));
class Element extends EventTarget {
  constructor(tag, attrs, children) {
    super(); Object.assign(this, {tag, ...attrs, children: [], classes: new Set(attrs.class?.split(' '))});
    this.classList = {add: n => this.classes.add(n), remove: n => this.classes.delete(n)};
    this.style = {removeProperty: n => delete this.style[n]};
    for (const [k,v] of Object.entries(attrs)) if (k.startsWith('on')) this.addEventListener(k.slice(2), v);
    this.append(...children);
  }
  append(...nodes) { for (const n of nodes) if (n instanceof Element) this.insertBefore(n, null); else this.textContent = n; }
  replaceChildren(...nodes) { for (const n of [...this.children]) n.remove(); this.append(...nodes); }
  insertBefore(n, next) {
    if (document.activeElement?.parent === n) document.activeElement = null;
    n.remove(); this.children.splice(next ? this.children.indexOf(next) : this.children.length, 0, n); n.parent = this;
  }
  remove() { if (this.parent) this.parent.children.splice(this.parent.children.indexOf(this),1); this.parent = null; }
  setAttribute(n,v) { this[n] = v; }
  setPointerCapture(id) { this.capture = id; }
  hasPointerCapture(id) { return this.capture === id; }
  releasePointerCapture() { this.capture = null; }
  focus() { document.activeElement = this; }
  scrollIntoView() {}
  getBoundingClientRect() {
    boundsReads++;
    return { top: 100 - scrollOffset + 70 * this.parent.children.filter(c => !c.classes.has('reorder-dragging')).indexOf(this), left: 10, width: 300, height: 60 };
  }
  click() { if (!this.disabled) fire(this, 'click'); }
}
const el = (tag, attrs = {}, ...children) => new Element(tag, attrs, children.flat(Infinity).filter(n => n != null));
const body = cls => el('div', {class: cls}), header = () => el('header'), help = value => el('p', {}, value);
const button = (text, fn, cls) => el('button', {class: cls, onclick: fn}, text);
const mount = (_, body) => { closeReorderView?.(); closeReorderView = null; view = body; };
const templateRef = ({id, version, digest}) => ({id, version, digest});
const notifyError = e => errors.push(e.message), confirm = () => { document.activeElement = null; return allowDelete; };
const requestAnimationFrame = () => 1, cancelAnimationFrame = () => {};
const flush = () => new Promise(resolve => setImmediate(resolve));
const pointer = (target, type, y) => fire(target, type, {isPrimary:true, pointerId:1, button:0, clientY:y, pointerType:'touch'});
let templateMutation = null, closeReorderView = null, templates = [], view, allowDelete = false, finishMove;
const errors = [], calls = [];
let filePicked, finishImport, finishDelete, current, returnTo, dirty, saveFn;
const orphanTemplate = {id:'orphan', name:'Wiederhergestellte Vorlage', version:'1.0', digest:'original'};
const orphan = {id:'orphan-report', title:'Verwaister Bericht', template:orphanTemplate};
const pickFile = (_, cb) => { filePicked = cb }, asData = file => file;
const toast = () => {}, nav = () => {}, reportStatusLabel = () => 'Entwurf';
let settings = {};
const templateForms = (_, tpl) => [el('form', {}, tpl.name)];
let dialog, onDialogClose;
const openAppDialog = (node, focus, onClose) => { dialog = node; onDialogClose = onClose; focus.focus(); };
const closeAppDialog = node => { assert.equal(node,dialog); dialog = null; onDialogClose(); };
const model = [0,1,2,3].map(i => ({id:String(i), name:'Vorlage '+i, version:'1.0', digest:'v'+i, order:i, core:i<2, active:i===0, historical:i===1}));
let legacyReport;
function rpc(method, args) {
  calls.push([method, args]);
  if (method === 'init') return {templates: model.map(item => ({...item}))};
  if (method === 'template.import') return new Promise(resolve => {
    finishImport = () => {
      const restored = {...orphanTemplate, order:model.length, active:false};
      model.push(restored);
      resolve([{...restored}]);
    };
  });
  if (method === 'get' && args.id === orphan.id) {
    assert(model.some(t => t.digest === orphanTemplate.digest), 'fixture must be restored in the registry');
    return orphan;
  }
  if (method === 'get' && args.id === legacyReport?.id) return legacyReport;
  if (method === 'template.move') return new Promise((resolve,reject) => {
    finishMove = ok => {
      if (!ok) return reject(new Error('Speichern fehlgeschlagen'));
      const from = model.findIndex(t => t.id === args.template.id);
      model.splice(from + args.direction, 0, model.splice(from,1)[0]);
      model.forEach((t,i) => t.order = i);
      resolve();
    };
  });
  if (method === 'template.references') return {references:1};
  if (method === 'template.delete') return new Promise((resolve,reject) => {
    finishDelete = ok => {
      if (!ok) return reject(new Error('Löschen fehlgeschlagen'));
      model.splice(model.findIndex(t => t.id === args.template.id), 1);
      model.forEach((t,i) => t.order = i);
      resolve({references:1});
    };
  });
}
async function probe() {
  await showTemplates();
  const list = () => view.children.find(n => n.classes.has('template-order-list'));
  const order = () => list().children.filter(n => n.classes.has('template-row')).map(n => n.children[2].children[0].textContent);
  const logged = method => calls.filter(c => c[0] === method).map(c => c[1]);
  const initial = order();
  assert.deepEqual(initial,['Vorlage 0','Vorlage 1','Vorlage 2','Vorlage 3']);
  const [first, historical, imported] = list().children;
  const grip = first.children[0], trash = imported.children[3];
  for (const node of [first,historical]) {
    const disabled = node.children[3];
    assert.equal(disabled.tag,'button'); assert.equal(disabled.disabled,true);
    assert.match(disabled['aria-label'],/können nicht gelöscht werden/);
    disabled.click();
  }
  assert.equal(trash.disabled,false);
  assert.equal(logged('template.references').length,0);
  assert.equal(logged('template.delete').length,0);

  pointer(grip,'pointerdown',130); pointer(window,'pointermove',350);
  assert(list().children.at(-1).classes.has('reorder-drop-slot'));
  assert.equal(logged('template.move').length,0);
  pointer(window,'pointercancel',350); pointer(window,'pointerup',350);
  assert.deepEqual(order(), initial);
  assert(!list().children.some(n => n.classes.has('reorder-drop-slot')));
  assert.equal(logged('template.move').length,0);
  fire(grip,'click',{detail:1});
  assert(!dialog,'post-drag pointer click must not open the chooser');

  pointer(grip,'pointerdown',130); pointer(window,'pointermove',180);
  assert(list().children[0].classes.has('reorder-drop-slot'));
  scrollOffset = 170;
  fire(window,'scroll'); // capture observes viewport and descendant scrolls
  assert(list().children.at(-1).classes.has('reorder-drop-slot'), 'scroll moves the marker with a stationary pointer');
  pointer(window,'pointerup',180);
  const readsAfterDrop = boundsReads;
  scrollOffset = 0; fire(window,'scroll');
  assert.equal(boundsReads,readsAfterDrop,'scroll observer ends at drop');
  await flush();
  assert.deepEqual(logged('template.move'),[{template:templateRef(model[0]),direction:3}]);
  assert.deepEqual(order(),[...initial.slice(1),initial[0]]);
  fire(grip,'keydown',{key:'ArrowUp'}); trash.click(); await flush();
  assert.equal(logged('template.move').length,1);
  assert.equal(logged('template.references').length,0);
  finishMove(false); await flush();
  assert.deepEqual(order(),initial);
  assert.deepEqual(errors,['Speichern fehlgeschlagen']);

  grip.focus(); fire(grip,'keydown',{key:'ArrowUp'}); await flush();
  assert.equal(logged('template.move').length,1);
  fire(grip,'keydown',{key:'ArrowDown'}); await flush(); finishMove(true); await flush();
  assert.deepEqual(order(),[initial[1],initial[0],...initial.slice(2)]);
  assert.equal(document.activeElement,grip);

  trash.click(); await flush();
  assert.equal(logged('template.references').length,1);
  assert.equal(logged('template.delete').length,0);
  assert.equal(document.activeElement,trash,'cancel restores focus to trash even on a tap that did not focus it');
  allowDelete = true;
  trash.click(); await flush(); finishDelete(false); await flush();
  assert.equal(document.activeElement,trash,'delete failure restores focus to trash');
  assert.deepEqual(errors,['Speichern fehlgeschlagen','Löschen fehlgeschlagen']);
  const nextGrip = list().children[3].children[0];
  trash.click(); await flush(); finishDelete(true); await flush();
  assert.deepEqual(logged('template.delete'),Array(2).fill({template:{id:'2',version:'1.0',digest:'v2'}}));
  assert(!order().includes(initial[2]));
  assert.equal(document.activeElement,nextGrip,'successful delete focuses the next row');
  assert.equal(logged('template.move').length,2);

  fire(list().children[0].children[0],'keydown',{key:'ArrowDown'}); await flush();
  const other = body('other'); mount(header(), other); finishMove(false); await flush();
  assert.equal(view,other);
  assert.equal(errors.length,2);

  await showTemplates();
  assert(!templates.some(t => t.digest === orphanTemplate.digest));
  view.children.find(n => n.textContent?.includes('.ffwt')).click();
  const importing = filePicked('bundle'); await flush();
  mount(header(), other); finishImport(); await importing;
  assert.equal(view,other,'late import must not remount management');
  await openReport(orphan.id,'list');
  assert(view.classes.has('editor'),'exactly reimported orphan should open without a management refresh');
  assert.equal(view.children.find(n => n.tag === 'form').textContent,orphanTemplate.name);

  await showTemplates();
  const chooserGrip = list().children[0].children[0];
  const tap = () => { pointer(chooserGrip,'pointerdown',130); pointer(window,'pointerup',130); fire(chooserGrip,'click',{detail:1}); };
  tap();
  assert.equal(dialog?.tag,'dialog','a short tap opens reorder options');
  const option = text => dialog.children.flatMap(n => [n,...n.children]).find(n => n.textContent === text);
  assert.equal(option('Nach oben').disabled,true);
  option('Abbrechen').click();
  assert.equal(document.activeElement,chooserGrip);
  fire(chooserGrip,'click',{detail:0}); // native keyboard / assistive-technology activation
  option('Nach unten').click(); await flush(); finishMove(true); await flush();
  assert.equal(dialog,null);
  assert.equal(list().children[1].children[0],chooserGrip);
  assert.equal(document.activeElement,chooserGrip);
  tap(); mount(header(), other);
  assert.equal(dialog,null,'leaving management closes reorder options');

  await showTemplates();
  fire(list().children[0].children[0],'keydown',{key:'ArrowDown'}); await flush();
  mount(header(), other); finishMove(true); await flush();
  assert.equal(view,other);
  assert.deepEqual(templates.map(t => [t.id,t.order]),model.map(t => [t.id,t.order]));
  await showTemplates();
  list().children.at(-1).children[3].click(); await flush();
  mount(header(), other); finishDelete(true); await flush();
  assert.equal(view,other);
  assert.deepEqual(templates.map(t => t.id),model.map(t => t.id));

  const legacy = {id:'legacy', name:'Alte Standardvorlage', version:'1.0.0', digest:'old', core:true, historical:true};
  const custom = {id:'custom', name:'Importierte Vorlage', version:'1.0.0', digest:'custom', core:false};
  model.splice(1,0,legacy); model.push(custom); model.forEach((t,i) => t.order=i);
  await showTemplates();
  assert(!order().includes(legacy.name),'bundled 1.0.0 must not appear in management');
  assert(order().includes(custom.name),'imported 1.0.0 must stay visible');
  const visible = order();
  fire(list().children[0].children[0],'keydown',{key:'ArrowDown'}); await flush();
  assert.equal(logged('template.move').at(-1).direction,2,'move must cross the hidden registry entry');
  finishMove(true); await flush();
  assert.deepEqual(order(),[visible[1],visible[0],...visible.slice(2)]);
  assert.deepEqual(templates.map(t => t.id),model.map(t => t.id));
  legacyReport = {...orphan, id:'existing-legacy-report', template:templateRef(legacy)};
  await openReport(legacyReport.id,'list');
  assert(view.classes.has('editor'),'pinned old reports can still open');
  assert.equal(view.children.find(n => n.tag === 'form').textContent,legacy.name);
}
const timeout = setTimeout(() => { throw new Error('template management probe did not finish'); }, 5000);
const section = (start, end) => src.slice(src.indexOf(start),src.indexOf(end));
const appCode = section('const reportTemplate =','const typeInfo =') +
  section('async function openReport','function pdfSecurityWarning') +
  section('function showEditor','function showSettings');

async function probeVehicles() {
  showSettings();
  const find = (root, predicate) => root.children.flatMap(n => [...(predicate(n) ? [n] : []), ...find(n, predicate)]);
  const byClass = (root, name) => find(root, n => n.classes.has(name));
  const sectionNamed = name => find(view, n => n.tag === 'details' && n.name === name)[0];
  const vehicles = sectionNamed('Fahrzeuge');
  const rows = () => byClass(vehicles,'list-entry');
  const order = () => rows().map(n => n.children.find(c => c.tag === 'input').value);
  const handle = i => rows()[i].children[0];
  const withText = (root, label) => find(root, n => n.textContent === label)[0];
  assert(!withText(vehicles, 'Alphabetisch sortieren'));
  assert(withText(sectionNamed('Mannschaft – Aktive'), 'Alphabetisch sortieren'));
  assert(withText(sectionNamed('Mannschaft – Jugend'), 'Alphabetisch sortieren'));
  assert.deepEqual(order(), ['Zulu','Alpha','Mike']);
  const grip = handle(0);
  assert.equal(grip.tag, 'button');
  assert.match(grip['aria-label'], /Zulu.*verschieben/);
  pointer(grip,'pointerdown',130); pointer(window,'pointermove',350);
  assert.equal(saved.length,0);
  pointer(window,'pointercancel',350);
  assert.deepEqual(order(),['Zulu','Alpha','Mike']);
  assert.equal(saved.length,0);
  fire(grip,'click',{detail:1}); assert.equal(dialog,null,'drag does not open the chooser');

  pointer(grip,'pointerdown',130); pointer(window,'pointermove',350); pointer(window,'pointerup',350);
  assert.deepEqual(order(),['Alpha','Mike','Zulu']);
  await saveFn()();
  assert.deepEqual(saved.at(-1),{...initial, fahrzeuge:['Alpha','Mike','Zulu']});

  grip.focus(); fire(grip,'keydown',{key:'ArrowUp'});
  assert.deepEqual(order(),['Alpha','Zulu','Mike']);
  assert.equal(document.activeElement,grip);
  fire(grip,'click',{detail:0});
  assert.match(withText(dialog,'Zulu verschieben').textContent,/Zulu/);
  withText(dialog,'Nach oben').click();
  assert.deepEqual(order(),['Zulu','Alpha','Mike']);
  assert.equal(document.activeElement,grip);

  const input = rows()[0].children.find(n => n.tag === 'input');
  input.value = 'Zulu (neu)'; fire(input,'input',{});
  assert.match(grip['aria-label'], /Zulu \(neu\)/);
  rows()[1].children.at(-1).click();
  assert.deepEqual(order(),['Zulu (neu)','Mike']);
  await saveFn()();
  assert.deepEqual(saved.at(-1).fahrzeuge,['Zulu (neu)','Mike']);
  assert.equal(byClass(vehicles,'reorder-drop-slot').length,0);
  withText(vehicles,'Standard wiederherstellen').click();
  assert.deepEqual(order(),['TLF','LF']);
  fire(handle(0),'click',{detail:0});
  assert.equal(withText(dialog,'Nach oben').disabled,true);
  mount(header(), body('other'));
  assert.equal(dialog,null,'leaving settings closes the options');
}
const initial = {fahrzeuge:['Zulu','Alpha','Mike'], aktive:['Rita','Ada'], jugend:['Zoe','Ina']};
const defaults = {fahrzeuge:['TLF','LF']}, opts = s => s, cfg = {logo:''}, logo = '', buildInfo = null;
const sectionEl = (name, _, open, ...nodes) => el('details', {name, open}, nodes);
const textField = () => el('input');
const grid = (...nodes) => el('div', {}, nodes);
const saved = [], queueSave = fn => { saveFn = fn }, refreshPDFSecurity = async () => {};
const widgets = require('node:fs').readFileSync('frontend/widgets.js', 'utf8');
let run;
if (process.argv[1] === 'vehicles') {
  Object.assign(settings,initial); allowDelete = true; dialog = null;
  run = eval(section('function showEditor','function identityPasswordDialog') +
    'const section = sectionEl, pdfSecuritySettings = () => el("div"), rpc = async (method, {settings}) => { assert.equal(method,"settings.save"); saved.push(settings); };\n' +
    widgets.slice(widgets.indexOf('function listEditor'),widgets.indexOf('function multi')) +
    src.slice(src.indexOf('function showSettings'),src.lastIndexOf('\n(async () =>')) + '\nprobeVehicles()');
} else run = eval(appCode + '\nprobe()');
run.catch(e => { console.error(e); process.exitCode = 1 }).finally(() => clearTimeout(timeout));`

	for _, target := range []string{"templates", "vehicles"} {
		t.Run(target, func(t *testing.T) {
			if output, err := exec.Command("node", "-e", script, target).CombinedOutput(); err != nil {
				t.Fatalf("%s reorder behavior: %v\n%s", target, err, output)
			}
		})
	}
}
