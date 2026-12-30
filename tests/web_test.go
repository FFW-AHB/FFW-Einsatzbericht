//go:build !android

package tests

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"ffw-einsatzbericht/internal/model"
	"ffw-einsatzbericht/internal/webapp"
	"image"
	"image/png"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLinuxWebViewUsesGermanLocale(t *testing.T) {
	b, err := os.ReadFile("internal/webhost/linux.c")
	if err != nil {
		t.Fatal(err)
	}
	source := string(b)
	if !strings.Contains(source, `const char *languages[]={"de-DE","de",NULL}`) ||
		!strings.Contains(source, "webkit_web_context_set_preferred_languages(context,languages)") ||
		!strings.Contains(source, `g_setenv("LC_ALL","de_DE.UTF-8",TRUE)`) ||
		!strings.Contains(source, `setlocale(LC_ALL,"")`) {
		t.Fatal("Linux app and WebView must use the fixed German locale")
	}
}

func TestProductionTemplateConditionJavaScriptParity(t *testing.T) {
	script := `
const fs=require('fs'),s=fs.readFileSync('frontend/app.js','utf8');
const block=(a,b)=>s.slice(s.indexOf(a),s.indexOf(b));
eval(block('function pathValue','const TEMPLATE_BASE_CSS')+block('function templateCompare','function rebuildTemplateNode'));
const data={zero:'0',falseText:'false',blank:' ',n:'2',same:'02'};
const got=[templateCondition({path:'zero',op:'truthy'},data),templateCondition({path:'falseText',op:'truthy'},data),templateCondition({path:'blank',op:'falsy'},data),templateCondition({path:'n',op:'gt',value:'1'},data),templateCondition({path:'same',op:'eq',value:2},data)];
if(JSON.stringify(got)!=='[true,true,true,true,true]') throw new Error(JSON.stringify(got));`
	command := exec.Command("node", "-e", script)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("production JS condition probe failed: %v\n%s", err, output)
	}
}

func TestAndroidBackUsesAppNavigation(t *testing.T) {
	script := `
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const source = fs.readFileSync('frontend/app.js', 'utf8');
let backButton, dialogs = [], mounted;
const app = {querySelector: selector => selector === '.topbar .back' ? backButton : null};
const openDialogs = selector => selector === 'dialog[open]' ? dialogs.filter(d => d.open) : [];
const document = {
  body: {}, addEventListener() {}, getElementById: () => app,
  querySelectorAll: openDialogs, querySelector: selector => openDialogs(selector)[0]
};
const enabled = [];
let publishBackState = () => {};
class MutationObserver {
  constructor(callback) { publishBackState = callback; }
  observe() {}
}
const window = {addEventListener() {}, FFWNative: {setBackEnabled: value => enabled.push(value)}};
const el = (tag, attrs, ...children) => ({tag, attrs, children, click: attrs?.onclick});
const button = (_, click, className) => ({click, className});
const context = vm.createContext({window, document, el, button, cfg:{logo:''}, icon(){}, MutationObserver, setTimeout, clearTimeout, console});
vm.runInContext(source.slice(0, source.lastIndexOf('\n(async () => {')), context);
const installHeader = back => backButton = vm.runInContext('header("Test", ' + JSON.stringify(back) + ').children[0]', context);
context.render = screen => { mounted = screen; if (screen === 'home') backButton = null; else installHeader('home'); };
vm.runInContext('showHome = () => render("home"); showSettings = () => render("settings"); showList = () => render("list")', context);
const back = () => window.FFWBack();
const tick = () => new Promise(resolve => setImmediate(resolve));
(async () => {
  assert.equal(typeof window.FFWBack, 'function', 'Android needs a WebView Back entry point');
  assert.equal(back(), false, 'root leaves Back to Android');
  for (const target of ['home', 'settings', 'list']) {
    installHeader(target);
    assert.equal(back(), true);
    await tick();
    assert.equal(mounted, target, 'Back uses the visible header destination');
  }
  installHeader('home');
  const dialog = () => ({open:true, close(){this.open = false}});
  dialogs = [dialog(), dialog()];
  assert.equal(back(), true);
  assert.deepEqual(dialogs.map(d => d.open), [true, false]);
  assert.equal(back(), true);
  assert.deepEqual(dialogs.map(d => d.open), [false, false]);
  assert.equal(mounted, 'list', 'dismissing a dialog must not navigate');
  for (const debounceFires of [false, true]) {
    mounted = 'editor';
    installHeader('home');
    let release, saves = 0;
    context.save = () => { saves++; return new Promise(resolve => { release = resolve }); };
    vm.runInContext('queueSave(() => save)', context);
    assert.equal(back(), true);
    assert.equal(back(), true, 'another Back is consumed during the pending save');
    await tick();
    assert.equal(saves, 1);
    assert.equal(mounted, 'editor', 'do not leave the editor before saving');
    vm.runInContext('queueSave(() => save)', context);
    if (debounceFires) vm.runInContext('flush()', context); // Same path as the debounce callback.
    release();
    await tick();
    assert.equal(saves, 2, 'Back drains another edit queued during the first save');
    assert.equal(mounted, 'editor', 'do not leave the editor until the latest save finishes');
    release();
    await tick();
    assert.equal(mounted, 'home');
    assert.equal(back(), false);
  }
  publishBackState();
  assert.equal(enabled.at(-1), false, 'Android owns Back at home');
  installHeader('home');
  publishBackState();
  publishBackState();
  assert.equal(enabled.at(-1), true, 'Android delegates Back in a subview');
  backButton = null;
  publishBackState();
  dialogs = [dialog()];
  publishBackState();
  assert.equal(enabled.at(-1), true, 'a modal on the home screen still consumes Back');
  assert.equal(back(), true);
  publishBackState();
  assert.deepEqual(enabled, [false, true, false, true, false]);
})().catch(err => { console.error(err); process.exitCode = 1 });`
	if output, err := exec.Command("node", "-e", script).CombinedOutput(); err != nil {
		t.Fatalf("Android WebView Back probe failed: %v\n%s", err, output)
	}
}

