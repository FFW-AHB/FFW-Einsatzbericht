//go:build !android

package tests

import (
	"context"
	"encoding/json"
	"ffw-einsatzbericht/internal/model"
	"ffw-einsatzbericht/internal/store"
	"ffw-einsatzbericht/internal/webapp"
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestCoreDateTimeInputsInBrowser(t *testing.T) {
	firefox, err := exec.LookPath("firefox")
	if err != nil {
		t.Skip("Firefox is required for the native datetime-local browser test")
	}
	root := t.TempDir()
	backend, err := webapp.New(root, resources)
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SaveSettings(model.Settings{Ersteller: "Testperson"}); err != nil {
		t.Fatal(err)
	}
	// Do not make the browser readiness deadline depend on generating the
	// first signing identity; run that one-time startup operation first.
	var init struct{ Error string }
	if err := json.Unmarshal([]byte(backend.Handle(`{"id":1,"method":"init"}`)), &init); err != nil || init.Error != "" {
		t.Fatalf("initializing test backend: %v %s", err, init.Error)
	}
	legacy := model.New("uebung", model.Settings{})
	legacy.Data["beginn"], legacy.Data["ende"] = "23:55", "00:05"
	if err := st.Save(legacy); err != nil {
		t.Fatal(err)
	}
	legacyID, _ := json.Marshal(legacy.ID)
	// Allow only the probe script and local bridge transport in the browser fixture.
	page := strings.NewReplacer("script-src 'unsafe-inline'", "script-src 'unsafe-inline' 'self'", "connect-src 'none'", "connect-src 'self'").Replace(backend.HTML())
	page = strings.Replace(page, "</head>", `<script>
	window.ffwNative = (_, payload) => fetch('/rpc', {method:'POST', body:payload}).then(r => r.json());
	window.addEventListener('error', event => { if (event.message) fetch('/result', {method:'POST', body:event.message}); });
	</script></head>`, 1)
	end := strings.LastIndex(page, "</body>")
	page = page[:end] + `<script src="/probe.js"></script>` + page[end:]
	result := make(chan string, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, page)
	})
	mux.HandleFunc("GET /probe.js", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		io.WriteString(w, "const legacyReportID = "+string(legacyID)+";\n"+coreDateTimeBrowserProbe)
	})
	mux.HandleFunc("POST /rpc", func(w http.ResponseWriter, r *http.Request) {
		payload, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if err != nil {
			http.Error(w, "could not read RPC", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, backend.Handle(string(payload)))
	})
	mux.HandleFunc("POST /result", func(w http.ResponseWriter, r *http.Request) {
		payload, _ := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
		select {
		case result <- string(payload):
		default:
		}
		w.WriteHeader(http.StatusNoContent)
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, firefox, "--headless", "--no-remote", "--profile", t.TempDir(), server.URL)
	cmd.WaitDelay = 2 * time.Second // Firefox subprocesses can hold its output pipes open after cancellation.
	cmd.Env = append(cmd.Environ(), "TZ=Pacific/Honolulu", "MOZ_HEADLESS_WIDTH=1200", "MOZ_HEADLESS_HEIGHT=900")
	type browserExit struct {
		output []byte
		err    error
	}
	exit := make(chan browserExit, 1)
	go func() {
		out, err := cmd.CombinedOutput()
		exit <- browserExit{out, err}
	}()
	select {
	case msg := <-result:
		cancel()
		<-exit
		if msg != "ok" {
			t.Fatal(msg)
		}
	case outcome := <-exit:
		t.Fatalf("Firefox exited before browser assertions completed: %v\n%s", outcome.err, outcome.output)
	case <-ctx.Done():
		outcome := <-exit
		t.Fatalf("timed out waiting for Firefox browser assertions:\n%s", outcome.output)
	}
}

const coreDateTimeBrowserProbe = `
const assert = (ok, message) => { if (!ok) throw new Error(message); };
const equal = (actual, expected, message) => assert(actual === expected, message + ': got ' + JSON.stringify(actual) + ', expected ' + JSON.stringify(expected));
const wait = async (predicate, description) => {
  for (let i = 0; i < 600; i++) {
    if (predicate()) return;
    await new Promise(resolve => setTimeout(resolve, 25));
  }
  throw new Error('Not ready: ' + description + ' (' + document.body.innerText.trim().slice(0, 500) + ')');
};
const setInput = (input, value) => {
  input.value = value;
  equal(input.value, value, 'fixture is a representable native value');
  input.dispatchEvent(new Event('input', {bubbles:true}));
};
const shareButton = () => [...document.querySelectorAll('.footer button')].find(button => button.textContent === 'Bericht teilen');
const confirmShare = () => [...document.querySelectorAll('dialog[open] button')].find(button => button.textContent === 'Abschließen und teilen');
const cancelShare = () => [...document.querySelectorAll('dialog[open] button')].find(button => button.textContent === 'Abbrechen');
const issues = () => [...document.querySelectorAll('#report-finalization-issues li button')];
const editorHost = () => document.querySelector('[data-template-host]');
const buttons = (input, name) => [...input.closest('.template-datetime').querySelectorAll('button')].filter(button => button.textContent === name);
async function checkFreePersonEntry() {
  for (const [type, path] of [['einsatz', 'anwesend'], ['uebung', 'leiter'], ['sicherheitswache', 'posten']]) {
    const report = await rpc('new', {type});
    showEditor(report, 'home');
    const root = editorHost().shadowRoot, slot = root.querySelector('[data-field-path=' + path + ']');
    const page = slot.closest('[data-page]');
    [...root.querySelectorAll('.template-page-tab')][[...root.querySelectorAll('[data-page]')].indexOf(page)].click();
    const name = 'Externe Testperson';
    if (path === 'anwesend') {
      setInput(slot.querySelector('[aria-label="Name für Anwesenheitsliste"]'), name);
      [...slot.querySelectorAll('button')].find(button => button.textContent === 'Person hinzufügen').click();
    } else if (path === 'posten') {
      if (!slot.querySelector('.template-repeater-row')) slot.querySelector('button').click();
      setInput(slot.querySelector('.template-repeater-row input[type=text]'), name);
    } else {
      [...slot.querySelectorAll('button')].find(button => button.textContent.includes('Übungsleiter hinzufügen')).click();
      setInput([...slot.querySelectorAll('input[aria-label="Übungsleiter"]')].pop(), name);
    }
    await flush();
    const saved = (await rpc('get', {id:report.id})).data[path];
    equal(path === 'posten' ? saved[0].name : saved.at(-1), name, type + ' saves a free person name with no roster');
  }
}
async function checkFormLayout() {
  assert(innerWidth >= 800, 'desktop layout probe needs at least 800 CSS px');
  const savedSettings = settings;
  const longName = 'Eine sehr lange Bezeichnung, die bei geringer Breite über mehrere Zeilen umbricht';
  settings = {...settings, fahrzeuge:[longName, 'HLF'], aktive:[longName, 'Testperson']};
  try {
    const report = await rpc('new', {type:'einsatz'});
    showEditor(report, 'home');
    const host = editorHost(), root = host.shadowRoot;
    const group = root.querySelector('[data-group=einsatzdaten]');
    const heading = group.querySelector('h3').getBoundingClientRect();
    const select = root.querySelector('#report-field-einsatzart');
    const inputMetrics = input => [getComputedStyle(input).fontSize, input.getBoundingClientRect().height].join('/');
    const standardMetrics = inputMetrics(select);
    const calendar = root.querySelector('.template-datetime-picker');
    equal(calendar.getBoundingClientRect().height, select.getBoundingClientRect().height, 'native calendar and select have equal outer heights');
    assert(heading.bottom <= select.getBoundingClientRect().top, 'built-in subsection heading is above the first field');
    assert(heading.width > group.clientWidth * .9, 'built-in subsection heading spans every grid column');
    const template = templates.find(item => item.digest === report.template.digest);
    const [lookalike] = templateForms(structuredClone(report), {...template, core:false}, settings, () => {});
    document.body.append(lookalike);
    try { equal(getComputedStyle(lookalike.shadowRoot.querySelector('[data-group=einsatzdaten] > h3')).gridColumnStart, 'auto', 'an imported grid retains its own heading placement'); }
    finally { lookalike.remove(); }

    host.style.width = '320px';
    const checkMetrics = selector => {
      const field = root.querySelector(selector);
      const page = field.closest('[data-page]');
      [...root.querySelectorAll('.template-page-tab')][[...root.querySelectorAll('[data-page]')].indexOf(page)].click();
      const labels = [...field.querySelectorAll('.check')];
      for (let i = 1; i < labels.length; i++) {
        if (labels[i - 1].nextElementSibling !== labels[i]) continue;
        assert(labels[i].getBoundingClientRect().top - labels[i - 1].getBoundingClientRect().bottom >= 12,
          'successive checkbox list entries have checklist-style spacing');
      }
      return labels.map(label => {
        const check = label.querySelector('input[type=checkbox]');
        const rect = check.getBoundingClientRect(), style = getComputedStyle(check);
        assert(rect.width === 22 && rect.height === 22 && style.flexShrink === '0', 'a wrapped label cannot shrink its square checkbox');
        return [getComputedStyle(label).fontSize, getComputedStyle(label).fontWeight].join('/')
      });
    };
    const vehicleMetrics = checkMetrics('[data-field-path=fahrzeuge]');
    const crewMetrics = checkMetrics('[data-field-path=anwesend]');
    assert(vehicleMetrics.length >= 2 && crewMetrics.length >= 2, 'both checklists have entries');
    for (const metrics of [...vehicleMetrics, ...crewMetrics]) equal(metrics, '17px/650', 'vehicle and crew checklist typography matches');

    showSettings();
    const name = document.querySelector('.section-body .field input[type=text]');
    const vehicleSection = [...document.querySelectorAll('details')].find(item => item.querySelector('summary').textContent === 'Fahrzeuge');
    vehicleSection.open = true;
    const listInput = vehicleSection.querySelector('.list-entry input');
    equal(inputMetrics(name), standardMetrics, 'settings and form controls use one height and font size');
    equal(inputMetrics(listInput), standardMetrics, 'settings list inputs match ordinary fields');
    const back = document.querySelector('.topbar .back');
    equal(back.getAttribute('aria-label'), 'Zurück', 'the back button has an accessible name');
    assert(parseFloat(getComputedStyle(back).fontSize) >= 30 && back.getBoundingClientRect().height >= 44, 'back glyph grows without losing its hit height');
    back.focus();
    equal(document.activeElement, back, 'the back button is natively focusable');
    back.click();
    await wait(() => document.querySelector('.hero'), 'back returns from settings to the home page');
  } finally { settings = savedSettings; }
}
async function checkAdvancedInformation() {
  const report = await rpc('new', {type:'einsatz'});
  const previousSecurity = pdfSecurity;
  const simulateFault = () => { pdfSecurity = {...pdfSecurity, signing:{...pdfSecurity.signing, state:'invalid'}} };
  const assertHome = enabled => {
    equal(Boolean(document.querySelector('.tile .sub')), enabled, 'new report tile details');
    equal(Boolean(document.querySelector('.report-card .muted').textContent.includes(' · v')), enabled, 'recent report version');
    equal(document.querySelectorAll('.hero .pdf-security-indicator').length, enabled ? 2 : 0, 'home security icons');
    equal([...document.querySelectorAll('.notice')].some(item => item.textContent.includes('PDF-Signatur')), enabled, 'home signing status notice');
    assert(document.querySelector('.report-card .grow').textContent.includes('Entwurf'), 'report status remains visible');
  };
  try {
    simulateFault();
    await showHome();
    assertHome(false);
    for (const enabled of [true, false]) {
      showSettings();
      const sections = [...document.querySelectorAll('details')];
      equal(sections.at(-1).querySelector('summary').textContent, 'Build-Informationen', 'Build information remains last');
      equal(sections.at(-2).querySelector('summary').textContent, 'Erweiterte Informationen', 'display preference precedes Build information');
      const toggle = sections.at(-2).querySelector('input[type=checkbox]');
      equal(toggle.checked, !enabled, 'checkbox reflects last saved preference');
      toggle.click();
      await flush();
      // Re-read the same persisted settings that app startup uses.
      const init = await rpc('init');
      equal(init.settings.advancedInformation, enabled, 'preference persists through init');
      applyInit(init);
      simulateFault();
      await showHome();
      assertHome(enabled);
      await showList();
      equal(Boolean(document.querySelector('.report-card .muted').textContent.includes(' · v')), enabled, 'all-reports card version');
      equal([...document.querySelectorAll('select[aria-label=Berichtstyp] option')].some(option => option.textContent.includes(' · v')), enabled, 'all-reports filter versions');
      showEditor(await rpc('get', {id:report.id}), 'home');
      equal(Boolean(document.querySelector('.header-version')), enabled, 'editor version');
      equal(document.querySelectorAll('.topbar .pdf-security-indicator').length, enabled ? 2 : 0, 'editor security icons');
      await showTemplates();
      assert(document.querySelector('.template-order-list').textContent.includes('Version ' + report.template.version), 'template management always shows versions');
    }
  } finally { pdfSecurity = previousSecurity; }
}
(async () => {
  await wait(() => document.querySelector('.hero') && Array.isArray(templates) && templates.length > 0, 'startup');
  await checkAdvancedInformation();
  await checkFormLayout();
  for (const [type, labels] of [
    ['einsatz', ['Einsatzbeginn', 'Einsatzende']],
    ['uebung', ['Übungsbeginn', 'Übungsende']],
    ['sicherheitswache', ['Veranstaltungsbeginn', 'Veranstaltungsende', 'Dienstantritt', 'Dienstende']],
  ]) {
    const report = await rpc('new', {type});
    showEditor(report, 'home');
    const host = editorHost(), shadow = host.shadowRoot;
    const inputs = [...shadow.querySelectorAll('input[type=datetime-local]')];
    equal(inputs.length, labels.length, type + ' paired input count');
    for (const [index, input] of inputs.entries()) {
      equal(input.labels[0]?.textContent, labels[index], 'accessible endpoint label');
      equal(buttons(input, 'Jetzt').length, 1, 'one combined Jetzt action');
      equal(buttons(input, 'Leeren').length, 1, 'one combined Leeren action');
      assert(!input.closest('.template-datetime').querySelector("input[type=date]"), "no separate date editor");
    }
    host.style.width = '320px';
    for (const tab of shadow.querySelectorAll('.template-page-tab')) {
      tab.click();
      for (const row of shadow.querySelectorAll('[data-page]:not([hidden]) .stepper-row')) {
        const [minus, number, plus] = [...row.children].map(node => node.getBoundingClientRect());
        equal(minus.top, number.top, 'minus and number stay on the same row');
        equal(plus.top, number.top, 'plus and number stay on the same row');
        assert(minus.right < number.left && number.right < plus.left && number.width > 0, 'stepper order is minus, input, plus');
        assert(plus.right <= row.getBoundingClientRect().right, 'stepper fits its row');
      }
      for (const input of inputs.filter(item => !item.closest('[data-page]').hidden)) {
        const bounds = input.getBoundingClientRect(), group = input.closest('[data-group]');
        const right = group.getBoundingClientRect().right - parseFloat(getComputedStyle(group).paddingRight);
        assert(bounds.width > 0 && bounds.right <= right, type + ' datetime fits the narrow group');
      }
    }
    host.style.removeProperty('width');
    shadow.querySelector('.template-page-tab').click();
    if (type === 'einsatz') {
      equal(shadow.querySelector('input[id="report-field-intern.datumBericht"]').type, 'date', 'independent date remains native');
      const material = shadow.querySelector('[data-group=geraete]');
      const tab = [...shadow.querySelectorAll('.template-page-tab')].find(item => item.textContent.includes('Mittel'));
      tab.click();
      equal([...material.querySelector('.quantity-list-line').children].map(node => node.textContent).join('/'), 'Gerät/Anzahl/Min.', 'one shared material column header');
      const row = material.querySelector('[data-field-path="geraete.atemschutz.anzahl"]').closest('.quantity-list-line');
      equal(row.querySelectorAll('.quantity-list-name').length, 1, 'one visible device name');
      const [minus, plus] = row.querySelectorAll('button');
      const count = row.querySelector('input[type=number]'), minutes = row.querySelector('input[inputmode=numeric][type=text]');
      const minuteSlot = minutes.closest('[data-field-path]');
      assert(minuteSlot.hidden && count.placeholder === '0', 'blank counts show zero, durations are initially hidden');
      plus.click();
      equal(count.value, '1', 'increment opens duration');
      assert(!minuteSlot.hidden && minutes.getBoundingClientRect().right <= row.getBoundingClientRect().right, 'minute input fits narrow row');
      minus.click();
      assert(minuteSlot.hidden, 'returning to zero hides an empty duration');
      setInput(count, '2');
      assert(!minuteSlot.hidden, 'typing a positive count also opens duration');
      setInput(count, '1');
      minutes.value = '15'; minutes.dispatchEvent(new Event('input'));
      minus.click();
      assert(!minuteSlot.hidden && minutes.value === '15', 'existing duration survives zero and remains editable');
      await flush();
      const saved = await rpc('get', {id:report.id});
      equal(saved.data.geraete.atemschutz.zeit, '15', 'duration persists at its original path');
      minutes.value = ''; minutes.dispatchEvent(new Event('input'));
      assert(minuteSlot.hidden, 'clearing a retained duration restores the dash');
    } else if (type === 'sicherheitswache') {
      equal(shadow.querySelector('#report-field-kontrolleVon').type, 'time', 'independent time remains native');
      assert(!inputs[0].required && inputs[0].getAttribute('aria-invalid') === 'false', 'empty optional event start is valid');
      for (const invalidDate of ['2026-02-30', ['2026-03-02']]) {
        report.data.beginnVeranstaltungDatum = invalidDate;
        await rpc('save', {report});
        showEditor(await rpc('get', {id:report.id}), 'home');
        const eventStart = editorHost().shadowRoot.querySelector('input[type=datetime-local]');
        equal(eventStart.getAttribute('aria-invalid'), 'true', 'invalid stored date is marked even without a clock value');
      }
      const currentShadow = editorHost().shadowRoot;
      const signaturePaths = ['kontrolle', 'wachhabender', 'betreiber'];
      const signatureSlot = key => currentShadow.querySelector('[data-field-path="unterschriften.' + key + '"]');
      for (const key of signaturePaths) equal(signatureSlot(key).dataset.invalid, 'true', 'missing signature is marked: ' + key);
      equal((await rpc('report.issues', {id:report.id})).issues.filter(issue => issue.path.startsWith('unterschriften.')).length,
        3, 'all missing signatures are listed by the backend');
      const addPost = () => [...currentShadow.querySelectorAll('[data-field-path=posten] button')].find(button => button.textContent.includes('Posten hinzufügen')).click();
      addPost();
      addPost();
      shareButton().click();
      await wait(confirmShare, 'repeater validation issues');
      const signatureIssue = issues().find(item => item.textContent.includes('Unterschrift Kontrolle'));
      assert(signatureIssue, 'share dialog lists the missing control signature');
      signatureIssue.click();
      assert(!signatureSlot('kontrolle').closest('[data-page]').hidden, 'the control signature issue opens its page');
      await wait(() => !sharePending, 'the previous share attempt completes');
      for (const key of signaturePaths) {
        signatureSlot(key).querySelector('button').click();
        await wait(() => document.querySelector('dialog[open]'), 'signature dialog');
        const dialog = document.querySelector('dialog[open]');
        const [clear, cancel, apply] = dialog.querySelectorAll('button');
        const canvas = dialog.querySelector('canvas').getBoundingClientRect();
        const clearRect = clear.getBoundingClientRect(), cancelRect = cancel.getBoundingClientRect(), applyRect = apply.getBoundingClientRect();
        assert(clearRect.top - canvas.bottom >= 8, 'spacing between signature canvas and Clear: ' + key);
        assert(cancelRect.top - clearRect.bottom >= 8, 'spacing between Clear and actions: ' + key);
        equal(cancelRect.top, applyRect.top, 'Cancel and Apply stay on the same row');
        cancel.click();
      }
      shareButton().click();
      await wait(confirmShare, 'reopen validation after jumping to the signature');
      const rowIssue = issues().find(item => item.textContent.includes('Zeile 3, Name: Pflichtfeld'));
      assert(rowIssue, 'required issue identifies the exact repeater row');
      rowIssue.click();
      const thirdName = currentShadow.querySelectorAll('.template-repeater-row')[2].querySelector('input[type=text]');
      equal(currentShadow.activeElement, thirdName, 'issue navigation focuses the exact row and column');
      const signed = await rpc('get', {id:report.id});
      signed.data.unterschriften.kontrolle = {paths:['M 10 10 L 20 20'], width:320, height:220, signedAt:new Date().toISOString()};
      await rpc('save', {report:signed});
      showEditor(await rpc('get', {id:report.id}), 'home');
      const signedSlot = editorHost().shadowRoot.querySelector('[data-field-path="unterschriften.kontrolle"]');
      equal(signedSlot.dataset.invalid, 'false', 'a saved control signature clears its highlight');
      const remainingSignatures = (await rpc('report.issues', {id:report.id})).issues.filter(issue => issue.path.startsWith('unterschriften.'));
      equal(remainingSignatures.map(issue => issue.path).join(','), 'unterschriften.wachhabender,unterschriften.betreiber',
        'only the other missing signatures remain in the share warning');
    } else {
      const [start, end] = inputs;
      const dateOnly = report.data.datum;
      equal(start.value, '', 'default date alone cannot be represented as datetime-local');
      const retained = start.closest('.template-datetime').querySelector('.help');
      assert(start.getAttribute('aria-describedby').split(' ').includes(retained.id), 'the saved default date still describes the native input');
      assert(retained.textContent.includes(dateOnly.split('-').reverse().join('.')), 'the default date remains in the accessible description');
      equal(start.closest('.template-datetime').querySelector('.field-error').textContent, '', 'a missing clock does not need inline error text');
      equal(start.getAttribute('aria-invalid'), 'true', 'the native input remains marked invalid');
      // Firefox intentionally runs in a different timezone from Go. For the
      // idle/focus check, model a new report whose default came from that zone.
      const localNow = new Date(), localDay = [localNow.getFullYear(), localNow.getMonth() + 1, localNow.getDate()].map(n => String(n).padStart(2, '0')).join('-');
      const template = templates.find(item => item.digest === report.template.digest);
      const localReport = {...report, createdAt:localNow.toISOString(), data:{...report.data, datum:localDay}};
      const [localHost] = templateForms(localReport, template, settings, () => {});
      document.body.append(localHost);
      try {
        const localStart = localHost.shadowRoot.querySelector('input[type=datetime-local]');
        const localSlot = localStart.closest('.template-datetime'), localHint = localSlot.querySelector('.help');
        assert(!localHint.hidden && localHint.classList.contains('retained-default-date'), 'the default date is present but visually de-emphasized');
        assert(localHint.getBoundingClientRect().width <= 1, 'the default date does not occupy a visible line while idle');
        // Check the synthetic form's idle and accessibility contract here.
        // Focus is exercised below via the actual issue links in the mounted
        // editor, not by focusing controls in this standalone layout fixture.
        assert(localStart.getAttribute('aria-describedby').split(' ').includes(localHint.id),
            'the visually hidden hint is still referenced by the picker');
        assert(localHint.textContent.includes(localDay.split('-').reverse().join('.')),
            'the visually hidden hint retains the correct default date');
      } finally { localHost.remove(); }
      equal(report.data.datum, dateOnly, 'date-only draft is not migrated on open');
      setInput(shadow.querySelector('#report-field-thema'), 'Nachtübung');
      assert(start.required && end.required, 'exercise start and end require a complete date and time');
      assert(shareButton() && !document.body.innerText.includes('Bericht als fertig markieren'), 'sharing is the only finish action');
      shadow.querySelector('.template-next').click();
      shareButton().click();
      await wait(confirmShare, 'finalization with persisted issues');
      const dialog = confirmShare().closest('dialog');
      equal(document.querySelectorAll('dialog[open]').length, 1, 'one irreversible confirmation');
      assert(dialog.textContent.includes('nicht mehr geändert'), 'modal explains irreversible state');
      equal(document.activeElement, cancelShare(), 'cancel initially has focus');
      const timeIssue = issues().find(item => item.textContent.includes('Übungsbeginn'));
      assert(timeIssue, 'modal has a linked issue for the missing start time');
      timeIssue.click();
      assert(!document.querySelector('dialog[open]'), 'activating an issue closes the modal');
      await wait(() => shadow.activeElement === start, 'focus on the exact combined field');
      assert(!start.closest('[data-page]').hidden, 'issue reveals the field page');
      const bounds = start.getBoundingClientRect();
      assert(bounds.top >= document.querySelector('.topbar').getBoundingClientRect().bottom &&
          bounds.bottom <= document.querySelector('.footer').getBoundingClientRect().top, 'focused field is scrolled into the unobscured viewport');
      equal((await rpc('get', {id:report.id})).status, 'entwurf', 'issue navigation does not finalize');
      equal((await rpc('get', {id:report.id})).data.thema, 'Nachtübung', 'edits are flushed before review');
      setInput(start, '2026-03-01T23:55');
      setInput(end, '2026-03-02T00:05');
      equal(end.getAttribute('aria-invalid'), 'false', 'next-day midnight is valid');
      setInput(end, '2026-03-01T00:05');
      equal(end.getAttribute('aria-invalid'), 'true', 'same-day reversal marks the combined endpoint');
      assert(end.closest('.template-datetime').textContent.includes('Das Übungsende darf nicht vor dem Übungsbeginn liegen.'), 'time-path ordering message remains visible');
      assert(end.closest('[data-page]').hidden === false, 'combined endpoint is on a visible editor page');
      assert(shadow.querySelector('.template-page-tab[aria-current=page]').classList.contains('has-errors'), 'page marks endpoint validation error');
      const prev = shadow.querySelector('.template-prev'), next = shadow.querySelector('.template-next');
      equal(prev.textContent, '←', 'previous arrow points left');
      equal(next.textContent, '→', 'next arrow points right');
      equal(prev.getBoundingClientRect().top, next.getBoundingClientRect().top, 'arrows share one row');
      assert(prev.getBoundingClientRect().right < next.getBoundingClientRect().left, 'arrows have a gap');
      next.click();
      equal(getComputedStyle(end.closest('[data-page]')).display, 'none', 'navigation hides the paired field page');
      shareButton().click();
      await wait(confirmShare, 'ordering issue confirmation');
      const ordering = issues().find(item => item.textContent.includes('nicht vor dem Übungsbeginn'));
      assert(ordering, 'the persisted cross-field rule appears in the list');
      ordering.click();
      equal(shadow.activeElement, end, 'clicking the ordering issue focuses the combined end field');
      equal(end.closest('[data-page]').hidden, false, 'clicking the issue returns to the invalid endpoint page');
      setInput(end, '2026-03-02T00:05');
      equal(end.getAttribute('aria-invalid'), 'false', 'complete overnight report clears the field error');
      await flush();
      let saved = await rpc('get', {id:report.id});
      equal(saved.template.digest, report.template.digest, 'saved report remains pinned');
      equal(saved.data.datum, '2026-03-01', 'start date saved to existing data path');
      equal(saved.data.beginn, '23:55', 'start time saved to existing data path');
      equal(saved.data.endeDatum, '2026-03-02', 'end date saved across midnight');
      equal(saved.data.ende, '00:05', 'end time saved across midnight');
      equal(saved.data.beginnDatum, undefined, 'no alternate date path');
      setInput(end, '');
      equal(end.getAttribute('aria-invalid'), 'true', 'native partial editing marks the combined input');
      shareButton().click();
      await wait(confirmShare, 'finalization with incomplete native edit');
      const partialIssue = issues().find(item => item.textContent.includes('Übungsende') && item.textContent.includes('nicht gespeichert'));
      assert(partialIssue, 'incomplete edits are individually linked and explain what will not be saved');
      cancelShare().click();
      equal(end.value, '', 'cancelling preserves the incomplete edit in the editor');
      equal((await rpc('get', {id:report.id})).data.ende, '00:05', 'incomplete edit retains a previously complete timestamp');
      const RealDate = Date;
      const instant = new RealDate('2026-03-03T10:06:00Z'); // Honolulu: 00:06.
      window.Date = class extends RealDate { constructor(...args) { super(...(args.length ? args : [instant.valueOf()])); } };
      try { buttons(end, 'Jetzt')[0].click(); } finally { window.Date = RealDate; }
      equal(end.value, '2026-03-03T00:06', 'Jetzt uses local time, not UTC');
      await flush();
      saved = await rpc('get', {id:report.id});
      equal(saved.data.endeDatum, '2026-03-03', 'Jetzt persists the changed date');
      equal(saved.data.ende, '00:06', 'Jetzt persists the changed clock');
      buttons(end, 'Leeren')[0].click();
      equal(end.value, '', 'combined clear empties native input');
      equal(end.getAttribute('aria-invalid'), 'true', 'required end date remains invalid after clear');
      await flush();
      saved = await rpc('get', {id:report.id});
      equal(saved.data.endeDatum, '', 'combined clear saved the empty end date');
      equal(saved.data.ende, '', 'combined clear saved the empty end time');
      saved.data.ende = '00:05:45';
      await rpc('save', {report:saved});
      showEditor(await rpc('get', {id:report.id}), 'home');
      const partial = [...editorHost().shadowRoot.querySelectorAll('input[type=datetime-local]')][1];
      equal(partial.value, '', 'time alone is not turned into a guessed datetime');
      const timeOnlyHint = partial.closest('.template-datetime').querySelector('.help');
      assert(timeOnlyHint.textContent.includes('00:05:45') && timeOnlyHint.getBoundingClientRect().width > 1, 'time-only value remains visible');
      equal(partial.closest('.template-datetime').querySelector('.field-error').textContent, '', 'a missing date does not need inline error text');
      equal(partial.getAttribute('aria-invalid'), 'true', 'missing date flags the combined control');
      setInput(partial, '');
      await flush();
      equal((await rpc('get', {id:report.id})).data.ende, '00:05:45', 'incomplete native edits do not erase stored time');
      setInput(partial, '2026-03-02T00:05:45');
      await flush();
      saved = await rpc('get', {id:report.id});
      equal(saved.data.ende, '00:05:45', 'completing a partial field can retain stored seconds');
      equal(saved.data.endeDatum, '2026-03-02', 'completing a partial field stores its date');
      shareButton().click();
      await wait(confirmShare, 'finalization without issues');
      equal(issues().length, 0, 'valid saved values need no issue list');
      const enter = new KeyboardEvent('keydown', {key:'Enter', bubbles:true, cancelable:true});
      confirmShare().focus();
      assert(!confirmShare().dispatchEvent(enter), 'Enter is blocked even with confirmation focused');
      confirmShare().dispatchEvent(new KeyboardEvent('keydown', {key:'Escape', bubbles:true, cancelable:true}));
      assert(!document.querySelector('dialog[open]'), 'Escape dismisses without confirming');
      equal((await rpc('get', {id:report.id})).status, 'entwurf', 'Escape leaves the persisted report editable');
      const showModal = HTMLDialogElement.prototype.showModal;
      HTMLDialogElement.prototype.showModal = undefined;
      try {
        shareButton().click();
        await wait(confirmShare, 'iOS fallback finalization dialog');
        assert(confirmShare().closest('dialog').classList.contains('app-dialog-fallback'), 'uses the existing iOS fallback');
        assert(app.hasAttribute('inert'), 'fallback blocks background interaction');
        equal(document.activeElement, cancelShare(), 'fallback starts on cancel');
        cancelShare().click();
        assert(!app.hasAttribute('inert') && !document.querySelector('.app-dialog-backdrop'), 'fallback restores editor interaction');
      } finally { HTMLDialogElement.prototype.showModal = showModal; }
      equal((await rpc('get', {id:report.id})).status, 'entwurf', 'Cancel leaves the persisted report editable');
      let shares = 0, previews = 0;
      let finalizations = 0;
      const native = window.ffwNative;
      window.ffwNative = async (capability, payload) => {
        const request = JSON.parse(payload);
        if (request.method === 'report.finalize') {
          finalizations++;
          equal(request.params.acceptIssues, true, 'explicit confirmation accepts reviewed issues');
          assert(request.params.revision, 'finalization carries the reviewed revision');
        }
        if (request.method !== 'export') return native(capability, payload);
        if (request.params.action === 'print') {
          equal((await rpc('get', {id:report.id})).status, 'entwurf', 'preview does not finalize a draft');
          previews++;
          return {id:request.id, result:{}};
        }
        equal(request.params.action, 'share', 'confirm opens the share path');
        equal((await rpc('get', {id:report.id})).status, 'fertig', 'report is persisted as finished before sharing');
        shares++;
        return {id:request.id, result:{shared:true}};
      };
      try {
        [...document.querySelectorAll('.footer button')].find(button => button.textContent === 'Vorschau / Drucken').click();
        await wait(() => previews === 1, 'draft preview');
        assert(!document.querySelector('dialog[open]'), 'preview does not open finalization');
        equal(finalizations, 0, 'preview does not call finalize');
        shareButton().click();
        await wait(confirmShare, 'initial revision review');
        const externallyChanged = await rpc('get', {id:report.id});
        externallyChanged.data.thema = 'Außerhalb des Editors geändert';
        await rpc('save', {report:externallyChanged});
        confirmShare().click();
        await wait(() => document.getElementById('toast').textContent.includes('seit der Prüfung geändert'), 'stale revision is reported');
        equal((await rpc('get', {id:report.id})).status, 'entwurf', 'stale confirmation leaves the draft unchanged');
        equal(shares, 0, 'stale confirmation does not export');
        equal(finalizations, 1, 'stale confirmation does not retry automatically');
        setInput(editorHost().shadowRoot.querySelector('#report-field-thema'), '');
        setInput(partial, '');
        shareButton().click();
        shareButton().click();
        await wait(confirmShare, 'finalization with invalid draft');
        assert(issues().some(item => item.textContent.includes('Thema')), 'persisted required-field issue is listed');
        assert(issues().some(item => item.textContent.includes('nicht gespeichert')), 'native partial edit is listed alongside persisted issues');
        const proceed = confirmShare();
        proceed.click();
        proceed.click();
        shareButton().click();
        await wait(() => shares === 1 && !sharePending, 'confirmed share');
        equal(finalizations, 2, 'rapid clicks add only one finalize attempt');
        const completed = await rpc('get', {id:report.id});
        equal(completed.data.thema, '', 'confirmed persisted invalid field is not rewritten');
        equal(completed.data.ende, '00:05:45', 'confirmed incomplete edit keeps last saved time');
        const locked = editorHost().shadowRoot;
        assert(locked.querySelector('#report-field-thema').disabled, 'completed report opens read-only');
        assert(!locked.querySelector('.template-next').disabled, 'completed report remains navigable');
        shareButton().click();
        assert(!document.querySelector('dialog[open]'), 'sharing again does not ask to finalize again');
        await wait(() => shares === 2 && !sharePending, 'repeat share');
      } finally { window.ffwNative = native; }
    }
    const imported = {...templates.find(t => t.digest === report.template.digest), core:false};
    const [importHost] = templateForms(structuredClone(report), imported, settings, () => {});
    equal(importHost.shadowRoot.querySelectorAll('input[type=datetime-local]').length, 0, 'matching imported slots are not merged');
    equal(importHost.shadowRoot.querySelectorAll('.quantity-list').length, 0, 'matching imported equipment slots retain their layout');
  }
  const legacy = await rpc('get', {id:legacyReportID});
  equal(legacy.template.version, '1.0.0', 'old fixture is pinned to historical version');
  showEditor(legacy, 'home');
  const historic = editorHost().shadowRoot;
  equal(historic.querySelectorAll('input[type=datetime-local]').length, 0, 'historical version has no combined fields');
  equal(historic.querySelector('#report-field-datum').type, 'date', 'historical date is unchanged');
  const legacyEnd = historic.querySelector('#report-field-ende');
  equal(legacyEnd.value, '00:05', 'historical clock remains independently editable');
  setInput(legacyEnd, '');
  shareButton().click();
  await wait(confirmShare, 'historical independent clock review');
  const legacyEndIssue = issues().find(item => item.textContent.includes('Ende') && item.textContent.includes('nicht gespeichert'));
  assert(legacyEndIssue, 'standalone native time gets an incomplete edit warning');
  legacyEndIssue.click();
  equal(historic.activeElement, legacyEnd, 'standalone warning focuses the exact time input');
  equal((await rpc('get', {id:legacy.id})).data.ende, '00:05', 'standalone incomplete edit retains saved time');
  await checkFreePersonEntry();
})().then(() => 'ok', err => String(err) + '\n' + err.stack)
    .then(body => fetch('/result', {method:'POST', body}));
`
