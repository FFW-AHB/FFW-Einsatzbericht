package tests

import (
	"os/exec"
	"testing"
)

func TestAttendanceAcceptsUnlistedNames(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node.js is required for the attendance widget test")
	}
	const probe = `
const assert = require('node:assert/strict');
const src = require('node:fs').readFileSync('frontend/widgets.js', 'utf8');
const el = (tag, attrs = {}, ...items) => ({tag, attrs, value: attrs.value ?? '',
  children:items.flat(Infinity), append(...xs){this.children.push(...xs)}, replaceChildren(...xs){this.children=xs},
  addEventListener(type, cb){this[type]=cb}, setAttribute(k,v){this.attrs[k]=v}, focus(){}});
const button=(text,click)=>Object.assign(el('button',{},text),{click});
const row=(...xs)=>el('div',{},xs), stack=row, subhead=title=>el('h3',{},title), label=(title,input)=>el('label',{},title,input);
const widget=new Function('el','button','row','stack','subhead','label',src.slice(src.indexOf('function attendance('),src.indexOf('// Custom signature element.'))+';return attendance')(el,button,row,stack,subhead,label);
const walk=node=>!node || typeof node==='string'?[]:[node,...node.children.flatMap(walk)];
const data={crew:[]};let changed=0;
const root=widget(data,'crew',{aktive:[],jugend:[]},()=>changed++);
const all=()=>walk(root);
const input=all().find(n=>n.attrs['aria-label']==='Name für Anwesenheitsliste');
assert.ok(input, 'offer free entry with empty master data');
const add=all().find(n=>n.tag==='button' && n.children.includes('Person hinzufügen'));
assert.ok(add);
input.value='  Alex Beispiel  ';input.input();add.click();
assert.deepEqual(data.crew,['Alex Beispiel']);assert.equal(changed,1);
input.value='alex beispiel';input.input();add.click();
assert.deepEqual(data.crew,['Alex Beispiel']);assert.equal(changed,1);
const rosterData={crew:[]};
const roster=widget(rosterData,'crew',{aktive:['Lisa Muster'],jugend:['Max Beispiel']},()=>{});
const lookup=walk(roster).find(n=>n.attrs['aria-label']==='Name für Anwesenheitsliste');
lookup.value='Beis';lookup.input();
assert.ok(walk(roster).some(n=>n.tag==='label' && n.children.includes('Max Beispiel')), 'retain partial roster lookup');
assert.ok(!walk(roster).some(n=>n.tag==='label' && n.children.includes('Lisa Muster')), 'filter unrelated names');
lookup.value='max beispiel';lookup.input();
walk(roster).find(n=>n.tag==='button' && n.children.includes('Person hinzufügen')).click();
const rosterOption=walk(roster).find(n=>n.tag==='label' && n.children.includes('Max Beispiel')).children[0];
assert.equal(rosterOption.attrs.checked,true,'match selected spelling case-insensitively');
rosterOption.attrs.onchange({target:{checked:true}});
assert.deepEqual(rosterData.crew,['max beispiel'],'roster selection does not duplicate manual name');
rosterOption.attrs.onchange({target:{checked:false}});
assert.deepEqual(rosterData.crew,[],'unchecking roster removes the manual selection');`
	if out, err := exec.Command(node, "-e", probe).CombinedOutput(); err != nil {
		t.Fatalf("attendance widget: %v\n%s", err, out)
	}
}