func TestTemplateFieldFeedbackDoesNotUseBrowserLanguage(t *testing.T) {
	script := `
const assert = require('node:assert/strict');
const source = require('node:fs').readFileSync('frontend/app.js', 'utf8');
const helper = source.slice(source.indexOf('function templateFieldMessage'), source.indexOf('function templateCompare'));
assert.match(helper, /function templateFieldMessage/);
eval(helper + "globalThis.message = templateFieldMessage;");
const english = 'Fill out this field';
assert.equal(message({}, {validity:{valueMissing:true}, validationMessage:english}, true), '');
assert.equal(message({}, {validity:{stepMismatch:true}, validationMessage:english}, true), 'Bitte einen Wert in der vorgegebenen Schrittweite eingeben.');
assert.equal(message({message:'Bitte das Funkrufzeichen prüfen.'}, {validity:{patternMismatch:true}}, false), 'Bitte das Funkrufzeichen prüfen.');`
	if output, err := exec.Command("node", "-e", script).CombinedOutput(); err != nil {
		t.Fatalf("template field feedback: %v\n%s", err, output)
	}
}

func TestTemplatePeriodFeedbackAcrossMidnight(t *testing.T) {
	script := `
const assert = require('node:assert/strict');
const s = require('node:fs').readFileSync('frontend/app.js', 'utf8');
const block = (a,b) => s.slice(s.indexOf(a), s.indexOf(b));
eval(block('function pathValue','const TEMPLATE_BASE_CSS') + block('function templateCompare','function rebuildTemplateNode') + 'globalThis.failed = templateRuleFailed;');
const rule = {kind:'dateTimeOrder', leftDate:'endeDatum', left:'ende', rightDate:'datum', right:'beginn', op:'>='};
const data = {datum:'2026-03-01', beginn:'23:55', endeDatum:'2026-03-02', ende:'00:05'};
assert.equal(failed(rule,data), false);
assert.equal(failed(rule,{...data,endeDatum:'2026-03-01'}), true);
assert.equal(failed(rule,{...data,endeDatum:'2026-02-28'}), true);
assert.equal(failed(rule,{...data,endeDatum:'2026-03-01',ende:'23:55:00'}), false);
assert.equal(failed(rule,{...data,endeDatum:''}), false);
assert.equal(failed(rule,{...data,endeDatum:'2026-02-31'}), false);`
	if output, err := exec.Command("node", "-e", script).CombinedOutput(); err != nil {
		t.Fatalf("template period feedback: %v\n%s", err, output)
	}
}

