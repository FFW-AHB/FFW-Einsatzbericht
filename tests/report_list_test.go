package tests

import (
	"os/exec"
	"testing"
)

func TestProductionReportListsPutDraftsFirst(t *testing.T) {
	script := `
const assert = require('node:assert/strict');
const src = require('node:fs').readFileSync('frontend/app.js', 'utf8');
class Element extends EventTarget {
  constructor(tag, attrs, children) {
    super(); Object.assign(this, {tag, value: '', ...attrs}); this.replaceChildren(...children);
  }
  append(...children) { this.children.push(...children.flat(Infinity).filter(x => x != null)); }
  replaceChildren(...children) { this.children = []; this.append(...children); }
}
const el = (tag, attrs = {}, ...children) => new Element(tag, attrs, children);
const group = (...children) => el('div', {}, children);
const [row, stack, grid] = [group, group, group];
const body = () => group(), header = () => el('header'), help = value => el('p', {}, value);
const button = (text, fn, cls) => el('button', {class: cls, onclick: fn}, text);
const reportTemplate = r => r.template, typeInfo = () => ({Title:'Bericht'});
const templateIconTile = () => el('span', {class:'icon-tile'});
const displayDate = s => s, reportStatusLabel = s => s === 'fertig' ? 'Fertig' : 'Entwurf';
const templates = [], templateMutation = null, settings = {ersteller:'Alex'}, logo = '';
const pdfSecurity = {signing:{state:'disabled'}}, app = {};
const feuerwehrName = () => 'Feuerwehr', icon = () => el('img');
const certificateIndicator = icon, securityIndicator = icon;
const notifyError = e => { throw e };
let view;
const mount = (_, body) => { view = body; };
// RPC order represents last modification, deliberately different from report date.
const reports = [
  ['fertig-A','fertig','2026-03-02'], ['entwurf-A','entwurf','2026-01-03'],
  ['fertig-B','fertig','2026-03-04'], ['fertig-C','fertig','2026-03-04'],
  ['entwurf-B','entwurf','2026-01-05'], ['fertig-D','fertig','2026-03-05'],
  ['entwurf-C','entwurf','2026-01-05'], ['entwurf-D','entwurf','']
].map(([title,status,datum]) => ({title,status,data:{datum}}));
const rpc = async method => { assert.equal(method,'reports'); return reports; };
const cards = nodes => nodes.filter(n => n.class?.split(' ').includes('report-card'));
const titles = nodes => cards(nodes).map(n => n.children[1].children[1].children[0]);
async function probe() {
  await showHome();
  assert.deepEqual(titles(view.children),['entwurf-A','entwurf-B','entwurf-C','entwurf-D','fertig-A'], 'limit applies after draft-first ordering');
  await showList();
  const [search, filters, results] = view.children[0].children;
  assert.deepEqual(titles(results.children),['entwurf-B','entwurf-C','entwurf-A','entwurf-D','fertig-D','fertig-B','fertig-C','fertig-A']);
  const finished = n => n.class.split(' ').includes('report-finished');
  assert.deepEqual(cards(results.children).map(finished),[false,false,false,false,true,true,true,true]);
  assert.equal(cards(results.children)[4].children[1].children[2].children[0].split(' · ')[0], 'Fertig');
  const status = filters.children[1];
  status.value = 'fertig'; status.dispatchEvent(new Event('change'));
  assert.deepEqual(titles(results.children),['fertig-D','fertig-B','fertig-C','fertig-A']);
  search.value = 'fertig-c'; search.dispatchEvent(new Event('input'));
  assert.deepEqual(titles(results.children),['fertig-C']);
}
const start = src.indexOf('const body ='), end = src.indexOf('\nasync function ', src.indexOf('async function showList(') + 1);
eval(src.slice(start, end) + '\nprobe()').catch(e => { console.error(e); process.exitCode = 1 });`
	if output, err := exec.Command("node", "-e", script).CombinedOutput(); err != nil {
		t.Fatalf("report list behavior: %v\n%s", err, output)
	}
}
