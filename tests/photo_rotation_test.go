package tests

import (
	"os/exec"
	"testing"
)

func TestPhotoViewerUpdatesOnePhotoAndHidesRotationForFinishedReports(t *testing.T) {
	script := `
const assert = require('node:assert/strict');
const source = require('node:fs').readFileSync('frontend/app.js', 'utf8');
const make = (tag, attrs = {}, children = []) => ({tag, attrs, style:{}, children, isConnected:true,
  events: new Map(),
  append(...items){this.children.push(...items)}, replaceChildren(){this.children=[]},
  setAttribute(k,v){this.attrs[k]=v}, getAttribute(k){return this.attrs[k]??null},
  addEventListener(k,fn){this.events.set(k,fn)}, removeEventListener(k,fn){if(this.events.get(k)===fn)this.events.delete(k)},
  dispatch(k){this.events.get(k)?.()}, contains(el){return this===el || this.children.some(c=>c.contains(el))},
  showModal(){this.open=true}, close(){this.open=false; document.activeElement=document.body; this.dispatch('close')},
  remove(){this.isConnected=false; document.body.children=document.body.children.filter(c=>c!==this)},
  focus(){if(this.disabled || !this.isConnected)return; document.activeElement=this; document.dispatch('focusin')}, });
const document=Object.assign(make('document'),{body:make('body')}), el=(tag, attrs,...children)=>make(tag,attrs,children),
  button=(label,click,className)=>({...make('button',{class:className}),label,click});
document.activeElement=document.body;
class ResizeObserver {observe(){} disconnect(){}}
const calls=[], errors=[];
let hold, finish, current, saves=0, changes=0, failed=false;
const rpc=async (method,p)=>{
  assert.equal(method,'photo.read'); calls.push(p);
  if (hold) await new Promise(resolve=>{finish=resolve});
  if (failed) throw new Error('test read failure');
  return 'data:image/jpeg;base64,'+(p.quarterTurns ?? 0)
};
const notifyError=e=>errors.push(e.message), flush=async()=>{saves++};
eval(source.slice(source.indexOf('function photoTransform('), source.indexOf('function pathValue(')) + ';globalThis.renderPhotos=photos');
const selectors = (node,name)=>node.children.find(c=>c.attrs?.class===name);
(async()=>{
  const r={status:'entwurf',photos:[{id:'p',file:'p.jpg',quarterTurns:3}]}; current=r;
  const box=renderPhotos(r,()=>{changes++}), thumb=selectors(selectors(box,'photo-entry'),'photo-thumbnail');
  await Promise.resolve();
  assert.equal(thumb.children[0].src,'data:image/jpeg;base64,3');
  thumb.click();
  const viewer=document.body.children.at(-1), rotate=selectors(viewer,'photo-viewer-rotate');
  assert.ok(rotate); assert.equal(rotate.attrs['aria-label'],'Foto um 90° im Uhrzeigersinn drehen');
  const image=selectors(viewer,'photo-viewer-stage').children[0];
  assert.equal(image.src,thumb.children[0].src);
  hold=true;
  const pending=rotate.click();
  assert.equal(rotate.disabled,true);
  await rotate.click(); assert.deepEqual(calls.map(x=>x.quarterTurns),[3,0]);
  assert.equal(r.photos[0].quarterTurns,3);
  hold=false; finish(); await pending;
  assert.equal(r.photos[0].quarterTurns,0); assert.equal(image.src,'data:image/jpeg;base64,0');
  assert.equal(thumb.children[0].src,image.src); assert.equal(changes,1); assert.equal(saves,1);
  failed=true; await rotate.click(); failed=false;
  assert.deepEqual(errors,['test read failure']); assert.equal(r.photos[0].quarterTurns,0);
  assert.equal(image.src,'data:image/jpeg;base64,0'); assert.equal(rotate.disabled,false);
  const other=make('textarea');
  for (const scenario of ['settled', 'failed', 'moved', 'detached']) {
    thumb.focus(); thumb.click();
    const opened=document.body.children.at(-1);
    hold=true;
    const rotating=selectors(opened,'photo-viewer-rotate').click();
    assert.equal(thumb.disabled,true);
    selectors(opened,'photo-viewer-close').click();
    assert.equal(document.activeElement,document.body);
    if (scenario==='moved') other.focus();
    if (scenario==='detached') thumb.isConnected=false;
    failed=scenario==='failed'; hold=false; finish(); await rotating; failed=false;
    assert.equal(document.activeElement,scenario==='moved' ? other : scenario==='detached' ? document.body : thumb,
      'focus after closing during '+scenario+' rotation');
  }
  const done={...r,status:'fertig'}; current=done;
  const doneBox=renderPhotos(done,()=>{throw new Error('finished report changed')});
  await Promise.resolve(); selectors(selectors(doneBox,'photo-entry'),'photo-thumbnail').click();
  assert.equal(selectors(document.body.children.at(-1),'photo-viewer-rotate'),undefined);
})().catch(err=>{console.error(err);process.exitCode=1});`
	if out, err := exec.Command("node", "-e", script).CombinedOutput(); err != nil {
		t.Fatalf("photo viewer: %v\n%s", err, out)
	}
}