func TestPhotoViewerZoomKeepsAnchorAndClampsPan(t *testing.T) {
	script := `
const assert = require('node:assert/strict');
const source = require('node:fs').readFileSync('frontend/app.js', 'utf8');
const start = source.indexOf('function photoTransform('), end = source.indexOf('function showPhotoViewer(');
assert.ok(start >= 0 && end > start, 'photo geometry must be available');
const transform = new Function(source.slice(start, end) + ';return photoTransform')();
const bounds = {width:300,height:200,imageWidth:300,imageHeight:150};
let state = transform({scale:1,x:0,y:0}, bounds, 2, 60, 30);
assert.deepEqual(state, {scale:2,x:-60,y:-30}, 'the selected image point stays under the cursor');
state = transform(state, bounds, 2, 0, 0, 400, -400);
assert.deepEqual(state, {scale:2,x:150,y:-50}, 'drag is clamped to the image edges');
assert.deepEqual(transform(state,bounds,.1), {scale:1,x:0,y:0}, 'zoom out resets to fitted view');
assert.equal(transform(state,bounds,100).scale, 6);`
	if output, err := exec.Command("node", "-e", script).CombinedOutput(); err != nil {
		t.Fatalf("photo viewer geometry: %v\n%s", err, output)
	}
}

func TestPhotoViewerFallbackCanCloseWithoutNativeDialog(t *testing.T) {
	script := `
const assert = require('node:assert/strict');
const source = require('node:fs').readFileSync('frontend/app.js', 'utf8');
const make = () => ({attrs:{},style:{},handlers:{},children:[], append(...items){this.children.push(...items)},setAttribute(k,v){this.attrs[k]=v},getAttribute(k){return this.attrs[k]??null},removeAttribute(k){delete this.attrs[k]},addEventListener(k,f){this.handlers[k]=f}, focus(){this.focused=true}, remove(){this.removed=true}});
const app=make(), body=make(), thumbnail=Object.assign(make(),{isConnected:true}),document={body,activeElement:body};
const el=(_tag,_attrs,...children)=>Object.assign(make(),{children}),button=(_,onClick)=>Object.assign(make(),{click:onClick});
class ResizeObserver {observe(){} disconnect(){}}
eval(source.slice(source.indexOf('function photoTransform('), source.indexOf('function photos(')));
showPhotoViewer('data:image/png;base64,fixture','Testfoto',thumbnail);
const dialog=body.children[0];
assert.equal(dialog.getAttribute('open'),'');
assert.equal(app.getAttribute('aria-hidden'),'true');
assert.ok(dialog.children[1].focused);
assert.equal(dialog.children[0].children[0].src,'data:image/png;base64,fixture');
dialog.children[1].click();
assert.ok(dialog.removed);
assert.equal(app.getAttribute('aria-hidden'),null);
assert.ok(thumbnail.focused);`
	if output, err := exec.Command("node", "-e", script).CombinedOutput(); err != nil {
		t.Fatalf("photo viewer fallback: %v\n%s", err, output)
	}
}

func TestProductionTemplateIconRendering(t *testing.T) {
	script := `
const fs=require('fs'),s=fs.readFileSync('frontend/app.js','utf8');
const el=(tag,attrs,...children)=>({tag,attrs,children}),icon=name=>({tag:'icon',name});
const block=s.slice(s.indexOf('const typeIcon'),s.indexOf('const displayDate'));
eval(block+";globalThis.iconResults=[templateIconNode({iconAsset:'mark.png',assets:{'mark.png':'QUJD'},id:'org.example.icon'}),templateIconNode({id:'org.example.plain'}),templateIconTile({iconAsset:'mark.jpg',assets:{'mark.jpg':'REVG'}},true)]");
const [custom,fallback,tile]=globalThis.iconResults;if(custom.tag!=='img'||custom.attrs.class!=='template-icon'||custom.attrs.src!=='data:image/png;base64,QUJD')throw new Error(JSON.stringify(custom));if(fallback.tag!=='icon'||fallback.name!=='clipboard-text-outline')throw new Error(JSON.stringify(fallback));if(tile.attrs.class!=='icon-tile red'||tile.children[0].attrs.src!=='data:image/jpeg;base64,REVG')throw new Error(JSON.stringify(tile));`
	if output, err := exec.Command("node", "-e", script).CombinedOutput(); err != nil {
		t.Fatalf("production template icon probe failed: %v\n%s", err, output)
	}
	appSource, err := os.ReadFile("frontend/app.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, wiring := range []string{
		"templateIconTile(template, true)",
		"templateIconTile(template, false, r.type)",
		"header(template.name, back, template)",
		"class: 'header-version'",
		"class: 'template-header-icon'",
	} {
		if !strings.Contains(string(appSource), wiring) {
			t.Fatalf("template icon UI wiring missing %q", wiring)
		}
	}
	css, err := os.ReadFile("frontend/style.css")
	if err != nil {
		t.Fatal(err)
	}
	for _, contract := range []string{".template-header-icon", ".icon-tile img.template-icon", "object-fit:contain"} {
		if !strings.Contains(string(css), contract) {
			t.Fatalf("template icon CSS contract missing %q", contract)
		}
	}
}

func TestSettingsImportHasGlobalDataManagementSection(t *testing.T) {
	a, err := webapp.New(t.TempDir(), resources)
	if err != nil {
		t.Fatal(err)
	}
	html := a.HTML()
	for _, text := range []string{
		"Datenverwaltung",
		"Importiert nur die in der JSON-Datei enthaltenen Bereiche: Feuerwehrname und -wappen, persönliche Angaben, Fahrzeug-, Aktiven- und Jugendlisten sowie das PDF-Zertifikat.",
		"Nicht enthaltene Bereiche bleiben unverändert.",
		"Feuerwehrwappen und öffentliches Zertifikat können vollständig in derselben JSON-Datei enthalten sein.",
	} {
		if !strings.Contains(html, text) {
			t.Fatalf("settings import explanation missing %q", text)
		}
	}
	if !strings.Contains(html, "await rpc('settings.import', {import: v})") ||
		strings.Contains(html, "const v = opts(JSON.parse(await f.text()))") {
		t.Fatal("settings import must preserve absent JSON fields")
	}
}

func TestBrandingSettingsPrecedeResourceLists(t *testing.T) {
	b, err := os.ReadFile("frontend/app.js")
	if err != nil {
		t.Fatal(err)
	}
	source := string(b)
	branding := strings.Index(source, "Name der Feuerwehr")
	resources := strings.Index(source, "section('Fahrzeuge'")
	if branding < 0 || resources < 0 || branding > resources {
		t.Fatal("Feuerwehr branding settings must precede personnel and vehicle lists")
	}
	for _, text := range []string{
		"Feuerwehrwappen auswählen",
		"Standardwappen verwenden",
		"Feuerwehrname und -wappen erscheinen in der App und in allen künftig erzeugten PDFs.",
	} {
		if !strings.Contains(source, text) {
			t.Fatalf("branding control missing %q", text)
		}
	}
	css, err := os.ReadFile("frontend/style.css")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(css), "overflow-wrap:anywhere") {
		t.Fatal("long Feuerwehr names must wrap on the home screen")
	}
}

func TestPDFSecuritySectionContract(t *testing.T) {
	b, err := os.ReadFile("frontend/app.js")
	if err != nil {
		t.Fatal(err)
	}
	source := string(b)
	for _, text := range []string{
		"pdfZertifikat: s.pdfZertifikat || ''",
		"PDF-Verschlüsselungszertifikat",
		"certificateIndicator()",
		"securityIndicator('signing')",
		"PDF-Sicherheit",
		"PDF-Signatur",
		"pdfEncryptionEnabled",
		"pdfSigningEnabled",
		"Trotzdem teilen",
		"result.confirmation",
	} {
		if !strings.Contains(source, text) {
			t.Fatalf("certificate UI contract missing %q", text)
		}
	}
	certificateSection := strings.LastIndex(source, "pdfSecuritySettings(s, change)")
	dataManagement := strings.LastIndex(source, "Datenverwaltung")
	if certificateSection < dataManagement {
		t.Fatal("PDF security must follow data management")
	}
	for _, name := range []string{"lock.svg", "lock-off.svg"} {
		if _, err = os.Stat(filepath.Join("img", "icons", name)); err != nil {
			t.Fatalf("certificate status icon missing %s: %v", name, err)
		}
	}
}

func TestExampleSettingsJSONImportsBranding(t *testing.T) {
	raw, err := os.ReadFile("examples/settings.example.json")
	if err != nil {
		t.Fatal(err)
	}
	var example map[string]any
	if err = json.Unmarshal(raw, &example); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	a, err := webapp.New(root, resources)
	if err != nil {
		t.Fatal(err)
	}
	request, _ := json.Marshal(map[string]any{"id": 1, "method": "settings.import", "params": map[string]any{"import": example}})
	var response struct {
		Error string `json:"error"`
	}
	if err = json.Unmarshal([]byte(a.Handle(string(request))), &response); err != nil || response.Error != "" {
		t.Fatalf("example import failed: %v %s", err, response.Error)
	}
	initRequest, _ := json.Marshal(map[string]any{"id": 2, "method": "init", "params": map[string]any{}})
	var initResponse struct {
		Result struct {
			Settings model.Settings `json:"settings"`
			Logo     string         `json:"logo"`
		} `json:"result"`
		Error string `json:"error"`
	}
	if err = json.Unmarshal([]byte(a.Handle(string(initRequest))), &initResponse); err != nil || initResponse.Error != "" {
		t.Fatalf("init after example import failed: %v %s", err, initResponse.Error)
	}
	if initResponse.Result.Settings.FeuerwehrName != "Testfeuerwehr Musterstadt" {
		t.Fatal("example Feuerwehrname missing")
	}
	imageData, err := decodeDataURL(initResponse.Result.Logo)
	if err != nil {
		t.Fatal(err)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(imageData))
	if err != nil || cfg.Width != 512 || cfg.Height != 512 {
		t.Fatalf("example Feuerwehrwappen invalid: %v %dx%d", err, cfg.Width, cfg.Height)
	}
	var report model.Report
	callExampleBridge(t, a, "new", map[string]any{"type": "uebung"}, &report)
	var output map[string]string
	callExampleBridge(t, a, "export", map[string]any{"id": report.ID, "action": "generate"}, &output)
	pdf, err := os.ReadFile(filepath.Join(root, "export", report.ID, output["filename"]))
	if err != nil || !bytes.Contains(pdf, []byte("/Subtype /Image /Width 512 /Height 512 ")) {
		t.Fatalf("PDF does not embed the imported emblem at its full resolution: %v", err)
	}
}

func decodeDataURL(data string) ([]byte, error) {
	comma := strings.IndexByte(data, ',')
	if comma < 0 {
		return nil, errors.New("Data-URL ohne Nutzdaten")
	}
	return base64.StdEncoding.DecodeString(data[comma+1:])
}

func bridgeTestCertificate(t *testing.T, notBefore, notAfter time.Time) string {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{
		SerialNumber: big.NewInt(99), Subject: pkix.Name{CommonName: "Bridge PDF Test"},
		NotBefore: notBefore, NotAfter: notAfter, KeyUsage: x509.KeyUsageKeyEncipherment,
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}

func TestCertificateStatusAndGeneratedPDFPolicy(t *testing.T) {
	root := t.TempDir()
	a, err := webapp.New(root, resources)
	if err != nil {
		t.Fatal(err)
	}
	call := func(id int, method string, params any, result any) string {
		raw, _ := json.Marshal(map[string]any{"id": id, "method": method, "params": params})
		var response struct {
			Result json.RawMessage `json:"result"`
			Error  string          `json:"error"`
		}
		if e := json.Unmarshal([]byte(a.Handle(string(raw))), &response); e != nil {
			t.Fatal(e)
		}
		if response.Error != "" {
			return response.Error
		}
		if result != nil && json.Unmarshal(response.Result, result) != nil {
			t.Fatalf("cannot decode %s result: %s", method, response.Result)
		}
		return ""
	}
	var report model.Report
	if msg := call(1, "new", map[string]any{"type": "uebung"}, &report); msg != "" {
		t.Fatal(msg)
	}
	now := time.Now()
	valid := bridgeTestCertificate(t, now.Add(-time.Hour), now.Add(time.Hour))
	if msg := call(2, "settings.import", map[string]any{"import": map[string]any{"pdfZertifikat": valid}}, nil); msg != "" {
		t.Fatal(msg)
	}
	var initial struct {
		Certificate struct {
			State  string `json:"state"`
			Usable bool   `json:"usable"`
		} `json:"certificate"`
	}
	if msg := call(3, "init", map[string]any{}, &initial); msg != "" {
		t.Fatal(msg)
	}
	if initial.Certificate.State != "valid" || !initial.Certificate.Usable {
		t.Fatalf("valid certificate status missing: %#v", initial.Certificate)
	}
	var exported map[string]any
	if msg := call(4, "export", map[string]any{"id": report.ID, "action": "generate"}, &exported); msg != "" {
		t.Fatal(msg)
	}
	data, err := os.ReadFile(filepath.Join(root, "export", report.ID, exported["filename"].(string)))
	if err != nil || !bytes.HasPrefix(data, []byte("%PDF-1.4")) || bytes.Contains(data, []byte("/Adobe.PubSec")) {
		t.Fatalf("generate must stay plaintext with a valid certificate: %v", err)
	}
	unknownPath := filepath.Join(root, "export", report.ID, report.Filename())
	if err = os.Remove(unknownPath); err != nil {
		t.Fatal(err)
	}
	if msg := call(41, "export", map[string]any{"id": report.ID, "action": "unexpected"}, &exported); msg != "Unbekannte PDF-Aktion" {
		t.Fatalf("unknown action returned %q", msg)
	}
	if _, err = os.Stat(unknownPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unknown action created an export: %v", err)
	}

	if msg := call(5, "settings.save", map[string]any{"settings": model.Settings{PDFZertifikat: "kaputt"}}, nil); msg != "" {
		t.Fatal(msg)
	}
	if msg := call(6, "init", map[string]any{}, &initial); msg != "" {
		t.Fatal(msg)
	}
	if initial.Certificate.State != "invalid" || initial.Certificate.Usable {
		t.Fatalf("invalid certificate status wrong: %#v", initial.Certificate)
	}
	if msg := call(7, "export", map[string]any{"id": report.ID, "action": "generate"}, &exported); msg != "" {
		t.Fatal(msg)
	}
	data, err = os.ReadFile(filepath.Join(root, "export", report.ID, exported["filename"].(string)))
	if err != nil || !bytes.HasPrefix(data, []byte("%PDF-1.4")) {
		t.Fatalf("invalid certificate generate should fall back to plaintext: %v", err)
	}
}

func TestTemplateUIContractUsesSafeDOMAndAccessibleManagement(t *testing.T) {
	a, err := webapp.New(t.TempDir(), resources)
	if err != nil {
		t.Fatal(err)
	}
	html := a.HTML()
	for _, required := range []string{
		"Vorlagen verwalten", "showTemplates()", "template.import", "template.active", "template.move", "template.references", "template.delete",
		"Template fehlt", "template.version", "templateForms(", "attachShadow", "DOMParser", "data-template-host", "Vorherige Seite", "Nächste Seite", "aria-current",
		"querySelectorAll('[data-page]')", "new RegExp(`^(?:${field.pattern})$`, 'v')", "templatePatternValid(field, input)",
		"createElement", "textContent", ".ffwt",
	} {
		if !strings.Contains(html, required) {
			t.Fatalf("template UI contract missing %q", required)
		}
	}
	if strings.Contains(html, ".innerHTML") || strings.Contains(html, "insertAdjacentHTML") {
		t.Fatal("template UI must never inject untrusted HTML")
	}
	if strings.Contains(html, "function forms(report") || strings.Contains(html, "template.core ? forms") {
		t.Fatal("core reports must use the generic template runtime")
	}
}

func TestWebBridge(t *testing.T) {
	root := t.TempDir()
	a, e := webapp.New(root, resources)
	if e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(a.HTML(), "ffw-signature") || strings.Contains(a.HTML(), "<!--SCRIPT-->") {
		t.Fatal("embedded frontend missing")
	}
	call := func(method string, p any, out any) {
		t.Helper()
		b, _ := json.Marshal(map[string]any{"id": 1, "method": method, "params": p})
		var r struct {
			ID     int
			Result json.RawMessage
			Error  string
		}
		if e := json.Unmarshal([]byte(a.Handle(string(b))), &r); e != nil || r.ID != 1 || r.Error != "" {
			t.Fatalf("%s: %v %s", method, e, r.Error)
		}
		if out != nil {
			if e := json.Unmarshal(r.Result, out); e != nil {
				t.Fatal(e)
			}
		}
	}
	s := model.Defaults()
	s.FeuerwehrName = "Feuerwehr Althegnenberg"
	s.Ersteller = "Testperson"
	s.StandardOrt = "Testort"
	s.Aktive = []string{"Aktiv A"}
	s.Jugend = []string{"Jugend A"}
	s.Fahrzeuge = []string{"Fahrzeug A"}
	call("settings.save", map[string]any{"settings": s}, nil)
	legacy := s
	legacy.FeuerwehrName = "Feuerwehr Legacy"
	legacy.Ersteller = "Legacy-Person"
	legacy.StandardOrt = "Legacy-Ort"
	legacy.Aktive = []string{"Legacy-Aktiv"}
	legacy.Jugend = []string{"Legacy-Jugend"}
	legacy.Fahrzeuge = []string{"Legacy-Fahrzeug"}
	call("settings.import", map[string]any{"settings": legacy}, nil)
	var legacyResult struct {
		Settings model.Settings `json:"settings"`
		Defaults model.Settings `json:"defaults"`
	}
	call("init", map[string]any{}, &legacyResult)
	if legacyResult.Settings.FeuerwehrName != legacy.FeuerwehrName ||
		legacyResult.Settings.Ersteller != legacy.Ersteller ||
		legacyResult.Settings.StandardOrt != legacy.StandardOrt ||
		len(legacyResult.Settings.Aktive) != 1 || legacyResult.Settings.Aktive[0] != "Legacy-Aktiv" ||
		len(legacyResult.Settings.Jugend) != 1 || legacyResult.Settings.Jugend[0] != "Legacy-Jugend" ||
		len(legacyResult.Settings.Fahrzeuge) != 1 || legacyResult.Settings.Fahrzeuge[0] != "Legacy-Fahrzeug" ||
		legacyResult.Defaults.FeuerwehrName != legacy.FeuerwehrName || legacyResult.Defaults.Ersteller != "" ||
		len(legacyResult.Defaults.Fahrzeuge) != 1 || legacyResult.Defaults.Fahrzeuge[0] != "Legacy-Fahrzeug" {
		t.Fatal("legacy full settings import did not replace settings and defaults", legacyResult)
	}
	s = legacy
	call("settings.import", map[string]any{"import": map[string]any{"fahrzeuge": []string{"JSON-Fahrzeug"}}}, nil)
	var partial struct {
		Settings model.Settings `json:"settings"`
	}
	call("init", map[string]any{}, &partial)
	if partial.Settings.FeuerwehrName != s.FeuerwehrName || partial.Settings.Ersteller != s.Ersteller ||
		partial.Settings.StandardOrt != s.StandardOrt || len(partial.Settings.Aktive) != 1 ||
		len(partial.Settings.Jugend) != 1 || len(partial.Settings.Fahrzeuge) != 1 ||
		partial.Settings.Fahrzeuge[0] != "JSON-Fahrzeug" {
		t.Fatal("partial settings import changed an omitted section", partial.Settings)
	}
	call("settings.import", map[string]any{"import": map[string]any{"aktive": []string{}}}, nil)
	call("init", map[string]any{}, &partial)
	if len(partial.Settings.Aktive) != 0 || len(partial.Settings.Jugend) != 1 {
		t.Fatal("explicitly empty section was not cleared independently", partial.Settings)
	}
	call("settings.import", map[string]any{"import": map[string]any{"standardOrt": ""}}, nil)
	call("init", map[string]any{}, &partial)
	if partial.Settings.StandardOrt != "" || partial.Settings.Ersteller != s.Ersteller {
		t.Fatal("explicitly empty scalar was not cleared independently", partial.Settings)
	}
	var badge bytes.Buffer
	if e = png.Encode(&badge, image.NewRGBA(image.Rect(0, 0, 12, 8))); e != nil {
		t.Fatal(e)
	}
	badgeData := "data:image/png;base64," + base64.StdEncoding.EncodeToString(badge.Bytes())
	var customLogo string
	call("wappen.import", map[string]any{"data": badgeData}, &customLogo)
	if !strings.HasPrefix(customLogo, "data:image/png;base64,") {
		t.Fatal("custom Feuerwehrwappen missing")
	}
	var jsonBadge bytes.Buffer
	if e = png.Encode(&jsonBadge, image.NewRGBA(image.Rect(0, 0, 7, 9))); e != nil {
		t.Fatal(e)
	}
	jsonBadgeData := "data:image/png;base64," + base64.StdEncoding.EncodeToString(jsonBadge.Bytes())
	call("settings.import", map[string]any{"import": map[string]any{"feuerwehrwappen": jsonBadgeData}}, nil)
	var initial struct {
		Settings model.Settings `json:"settings"`
		Logo     string         `json:"logo"`
	}
	call("init", map[string]any{}, &initial)
	if initial.Settings.FeuerwehrName != s.FeuerwehrName || initial.Logo == customLogo {
		t.Fatal("branding not returned by init")
	}
	importedLogo := initial.Logo
	call("settings.import", map[string]any{"import": map[string]any{"feuerwehrName": "Feuerwehr Neu"}}, nil)
	call("init", map[string]any{}, &initial)
	if initial.Settings.FeuerwehrName != "Feuerwehr Neu" || initial.Logo != importedLogo {
		t.Fatal("import without Feuerwehrwappen changed the stored image")
	}
	var branded model.Report
	call("new", map[string]any{"type": "uebung"}, &branded)
	var brandedExport map[string]string
	call("export", map[string]any{"id": branded.ID, "action": "generate"}, &brandedExport)
	brandedPDF, err := os.ReadFile(filepath.Join(root, "export", branded.ID, brandedExport["filename"]))
	if err != nil || !bytes.Contains(brandedPDF, []byte("(FEUERWEHR NEU)")) ||
		!bytes.Contains(brandedPDF, []byte("/Width 7 /Height 9")) {
		t.Fatal("custom branding missing from exported PDF", err)
	}
	call("delete", map[string]any{"id": branded.ID}, nil)
	call("settings.import", map[string]any{"import": map[string]any{"feuerwehrwappen": ""}}, nil)
	var resetEmpty struct {
		Logo string `json:"logo"`
	}
	call("init", map[string]any{}, &resetEmpty)
	if resetEmpty.Logo == "" || resetEmpty.Logo == importedLogo {
		t.Fatal("empty Feuerwehrwappen did not restore the default")
	}
	call("settings.import", map[string]any{"import": map[string]any{"feuerwehrwappen": jsonBadgeData}}, nil)
	call("settings.import", map[string]any{"import": map[string]any{"feuerwehrwappen": nil}}, nil)
	var reset struct {
		Logo string `json:"logo"`
	}
	call("init", map[string]any{}, &reset)
	if reset.Logo == "" || reset.Logo == customLogo {
		t.Fatal("default Feuerwehrwappen not restored")
	}
	for _, typ := range model.Types {
		var r model.Report
		call("new", map[string]any{"type": typ.Key}, &r)
		r.Data["datum"] = "2026-01-01"
		if typ.Key == "sicherheitswache" {
			r.Data.Map("unterschriften")["wachhabender"] = &model.Signature{Paths: []string{"M10 10 L100 50"}, Width: 320, Height: 220, SignedAt: model.Stamp()}
		}
		call("save", map[string]any{"report": r}, nil)
		var got model.Report
		call("get", map[string]any{"id": r.ID}, &got)
		if got.Data.String("datum") != "2026-01-01" {
			t.Fatal("autosave")
		}
		var result map[string]string
		call("export", map[string]any{"id": r.ID, "action": "generate"}, &result)
		pdfBytes, err := os.ReadFile(filepath.Join(root, "export", r.ID, result["filename"]))
		if err != nil || !strings.HasPrefix(string(pdfBytes), "%PDF-") {
			t.Fatalf("PDF: %v", err)
		}
		var c model.Report
		call("duplicate", map[string]any{"id": r.ID}, &c)
		if c.ID == r.ID {
			t.Fatal("duplicate ID")
		}
		call("delete", map[string]any{"id": c.ID}, nil)
	}
	var rs []model.Report
	call("reports", map[string]any{}, &rs)
	if len(rs) != 3 {
		t.Fatal("report count")
	}
	if _, e = os.Stat(filepath.Join(root, "settings.json")); e != nil {
		t.Fatal(e)
	}
	if dst := os.Getenv("FFW_TEST_HTML"); dst != "" {
		if e = os.WriteFile(dst, []byte(a.HTML()), 0600); e != nil {
			t.Fatal(e)
		}
	}
}
