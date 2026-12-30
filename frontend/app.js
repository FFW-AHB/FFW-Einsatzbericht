'use strict';
document.addEventListener('dragover', e => e.preventDefault());
document.addEventListener('drop', e => e.preventDefault());
let seq = 0, pending = new Map();
window.ffwReply = (raw) => {
  const r = typeof raw === 'string' ? JSON.parse(raw) : raw;
  const p = pending.get(r.id);
  if (!p) return;
  pending.delete(r.id);
  r.error ? p.reject(new Error(r.error)) : p.resolve(r.result)
};
function rpc(method, params = {}) {
  const id = ++seq, payload = JSON.stringify({id, method, params});
  return new Promise((resolve, reject) => {
    pending.set(id, {resolve, reject});
    try {
      if (window.webkit?.messageHandlers?.ffw)
        window.webkit.messageHandlers.ffw.postMessage(payload);
      else if (window.FFWNative)
        window.FFWNative.postMessage(payload);
      else if (window.ffwNative) {
        Promise.resolve(window.ffwNative(window.FFW_CAPABILITY, payload))
            .then(window.ffwReply, e => {
              pending.delete(id);
              reject(e)
            })
      } else
        throw new Error('Lokale Schnittstelle fehlt')
    } catch (e) {
      pending.delete(id);
      reject(e)
    }
  })
}
const app = document.getElementById('app');
let settings, defaults, templates = [], logo = cfg.logo,
    mobile = false, current = null, returnTo = 'home', toastTimer;
let buildInfo;
let pdfSecurity = {encryption: {state: 'unknown'}, signing: {state: 'unknown'}};
let pdfSecurityRevision = 0;
const lockedDialogs = new WeakSet();
const appDialogClosers = new WeakMap();
const fallbackDialogs = [];
let fallbackAppState;
let identityBusy = false;
let pendingSave = null, saveChain = Promise.resolve(), dirty = false, saveFn = null;
let closeReorderView = null, templateMutation = null;
let stopPageTabObserver;
function toast(msg) {
  const n = document.getElementById('toast');
  n.textContent = msg;
  n.hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => n.hidden = true, 4500)
}
function notifyError(e) {
  toast(e?.message || String(e));
  console.error(e)
}
function opts(s) {
  return {
    feuerwehrName: s.feuerwehrName || '', ersteller: s.ersteller || '',
    standardOrt: s.standardOrt || '', pdfZertifikat: s.pdfZertifikat || '',
    pdfEncryptionEnabled: s.pdfEncryptionEnabled !== false,
    pdfSigningEnabled: s.pdfSigningEnabled !== false,
    advancedInformation: s.advancedInformation === true,
    aktive: s.aktive || [], jugend: s.jugend || [],
    fahrzeuge: s.fahrzeuge || []
  }
}
function feuerwehrName() {
  return settings?.feuerwehrName?.trim() || 'Feuerwehr'
}
const securityTitles = {encryption: 'PDF-Verschlüsselung', signing: 'PDF-Signatur'};
function securityStatusText(kind, status) {
  switch (status.state) {
    case 'disabled': return 'Ausgeschaltet';
    case 'valid': return 'Zertifikat ist gültig';
    case 'missing': return kind === 'signing' ? 'Keine Signaturidentität vorhanden' : 'Kein Empfängerzertifikat hinterlegt';
    case 'invalid': return kind === 'signing' ? 'Signaturidentität ist ungültig' : 'Zertifikat kann nicht verwendet werden';
    case 'keyConflict': return 'Signatur- und Empfängerzertifikat verwenden denselben Schlüssel';
    case 'expired': return 'Zertifikat ist abgelaufen';
    case 'notYetValid': return 'Zertifikat ist noch nicht gültig';
    default: return 'Status konnte nicht ermittelt werden';
  }
}
function securityStatusDetails(kind) {
  const status = pdfSecurity[kind];
  const date = value => new Date(value).toLocaleDateString('de-DE');
  return [securityStatusText(kind, status), status.name || status.subject,
    status.notBefore && `Gültig ab: ${date(status.notBefore)}`,
    status.notAfter && `Gültig bis: ${date(status.notAfter)}`,
    status.fingerprint && `Fingerabdruck: ${status.fingerprint}`,
    status.message].filter(Boolean).join(' · ')
}
function indicatorState(kind) {
  const status = pdfSecurity[kind];
  const label = `${securityTitles[kind]}: ${securityStatusText(kind, status)}`;
  return {
    attributes: {'aria-label': label, title: label, 'data-security-state': status.state},
    glyph: kind === 'signing' ? 'draw-pen' : status.state === 'valid' ? 'lock' : 'lock-off'
  }
}
function securityIndicator(kind) {
  const {attributes, glyph} = indicatorState(kind);
  return el('button', {type: 'button', class: 'iconbtn pdf-security-indicator', [`data-pdf-${kind}`]: '',
    'aria-haspopup': 'dialog', ...attributes, onclick: () => showSecurityDetails(kind)}, icon(glyph))
}
function certificateIndicator() { return securityIndicator('encryption') }
function setPDFSecurity(status) {
  pdfSecurityRevision++;
  pdfSecurity = {encryption: status?.encryption || {state: 'unknown'}, signing: status?.signing || {state: 'unknown'}};
  for (const kind of Object.keys(securityTitles)) {
    const {attributes, glyph} = indicatorState(kind);
    for (const indicator of document.querySelectorAll(`[data-pdf-${kind}]`)) {
      for (const [key, value] of Object.entries(attributes)) indicator.setAttribute(key, value);
      indicator.replaceChildren(icon(glyph))
    }
    for (const detail of document.querySelectorAll(`[data-pdf-detail-${kind}]`)) detail.textContent = securityStatusDetails(kind)
  }
}
async function refreshPDFSecurity(afterSave = false) {
  const revision = ++pdfSecurityRevision;
  try {
    const status = await rpc('pdfSecurity.status');
    if (revision === pdfSecurityRevision) setPDFSecurity(status)
  } catch {
    if (afterSave && revision === pdfSecurityRevision) {
      setPDFSecurity(null);
      toast('PDF-Sicherheitsstatus konnte nicht aktualisiert werden.')
    }
  }
}
function applyInit(x) {
  settings = opts(x.settings);
  defaults = opts(x.defaults);
  templates = x.templates || [];
  logo = x.logo || cfg.logo;
  mobile = x.mobile;
  buildInfo = x.buildInfo;
  setPDFSecurity(x.pdfSecurity || {encryption: x.certificate})
}
function closeAppDialog(dialog) {
  const close = appDialogClosers.get(dialog);
  if (close) close();
  else dialog.close()
}
function updateFallbackLayers() {
  const top = fallbackDialogs[fallbackDialogs.length - 1];
  for (const layer of fallbackDialogs) {
    if (layer === top) {
      layer.removeAttribute('inert');
      layer.removeAttribute('aria-hidden')
    } else {
      layer.setAttribute('inert', '');
      layer.setAttribute('aria-hidden', 'true')
    }
  }
}
function openAppDialog(dialog, focus, onClose = () => {}) {
  const previous = document.activeElement;
  const native = typeof dialog.showModal === 'function';
  let backdrop, finished = false;
  const keepFocus = event => {
    if (fallbackDialogs[fallbackDialogs.length - 1] === dialog && !dialog.contains(event.target))
      (focus?.disabled ? dialog : focus || dialog).focus()
  };
  const finish = () => {
    if (finished) return;
    finished = true;
    let restoreFocus = previous;
    dialog.remove();
    if (backdrop) {
      document.removeEventListener('focusin', keepFocus);
      backdrop.remove();
      const index = fallbackDialogs.indexOf(dialog);
      const wasTop = index === fallbackDialogs.length - 1;
      fallbackDialogs.splice(index, 1);
      updateFallbackLayers();
      if (!fallbackDialogs.length) {
        const {ariaHidden, inert, origin} = fallbackAppState;
        if (!inert) app.removeAttribute('inert');
        if (ariaHidden === null) app.removeAttribute('aria-hidden');
        else app.setAttribute('aria-hidden', ariaHidden);
        if (!restoreFocus?.isConnected) restoreFocus = origin;
        fallbackAppState = null
      } else if (!wasTop) restoreFocus = null
    }
    if (restoreFocus?.isConnected) restoreFocus.focus();
    onClose()
  };
  const close = () => {
    if (lockedDialogs.has(dialog) || finished) return;
    if (native) dialog.close();
    else dialog.removeAttribute('open');
    finish()
  };
  appDialogClosers.set(dialog, close);
  dialog.addEventListener('keydown', event => {
    if (event.key === 'Escape') {
      event.preventDefault();
      close()
    }
  });
  document.body.append(dialog);
  if (native) {
    dialog.addEventListener('cancel', event => { event.preventDefault(); close() });
    dialog.addEventListener('close', () => {
      // Some engines issue a non-cancelable close request without user activation.
      if (lockedDialogs.has(dialog)) {
        dialog.showModal();
        focus?.focus()
      } else finish()
    });
    dialog.showModal()
  } else {
    // WKWebView before iOS 15.4 has no showModal().
    backdrop = el('div', {class: 'app-dialog-backdrop', 'aria-hidden': 'true'});
    document.body.append(backdrop);
    dialog.classList.add('app-dialog-fallback');
    dialog.setAttribute('role', 'dialog');
    dialog.setAttribute('tabindex', '-1');
    dialog.setAttribute('open', '');
    if (!fallbackDialogs.length)
      fallbackAppState = {ariaHidden: app.getAttribute('aria-hidden'), inert: app.hasAttribute('inert'), origin: previous};
    fallbackDialogs.push(dialog);
    updateFallbackLayers();
    app.setAttribute('inert', '');
    app.setAttribute('aria-hidden', 'true');
    document.addEventListener('focusin', keepFocus);
    dialog.addEventListener('keydown', event => {
      if (event.key === 'Tab') {
        const fields = Array.from(dialog.querySelectorAll('button:not(:disabled), input:not(:disabled)'));
        const edge = event.shiftKey ? fields[0] : fields[fields.length - 1];
        if (!edge || document.activeElement === edge || !fields.includes(document.activeElement)) {
          event.preventDefault();
          (event.shiftKey ? fields[fields.length - 1] : fields[0])?.focus()
        }
      }
    })
  }
  dialog.setAttribute('aria-modal', 'true');
  focus?.focus()
}
function showSecurityDetails(kind) {
  const close = button('Schließen', () => closeAppDialog(dialog), 'full');
  const dialog = el('dialog', {class: 'app-dialog', 'aria-label': securityTitles[kind]},
      el('h2', {}, securityTitles[kind]), el('p', {class: 'security-detail'}, securityStatusDetails(kind)), close);
  openAppDialog(dialog, close)
}
function requireIdentity() {
  return new Promise(resolve => {
    let pending = false;
    const name = el('input', {type: 'text', required: true, autocomplete: 'name'});
    const feedback = el('p', {class: 'validation-error', role: 'alert'});
    const submit = el('button', {type: 'submit', class: 'primary full'}, 'Weiter');
    const form = el('form', {novalidate: true}, stack(label('Mein Name', name), feedback, submit));
    const dialog = el('dialog', {class: 'app-dialog', closedby: 'none', 'aria-labelledby': 'identity-setup-title'},
        el('h2', {id: 'identity-setup-title'}, 'Wie heißt du?'),
        help('Dein Name wird in neue Berichte übernommen. Die App richtet damit auch deine PDF-Signatur ein.'), form);
    name.addEventListener('input', () => { name.removeAttribute('aria-invalid'); feedback.textContent = '' });
    form.addEventListener('submit', async event => {
      event.preventDefault();
      if (pending) return;
      const value = name.value.trim();
      if (!value) {
        name.setAttribute('aria-invalid', 'true');
        feedback.textContent = 'Bitte gib deinen Namen ein.';
        name.focus();
        return
      }
      feedback.textContent = '';
      name.removeAttribute('aria-invalid');
      pending = name.disabled = submit.disabled = true;
      try {
        const result = await rpc('identity.setup', {name: value});
        if (result.needsName) throw new Error('Der Name wurde nicht gespeichert.');
        applyInit(result);
        lockedDialogs.delete(dialog);
        closeAppDialog(dialog)
      } catch (e) {
        feedback.textContent = e.message;
        pending = name.disabled = submit.disabled = false;
        name.focus()
      }
    });
    lockedDialogs.add(dialog);
    app.hidden = true;
    openAppDialog(dialog, name, () => { app.hidden = false; resolve() })
  })
}
function queueSave(fn) {
  saveFn = fn;
  dirty = true;
  clearTimeout(pendingSave);
  pendingSave = setTimeout(() => flush().catch(notifyError), 250)
}
async function flush() {
  clearTimeout(pendingSave);
  pendingSave = null;
  if (dirty && saveFn) {
    dirty = false;
    const task = saveFn();
    saveChain = saveChain.catch(() => {}).then(task).catch(e => {
      dirty = true;
      throw e
    })
  }
  return saveChain
}
window.FFWFlush = () => flush().catch(notifyError);
document.addEventListener('visibilitychange', () => {
  if (document.hidden) window.FFWFlush()
});
window.addEventListener('pagehide', window.FFWFlush);
let backNavigationPending = false;
const backButton = () => app.querySelector('.topbar .back');
async function goBack(target) {
  if (backNavigationPending) return;
  backNavigationPending = true;
  try {
    await nav(target)
  } finally {
    backNavigationPending = false
  }
}
window.FFWBack = () => {
  if (backNavigationPending) return true;
  const dialogs = document.querySelectorAll('dialog[open]');
  if (dialogs.length) {
    const top = dialogs[dialogs.length - 1];
    if (!lockedDialogs.has(top)) closeAppDialog(top);
    return true
  }
  const back = backButton();
  if (!back) return false;
  back.click();
  return true
};
// Let Android handle the root gesture itself unless a dialog is open there.
if (typeof window.FFWNative?.setBackEnabled === 'function') {
  let published;
  const publishBackState = () => {
    const enabled = !!(backButton() || document.querySelector('dialog[open]'));
    if (enabled === published) return;
    window.FFWNative.setBackEnabled(enabled);
    published = enabled
  };
  new MutationObserver(publishBackState).observe(document.body, {
    childList: true, subtree: true, attributes: true, attributeFilter: ['open']
  });
  publishBackState()
}
async function nav(target) {
  try {
    // A debounce may append another save while navigation awaits an older one.
    let saving;
    do {
      const pending = flush();
      saving = saveChain;
      await pending
    } while (dirty || saving !== saveChain);
    saveFn = null;
    current = null;
    dirty = false;
    if (target === 'settings') return showSettings();
    if (target === 'templates') return showTemplates();
    if (target === 'list') return showList();
    return showHome()
  } catch (e) {
    notifyError(e)
  }
}
const templateRef = template => ({id: template.id, version: template.version, digest: template.digest});
const reportTemplate = report => templates.find(template => report.template && template.id === report.template.id && template.version === report.template.version && template.digest === report.template.digest);
const typeInfo = t => {
  const core = cfg.types.find(x => x.Key === t);
  if (core) return core;
  const template = templates.find(x => x.id === t);
  return template ? {Title: template.name, Short: template.name, Description: template.description || ''} : {Title: t, Short: t}
};
const typeIcon = t =>
    ({einsatz: 'fire-truck', sicherheitswache: 'shield-check', uebung: 'school'}[t] ||
     'clipboard-text-outline');
function templateIconNode(template, fallbackType) {
  const asset = template?.iconAsset, encoded = asset && template.assets?.[asset];
  if (encoded) {
    const mime = /\.png$/i.test(asset) ? 'image/png' : 'image/jpeg';
    return el('img', {class: 'template-icon', src: `data:${mime};base64,${encoded}`, alt: ''})
  }
  return icon(typeIcon(template?.legacyType || fallbackType || template?.id))
}
const templateIconTile = (template, red = false, fallbackType = '') =>
    el('span', {class: 'icon-tile' + (red ? ' red' : '')}, templateIconNode(template, fallbackType));
const displayDate = s =>
    /^\d{4}-\d{2}-\d{2}$/.test(s || '') ? s.split('-').reverse().join('.') : s || '';
const reportStatusLabel = status => status === 'fertig' ? 'Fertig' : 'Entwurf';
function mount(header, body, footer) {
  stopPageTabObserver?.();
  stopPageTabObserver = null;
  closeReorderView?.();
  closeReorderView = null;
  app.replaceChildren(header, body, ...(footer ? [footer] : []));
  window.scrollTo(0, 0)
}
function header(title, back = 'home', template = null) {
  const detailed = settings?.advancedInformation === true;
  return el(
      'header', {class: template ? 'topbar template-topbar' : 'topbar'},
      el('button', {type: 'button', class: 'iconbtn back', 'aria-label': 'Zurück', onclick: () => goBack(back)}, '‹'),
      template ? el('span', {class: 'template-header-icon', 'aria-hidden': 'true'}, templateIconNode(template)) : null,
      el('div', {class: 'header-title'}, el('h1', {}, title),
          template && detailed ? el('small', {class: 'header-version', 'aria-label': `Version ${template.version}`}, `v${template.version}`) : null),
      detailed ? el('div', {class: 'header-actions'}, certificateIndicator(), securityIndicator('signing')) : null)
}
const body = cls => el('div', {class: 'content ' + (cls || '')});
const draftFirst = (a, b) => Number(a.status === 'fertig') - Number(b.status === 'fertig');
function reportCard(r, back) {
  const name = r.template?.name || typeInfo(r.type).Title;
  const missing = !!r.templateMissing;
  const template = reportTemplate(r);
  return el(
      'div', {class: 'card report-card' + (r.status === 'fertig' ? ' report-finished' : '') + (missing ? ' template-missing' : '')},
      templateIconTile(template, false, r.type),
      el('div', {
        class: 'grow',
        role: missing ? null : 'button',
        tabindex: missing ? null : '0',
        onclick: missing ? null : () => openReport(r.id, back),
        onkeydown: missing ? null : e => {
          if (e.key === 'Enter' || e.key === ' ') {
            e.preventDefault();
            openReport(r.id, back)
          }
        }
      },
         el('p', {class: 'muted'}, `${name}${settings?.advancedInformation && r.template?.version ? ` · v${r.template.version}` : ''}`), el('strong', {}, r.title),
         missing ? el('p', {class: 'template-error', role: 'status'}, 'Template fehlt') :
             el('p', {class: 'muted'},
                `${reportStatusLabel(r.status)} · ${displayDate(r.data.datum)} · ${(r.photos || []).length} Foto(s)`)),
      missing ? null : button('⋮', () => actions(r, back), 'iconbtn'))
}
async function showHome() {
  try {
    const previousView = app.firstElementChild;
    if (templateMutation) await templateMutation.catch(() => {});
    if (app.firstElementChild !== previousView) return;
    const reports = await rpc('reports');
    if (app.firstElementChild !== previousView) return;
    const detailed = settings.advancedInformation === true;
    const head = el(
        'header', {class: 'hero'},
        el('img', {class: 'logo', src: logo, alt: 'Feuerwehrwappen'}),
        el('div', {class: 'grow'}, el('small', {}, feuerwehrName()),
           el('h1', {}, 'Feuerwehr Berichte'),
           settings.ersteller ? el('p', {}, 'Ersteller: ' + settings.ersteller) : null),
        el('div', {class: 'header-actions'}, detailed ? certificateIndicator() : null, detailed ? securityIndicator('signing') : null,
           el('button', {class: 'iconbtn', 'aria-label': 'Stammdaten', onclick: () => nav('settings')},
              icon('cog-outline'))));
    const b = body();
    if (!settings.ersteller)
      b.append(el(
          'button', {class: 'notice', onclick: () => nav('settings')}, icon('account-edit-outline'),
          'Tipp: Hinterlege deinen Namen in den Stammdaten, dann wird er automatisch in neue Berichte übernommen.'));
    if (detailed && settings.ersteller && !['disabled', 'valid'].includes(pdfSecurity.signing.state))
      b.append(el('button', {class: 'notice', onclick: () => showSecurityDetails('signing')}, icon('draw-pen'),
          `PDF-Signatur: ${securityStatusText('signing', pdfSecurity.signing)}`));
    b.append(el('h2', {class: 'heading'}, 'Neuer Bericht'));
    for (const template of templates.filter(x => x.active).sort((a, b) => a.order - b.order))
      b.append(
          el('button', {
            class: 'tile',
            onclick: async () => {
              try {
                const r = await rpc('new', {template: templateRef(template)});
                showEditor(r, 'home')
              } catch (e) {
                notifyError(e)
              }
            }
          },
             templateIconTile(template, true),
             el('span', {class: 'grow'}, el('strong', {}, template.name),
                detailed ? el('span', {class: 'sub'}, `Version ${template.version} · ${template.description || ''}`) : null),
             el('span', {class: 'end'}, icon('plus-circle'))));
    b.append(row(
        el('h2', {class: 'heading grow'}, 'Zuletzt bearbeitet'),
        reports.length ? button(`Alle (${reports.length})`, () => nav('list'), 'ghost') : null));
    if (!reports.length)
      b.append(help('Noch keine Berichte vorhanden. Lege oben einen neuen Bericht an.'));
    else
      b.append(...[...reports].sort(draftFirst).slice(0, 5).map(r => reportCard(r, 'home')));
    mount(head, b)
  } catch (e) {
    notifyError(e)
  }
}
async function showList() {
  try {
    let rs = await rpc('reports');
    const b = body(), q = el('input', {class: 'search', placeholder: 'Suchen (Titel, Ort, Datum)'});
    const typ =
        el('select', {class: 'search', 'aria-label': 'Berichtstyp'},
           el('option', {value: ''}, 'Alle Typen'),
           templates.map(t => el('option', {value: t.id}, settings?.advancedInformation ? `${t.name} · v${t.version}` : t.name)));
    const status =
        el('select', {class: 'search', 'aria-label': 'Status'},
           el('option', {value: ''}, 'Alle Status'), el('option', {value: 'entwurf'}, 'Entwürfe'),
           el('option', {value: 'fertig'}, 'Fertig'));
    const results = el('div');
    function render() {
      let s = q.value.toLocaleLowerCase('de');
      results.replaceChildren(
          ...rs
              .filter(
                  r => (!typ.value || r.template?.id === typ.value) &&
                      (!status.value || r.status === status.value) &&
                      `${r.title} ${r.data.ort || ''} ${r.data.datum || ''} ${
                          displayDate(r.data.datum)}`
                          .toLocaleLowerCase('de')
                          .includes(s))
              .sort((a, b) => draftFirst(a, b) || (b.data.datum || '').localeCompare(a.data.datum || ''))
              .map(r => reportCard(r, 'list')));
      if (!results.children.length) results.append(help('Keine passenden Berichte.'))
    }
    q.addEventListener('input', render);
    typ.addEventListener('change', render);
    status.addEventListener('change', render);
    b.append(stack(q, grid(typ, status), results));
    render();
    mount(header('Alle Berichte'), b)
  } catch (e) {
    notifyError(e)
  }
}
async function openReport(id, back, share = false) {
  try {
    await flush();
    const shareReport = showEditor(await rpc('get', {id}), back);
    if (share && typeof shareReport === 'function') await shareReport()
  } catch (e) {
    notifyError(e)
  }
}
function pdfSecurityWarning({warnings = [], encrypted, signed}) {
  return new Promise(resolve => {
    let accepted = false;
    const cancelButton = button('Abbrechen', () => closeAppDialog(dialog));
    const proceed = button('Trotzdem teilen', () => { accepted = true; closeAppDialog(dialog) }, 'primary');
    const dialog = el('dialog', {class: 'app-dialog pdf-security-warning', 'aria-labelledby': 'share-warning-title', 'aria-describedby': 'share-warning-list'},
        el('div', {class: 'warning-symbol', 'aria-hidden': 'true'}, '⚠'),
        el('h2', {id: 'share-warning-title'}, warnings.length ? 'PDF-Schutz beim Teilen eingeschränkt' : 'PDF-Schutz hat sich geändert'),
        el('ul', {id: 'share-warning-list'},
            el('li', {}, `Verschlüsselung: ${encrypted ? 'Ja' : 'Nein'}`),
            el('li', {}, `Digitale Signatur: ${signed ? 'Ja' : 'Nein'}`),
            ...warnings.map(warning => el('li', {}, warning.message))),
        grid(cancelButton, proceed));
    dialog.addEventListener('keydown', event => {
      if (event.key === 'Enter') {
        event.preventDefault();
        event.stopPropagation()
      }
    });
    openAppDialog(dialog, cancelButton, () => resolve(accepted))
  })
}
function confirmReportFinalization(issues, showField) {
  return new Promise(resolve => {
    let accepted = false, target;
    const cancel = button('Abbrechen', () => closeAppDialog(dialog));
    const proceed = button('Abschließen und teilen', () => {
      if (!dialog.hasAttribute('open')) return;
      accepted = true;
      closeAppDialog(dialog)
    }, 'primary');
    // Enter must not confirm an irreversible action; issue links and Cancel
    // still support normal keyboard activation (and Space can activate OK).
    proceed.addEventListener('keydown', event => { if (event.key === 'Enter') event.preventDefault() });
    const list = issues.length ? el('section', {class: 'report-finalization-issues'},
        el('h3', {}, 'Hinweise zum Bericht'),
        el('p', {}, 'Wähle einen Hinweis, um zum Feld zu springen. Du kannst den Bericht trotzdem abschließen.'),
        el('ul', {id: 'report-finalization-issues'}, issues.map(issue => el('li', {},
            issue.path ? button(issue.message, () => { target = issue; closeAppDialog(dialog) }) : issue.message)))) : null;
    const dialog = el('dialog', {class: 'app-dialog', 'aria-labelledby': 'report-finalization-title', 'aria-describedby': 'report-finalization-message'},
        el('h2', {id: 'report-finalization-title'}, 'Bericht abschließen?'),
        el('p', {id: 'report-finalization-message'}, 'Wenn du bestätigst, wird der Bericht abgeschlossen und kann nicht mehr geändert werden – auch wenn du ihn anschließend nicht teilst.'),
        list,
        grid(cancel, proceed));
    openAppDialog(dialog, cancel, () => {
      resolve(accepted);
      if (target) showField(target)
    })
  })
}
let sharePending = false;
async function exportPDF(r, action) {
  const sharing = action === 'share';
  if (sharing && sharePending) return;
  if (sharing) sharePending = true;
  try {
    await flush();
    const params = {id: r.id, action};
    if (!sharing) {
      await rpc('export', params);
      toast('PDF erstellt');
      return
    }
    for (;;) {
      const result = await rpc('export', params);
      if (!result.confirmation) {
        if (result.shared) toast('PDF zum Teilen bereitgestellt');
        return
      }
      void refreshPDFSecurity();
      if (!await pdfSecurityWarning(result)) return;
      params.confirmation = result.confirmation
    }
  } catch (e) {
    notifyError(e)
  } finally {
    if (sharing) sharePending = false
  }
}
function actions(r, back, shareReport = () => r.status === 'fertig' ? exportPDF(r, 'share') : openReport(r.id, back, true)) {
  const title = r.title || typeInfo(r.type).Title;
  const d = el('dialog', {class: 'app-dialog', 'aria-label': title}, el('h2', {}, title));
  const act = (t, fn, cls = '') => button(t, async () => {
    closeAppDialog(d);
    try {
      await fn()
    } catch (e) {
      notifyError(e)
    }
  }, 'full ' + cls);
  const edit = act(r.status === 'fertig' ? 'Ansehen' : 'Bearbeiten', () => openReport(r.id, back));
  d.append(stack(edit,
      act('Bericht teilen', shareReport), act('Duplizieren', async () => {
        await flush();
        showEditor(await rpc('duplicate', {id: r.id}), back)
      }), act('Löschen', async () => {
        if (!confirm('Bericht endgültig löschen?')) return;
        await flush();
        await rpc('delete', {id: r.id});
        await nav(back)
      }, 'danger'), act('Abbrechen', () => {})));
  openAppDialog(d, edit)
}
function pickFile(accept, callback, capture = false) {
  const input = el('input', {type: 'file', accept});
  if (capture) input.setAttribute('capture', 'environment');
  input.addEventListener('change', () => {
    if (input.files[0]) callback(input.files[0]);
    input.remove()
  });
  input.style.display = 'none';
  document.body.append(input);
  input.click()
}
function pickSettingsJSON(callback) {
  // Android's Downloads provider can report JSON as a generic document.
  // Let the importer check the contents instead of filtering by MIME there.
  pickFile(window.FFWNative ? '' : '.json,application/json', callback)
}
function asData(file) {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(reader.result);
    reader.onerror = () => reject(reader.error);
    reader.readAsDataURL(file)
  })
}
function photoTransform(state, bounds, nextScale, fromX = 0, fromY = 0, toX = fromX, toY = fromY) {
  const scale = Math.max(1, Math.min(6, nextScale)), ratio = scale / state.scale;
  const clamp = (value, picture, viewport) => {
    const limit = Math.max(0, (picture * scale - viewport) / 2);
    return limit ? Math.max(-limit, Math.min(limit, value)) : 0
  };
  return {
    scale,
    x: clamp(toX + (state.x - fromX) * ratio, bounds.imageWidth, bounds.width),
    y: clamp(toY + (state.y - fromY) * ratio, bounds.imageHeight, bounds.height)
  }
}
function showPhotoViewer(src, caption, trigger, rotatePhoto) {
  const image = el('img', {alt: caption || 'Berichtsfoto', draggable: 'false'});
  const stage = el('div', {class: 'photo-viewer-stage', tabindex: '0', 'aria-label': 'Foto: Mit Mausrad oder zwei Fingern zoomen und zum Verschieben ziehen'}, image);
  const dialog = el('dialog', {class: 'photo-viewer', 'aria-label': 'Berichtsfoto'});
  const close = button('×', () => dialog.close(), 'photo-viewer-close');
  close.setAttribute('aria-label', 'Fotoansicht schließen');
  dialog.append(stage, close);
  const pointers = new Map();
  let bounds, state = {scale: 1, x: 0, y: 0};
  let finishTriggerFocus;
  const rotate = rotatePhoto && button('↻', async () => {
    if (rotate.disabled) return;
    rotate.disabled = true;
    try {
      const next = await rotatePhoto().finally(() => finishTriggerFocus?.(true));
      if (!next) return;
      state = {scale: 1, x: 0, y: 0};
      image.src = next;
      await flush()
    } catch (e) {
      notifyError(e)
    } finally {
      rotate.disabled = false;
      if (dialog.open && document.activeElement === document.body) rotate.focus({preventScroll: true})
    }
  }, 'photo-viewer-rotate');
  if (rotate) {
    rotate.setAttribute('aria-label', 'Foto um 90° im Uhrzeigersinn drehen');
    rotate.title = 'Foto um 90° im Uhrzeigersinn drehen';
    dialog.append(rotate)
  }
  const update = (scale, ...anchor) => {
    if (!bounds) return;
    state = photoTransform(state, bounds, scale, ...anchor);
    image.style.transform = `translate(-50%, -50%) translate(${state.x}px, ${state.y}px) scale(${state.scale})`
  };
  const fit = () => {
    const width = stage.clientWidth, height = stage.clientHeight;
    if (!width || !height || !image.naturalWidth || !image.naturalHeight) return;
    const fitted = Math.min(width / image.naturalWidth, height / image.naturalHeight);
    bounds = {width, height, imageWidth: image.naturalWidth * fitted, imageHeight: image.naturalHeight * fitted};
    image.style.width = `${bounds.imageWidth}px`;
    image.style.height = `${bounds.imageHeight}px`;
    update(state.scale)
  };
  const point = event => {
    const rect = stage.getBoundingClientRect();
    return {x: event.clientX - rect.left - rect.width / 2, y: event.clientY - rect.top - rect.height / 2}
  };
  stage.addEventListener('wheel', event => {
    event.preventDefault();
    const {x, y} = point(event), unit = event.deltaMode === 1 ? 16 : event.deltaMode === 2 ? stage.clientHeight : 1;
    update(state.scale * Math.exp(-event.deltaY * unit / 400), x, y)
  }, {passive: false});
  stage.addEventListener('pointerdown', event => {
    if (event.button !== 0 || pointers.size >= 2) return;
    pointers.set(event.pointerId, point(event));
    stage.setPointerCapture(event.pointerId)
  });
  stage.addEventListener('pointermove', event => {
    const previous = pointers.get(event.pointerId);
    if (!previous) return;
    const next = point(event);
    pointers.set(event.pointerId, next);
    if (pointers.size === 1) {
      update(state.scale, previous.x, previous.y, next.x, next.y);
      return
    }
    const other = [...pointers].find(([id]) => id !== event.pointerId)[1];
    const oldDistance = Math.hypot(previous.x - other.x, previous.y - other.y);
    if (oldDistance < 1) return;
    const distance = Math.hypot(next.x - other.x, next.y - other.y);
    update(state.scale * distance / oldDistance, (previous.x + other.x) / 2, (previous.y + other.y) / 2,
        (next.x + other.x) / 2, (next.y + other.y) / 2)
  });
  for (const event of ['pointerup', 'pointercancel', 'lostpointercapture']) {
    stage.addEventListener(event, e => pointers.delete(e.pointerId))
  }
  dialog.addEventListener('keydown', event => {
    const pan = {ArrowLeft: [40, 0], ArrowRight: [-40, 0], ArrowUp: [0, 40], ArrowDown: [0, -40]}[event.key];
    if (event.key === '+' || event.key === '=') update(state.scale * 1.25);
    else if (event.key === '-') update(state.scale / 1.25);
    else if (event.key === '0') update(1);
    else if (pan) update(state.scale, 0, 0, ...pan);
    else return;
    event.preventDefault()
  });
  const sizeObserver = new ResizeObserver(fit);
  image.addEventListener('load', fit);
  const removeViewer = () => {
    sizeObserver.disconnect();
    pointers.clear();
    const active = document.activeElement;
    dialog.remove();
    if (!trigger.isConnected || (active !== document.body && active !== document.documentElement &&
        active !== trigger && !dialog.contains(active))) return;
    if (!trigger.disabled) {
      trigger.focus({preventScroll: true});
      return
    }
    // Closing can outpace photo.read; only restore once the thumbnail is usable again.
    const cancel = () => finishTriggerFocus(false);
    finishTriggerFocus = restore => {
      document.removeEventListener('focusin', cancel);
      finishTriggerFocus = undefined;
      if (restore && trigger.isConnected && !trigger.disabled &&
          (document.activeElement === document.body || document.activeElement === document.documentElement)) {
        trigger.focus({preventScroll: true})
      }
    };
    document.addEventListener('focusin', cancel)
  };
  if (typeof dialog.showModal === 'function') {
    dialog.addEventListener('close', removeViewer, {once: true});
    document.body.append(dialog);
    dialog.showModal()
  } else {
    // iOS 15.0–15.3 does not implement modal <dialog>.
    const priorHidden = app.getAttribute('aria-hidden'), priorOverflow = document.body.style.overflow;
    app.setAttribute('aria-hidden', 'true');
    document.body.style.overflow = 'hidden';
    dialog.setAttribute('role', 'dialog');
    dialog.setAttribute('aria-modal', 'true');
    dialog.setAttribute('open', '');
    dialog.close = () => {
      dialog.removeAttribute('open');
      if (priorHidden === null) app.removeAttribute('aria-hidden');
      else app.setAttribute('aria-hidden', priorHidden);
      document.body.style.overflow = priorOverflow;
      removeViewer()
    };
    dialog.addEventListener('keydown', event => {
      if (event.key === 'Escape') dialog.close();
      else if (event.key === 'Tab') {
        const controls = rotate && !rotate.disabled ? [stage, close, rotate] : [stage, close];
        const i = controls.indexOf(document.activeElement);
        controls[(i < 0 ? 1 : (i + (event.shiftKey ? -1 : 1) + controls.length) % controls.length)].focus()
      }
      else return;
      event.preventDefault()
    });
    document.body.append(dialog)
  }
  close.focus({preventScroll: true});
  sizeObserver.observe(stage);
  image.src = src
}
const reportsFinalizing = new WeakSet();
const canEditReport = r => r.status !== 'fertig' && !reportsFinalizing.has(r);
function photos(r, change) {
  r.photos ??= [];
  const box = el('div', {class: 'stack photo-list'});
  function render() {
    box.replaceChildren();
    if (r.photos.length) box.append(el('div', {class: 'photo-columns'},
        el('span', {class: 'label photo-caption-heading'}, 'Bildunterschrift')));
    for (const [index, p] of r.photos.entries()) {
      const number = index + 1;
      const img = el('img', {alt: '', draggable: 'false'});
      const loadPhoto = quarterTurns => rpc('photo.read', {file: p.file, quarterTurns});
      const rotatePhoto = async () => {
        if (current !== r || !canEditReport(r) || !thumbnail.isConnected) return;
        const next = ((p.quarterTurns ?? 0) + 1) % 4;
        thumbnail.disabled = true;
        try {
          const src = await loadPhoto(next);
          if (current !== r || !canEditReport(r) || !thumbnail.isConnected) return;
          p.quarterTurns = next;
          img.src = src;
          change();
          return src
        } finally {
          thumbnail.disabled = false
        }
      };
      const thumbnail = button('', () => showPhotoViewer(img.src, p.caption, thumbnail,
          canEditReport(r) ? rotatePhoto : null), 'photo-thumbnail');
      thumbnail.setAttribute('aria-label', `Foto ${number} groß anzeigen`);
      thumbnail.disabled = true;
      thumbnail.append(img);
      img.addEventListener('load', () => { thumbnail.disabled = false }, {once: true});
      loadPhoto(p.quarterTurns ?? 0).then(x => img.src = x).catch(notifyError);
      const caption = el('textarea', {class: 'photo-caption', value: p.caption ?? '',
        'aria-label': `Bildunterschrift für Foto ${number}`, oninput: event => { p.caption = event.target.value; change() }});
      const remove = button('×', async () => {
        if (!confirm('Foto entfernen?')) return;
        try {
          r.photos = r.photos.filter(x => x.id !== p.id);
          change();
          await flush();
          await rpc('photo.delete', {file: p.file});
          if (canEditReport(r)) render()
        } catch (e) {
          notifyError(e)
        }
      }, 'danger photo-remove');
      remove.setAttribute('aria-label', `Foto ${number} entfernen`);
      box.append(el('div', {class: 'photo-entry'}, thumbnail, caption, remove))
    }
    const add = async (camera) => {
      try {
        if (mobile) {
          let p = await rpc('photo.native', {camera});
          if (p && !canEditReport(r)) await rpc('photo.delete', {file: p.file});
          else if (p) {
            r.photos.push(p);
            change();
            render()
          }
        } else
          pickFile('image/*', async f => {
            try {
              const p = await rpc('photo.import', {data: await asData(f)});
              if (!canEditReport(r)) { await rpc('photo.delete', {file: p.file}); return }
              r.photos.push(p);
              change();
              render()
            } catch (e) {
              notifyError(e)
            }
          }, camera)
      } catch (e) {
        notifyError(e)
      }
    };
    box.append(el('div', {class: 'photo-actions'},
        button('Foto aufnehmen', () => add(true)), button('Aus Galerie / Datei', () => add(false))))
  }
  render();
  return box
}
function pathValue(data, path) {
  return path.split('.').reduce((value, key) => value && value[key], data)
}
function pathOwner(data, path) {
  const parts = path.split('.'), key = parts.pop();
  let owner = data;
  for (const part of parts) owner = owner[part] ??= {};
  return [owner, key]
}
function templateSemanticEmpty(field, value) {
  if (value == null) return true;
  if (field?.type === 'signature') return !Array.isArray(value.paths) || value.paths.length === 0;
  const empty = item => {
    if (item == null) return true;
    if (typeof item === 'string') return item.trim() === '';
    if (typeof item === 'boolean') return !item;
    if (Array.isArray(item)) return item.every(empty);
    if (typeof item === 'object') return Object.values(item).every(empty);
    return false
  };
  return empty(value)
}
function templateCondition(condition, data) {
  if (!condition) return true;
  const value = pathValue(data, condition.path), expected = condition.value;
  switch (condition.op) {
    case 'eq': return templateCompare(value, expected, '==');
    case 'ne': return templateCompare(value, expected, '!=');
    case 'truthy': return !templateSemanticEmpty(null, value);
    case 'falsy': return templateSemanticEmpty(null, value);
    case 'gt': return templateCompare(value, expected, '>');
    case 'gte': return templateCompare(value, expected, '>=');
    case 'lt': return templateCompare(value, expected, '<');
    case 'lte': return templateCompare(value, expected, '<=');
    case 'contains': return templateDisplay(value).includes(templateDisplay(expected));
    default: return false
  }
}
const TEMPLATE_BASE_CSS = `
:host{display:block;color:#17233c;font:inherit;contain:layout paint style}
*,*::before,*::after{box-sizing:border-box}button,input,select,textarea{font:inherit}
button{border:1px solid #c7d0df;border-radius:.65rem;background:#fff;padding:.65rem .85rem;color:#17233c}
button.primary{background:#b91c1c;color:#fff;border-color:#b91c1c}button:disabled{opacity:.45}
input,select,textarea{display:block;width:100%;min-width:0;max-width:100%;border:1px solid #aeb9ca;border-radius:.55rem;padding:.65rem;background:#fff;color:#17233c}
input:not([type=checkbox]),select{height:var(--single-line-height);font-size:var(--single-line-font)}
.template-shell,.template-page,.template-group,.template-period,.field,.stack,.row,.grid,.template-repeater-row{min-width:0;max-width:100%}
.field{grid-template-columns:minmax(0,1fr);overflow-wrap:anywhere}.row>*{min-width:0}.row{flex-wrap:wrap}
:host(.template-form-core) .template-group.template-stack{grid-template-columns:minmax(0,1fr)}
:host(.template-form-core) .template-group.template-grid{grid-template-columns:repeat(auto-fit,minmax(min(100%,15rem),1fr));align-items:start}
:host(.template-form-core) .template-group > h3{grid-column:1/-1}
input[type=date]::-webkit-date-and-time-value,input[type=time]::-webkit-date-and-time-value{min-width:0}
input[type=datetime-local]::-webkit-date-and-time-value{min-width:0}.template-datetime .help{margin:0}
.template-datetime .field-error:empty{display:none}
/* Expose the retained default in the input description and on focus. */
.template-datetime:not(:focus-within) .retained-default-date{position:absolute;width:1px;height:1px;overflow:hidden;clip-path:inset(50%);white-space:nowrap}
/* Keep the visible border independent of the iOS native picker box. */
.stepper-row{display:grid;grid-template-columns:44px minmax(0,1fr) 44px;gap:.45rem;min-width:0}.stepper-row>button{padding:.35rem;min-height:44px}
.quantity-list{grid-column:1/-1;min-width:0;--quantity-columns:minmax(0,1fr) min(8.5rem,47%) min(4.5rem,21%)}
.quantity-list-line{display:grid;grid-template-columns:var(--quantity-columns);gap:.3rem;align-items:center;padding:.35rem 0;border-bottom:1px solid #dfe4ec}
.quantity-list-name{min-width:0;overflow-wrap:anywhere}
.quantity-list-line> :not(:first-child){text-align:center;min-width:0}
.quantity-list .stepper-row{gap:.15rem}
.quantity-list input:not([type=checkbox]){padding-inline:.15rem;text-align:center}
.quantity-list input[type=number]{appearance:textfield;-moz-appearance:textfield}
.quantity-list input[type=number]::-webkit-inner-spin-button,.quantity-list input[type=number]::-webkit-outer-spin-button{-webkit-appearance:none;margin:0}
.quantity-list .field-error:empty{display:none}
.template-datetime-picker{display:grid;grid-template-columns:minmax(0,1fr);height:var(--single-line-height);min-width:0;max-width:100%;overflow:hidden;border:1px solid #aeb9ca;border-radius:.55rem;background:#fff}
.template-datetime-picker:focus-within{outline:2px solid #aeb9ca;outline-offset:1px}
.template-datetime-picker>input:not([type=checkbox]){height:100%;min-height:0;margin:0;padding-inline:0;border:0;border-radius:0;-webkit-appearance:none;appearance:none}
.template-datetime-picker>input::-webkit-date-and-time-value{text-align:center}
.photo-list{--photo-row-size:clamp(48px,14vw,56px)}
.photo-columns,.photo-entry{display:grid;grid-template-columns:var(--photo-row-size) minmax(0,1fr) var(--photo-row-size);gap:.45rem;min-width:0}
.photo-caption-heading{grid-column:2;overflow-wrap:anywhere}
.photo-list .photo-thumbnail,.photo-list .photo-remove,.photo-list textarea.photo-caption{height:var(--photo-row-size);min-height:0}
.photo-thumbnail,.photo-remove{width:100%;min-width:0;padding:0}.photo-thumbnail{display:block;overflow:hidden;cursor:zoom-in}
.photo-thumbnail img{display:block;width:100%;height:100%;object-fit:cover}
.photo-remove{font-size:1.25rem}.photo-list textarea.photo-caption{padding:.35rem .5rem;resize:none;overflow:auto}
.photo-actions{display:flex;flex-wrap:wrap;gap:.45rem}.photo-actions button{overflow-wrap:anywhere;max-width:100%}
[hidden]{display:none!important}
input[aria-invalid="true"],select[aria-invalid="true"],textarea[aria-invalid="true"],[data-field-path][data-invalid="true"]{background-color:#b91c1c18}
.list-entry{display:grid;grid-template-columns:minmax(0,1fr) auto;align-items:center;gap:.5rem}.list-entry input{min-width:0}
.person-suggestions{display:grid;gap:.2rem;margin:0;padding:0;list-style:none}.person-suggestions button{width:100%;min-height:44px;text-align:left;overflow-wrap:anywhere}
textarea{min-height:7rem;resize:vertical}.field{display:grid;gap:.35rem}.label{font-weight:650}
.check{display:flex;gap:.6rem;align-items:flex-start;font-size:var(--checklist-font);font-weight:650;line-height:1.35;overflow-wrap:anywhere}
label.check + label.check{margin-block-start:.8rem}
.check>input[type=checkbox]{width:var(--checkbox-size);height:var(--checkbox-size);flex:none;margin:0;padding:0;accent-color:var(--red)}
.template-tab-strip{display:flex;align-items:stretch;gap:4px;min-width:0;margin-bottom:1rem}
.template-tab-viewport{flex:1;min-width:0;overflow-x:auto;scrollbar-width:none;overscroll-behavior-x:contain}.template-tab-viewport::-webkit-scrollbar{display:none}
.template-page-menu{display:flex;gap:.4rem;width:max-content}.template-page-tab{flex:none;min-height:44px;width:max-content;max-width:min(65vw,18rem);overflow-wrap:anywhere;white-space:normal}
.template-tab-strip .template-scroll-left,.template-tab-strip .template-scroll-right{flex:0 0 24px;padding:0;min-height:44px;font-size:1.35rem;font-weight:700}
.template-page-tab[aria-current="page"]{border-color:#b91c1c;color:#991b1b;font-weight:700}.template-page-tab.has-errors::after{content:" •";color:#b91c1c}
.template-page{display:grid;gap:1rem}.template-group{display:grid;gap:.8rem;border:1px solid #dbe1ea;border-radius:.8rem;padding:1rem}.template-group[hidden],.template-slot[hidden]{display:none}.template-steps{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:.5rem;margin-top:1rem}.template-steps button{min-height:44px;font-size:1.5rem;font-weight:700;line-height:1;padding:.35rem}.field-error{color:#b91c1c;font-size:.86rem}.field-warning .field-error{color:#8a4b08}.row{display:flex;gap:.5rem}.stack{display:grid;gap:.6rem}.template-repeater-row{border:1px solid #dbe1ea;border-radius:.6rem;padding:.7rem;display:grid;gap:.5rem}.photo-grid{display:grid;gap:.7rem}`;
const TEMPLATE_ALLOWED_NODES = new Set(['div', 'section', 'header', 'h2', 'h3', 'p', 'span', 'img']);
const TEMPLATE_ALLOWED_ATTRS = new Set(['class', 'id', 'data-bind', 'data-page', 'data-group', 'data-asset', 'data-i18n', 'aria-label', 'alt']);
function templateSource(field, settings) {
  if (field.source === 'settings.fahrzeuge') return settings.fahrzeuge || [];
  if (field.source === 'settings.persons') return [...(settings.aktive || []), ...(settings.jugend || [])];
  return []
}
function checklistProgressNodes() {
  return [el('span', {class: 'muted', 'data-checklist-count': ''}),
          el('progress', {'aria-label': 'Checklistenfortschritt', 'data-checklist-progress': ''})]
}
function templateHelperNodes(field, includeHeading = true, inlineProgress = true) {
  const text = {
    locationPrompt: 'Kilometerangabe, Bezeichnung, Straße, Landkreis, Bahnkilometer, Koordinaten',
    lagePrompt: 'Lage Eintreffen, Lage n. Erkundung, Lageentwicklung',
    measuresPrompt: 'Einsatzaufträge, Material, Geräte, Wirkung',
    closingPrompt: 'Lage Einsatzende, Übergabe an, Hinweise',
    postenWarning: 'Bei Nichterscheinen eines Postens sofort die Feuerwache/den Kommandanten verständigen.',
    usedItemsPrompt: 'Mengenangabe und Zeitpunkt der Handlung (Akt, Bild usw.)'
  };
  const nodes = includeHeading && field.heading ? [el('div', {class: 'subheading'}, field.heading)] : [];
  for (const helper of field.helpers || []) {
    if (text[helper]) nodes.push(el('p', {class: 'help'}, text[helper]));
    else if (helper === 'checklistProgress' && inlineProgress) nodes.push(...checklistProgressNodes());
    else if (helper === 'incidentInstructions') nodes.push(el('div', {class: 'subheading'}, 'Verhalten bei einem Schadensereignis'), ...(cfg.schadensereignis || []).map((text, index) => el('p', {class: 'help'}, `${index + 1}. ${text}`)));
  }
  return nodes
}
const rosterNames = settings => [...new Set(templateSource({source: 'settings.persons'}, settings).map(name => name.trim()).filter(Boolean))];
const CORE_PERSON_FIELDS = {
  'de.ffw.core.einsatz': ['einsatzleiter', 'beteiligte', 'anwesendZusatz', 'intern.nachbearbeiter'],
  'de.ffw.core.uebung': ['leiter'],
  'de.ffw.core.sicherheitswache': ['wachhabender', 'kontrolleName', 'betreiberName']
};
function personNameSuggestions(input, fieldLabel, names, showLabel = true) {
  const normalize = value => value.toLocaleLowerCase('de-DE').normalize('NFD').replace(/\p{M}/gu, '').replace(/ß/g, 'ss');
  const words = value => normalize(value).match(/[\p{L}\p{N}]+/gu) || [];
  const suggestions = el('ul', {class: 'person-suggestions', hidden: true, 'aria-label': `Namensvorschläge: ${fieldLabel}`});
  const field = el('div', {class: 'field'}, showLabel ? label(fieldLabel, input) : input, suggestions);
  const close = () => { suggestions.hidden = true };
  const render = () => {
    const query = words(input.value);
    const matches = !query.length ? [] : names.filter(name => {
      const parts = words(name);
      return query.every(term => parts.some(part => part.startsWith(term)));
    }).slice(0, 8);
    suggestions.replaceChildren(...matches.map(name => el('li', {}, el('button', {type: 'button',
      onmousedown: event => event.preventDefault(), onclick: () => {
        input.value = name;
        input.dispatchEvent(new Event('input', {bubbles: true}));
        input.focus({preventScroll: true});
        close()
      }}, name))));
    suggestions.hidden = matches.length === 0;
  };
  input.setAttribute('autocomplete', 'off');
  input.addEventListener('input', event => { if (!event.isComposing) render() });
  input.addEventListener('compositionend', render);
  field.addEventListener('focusout', event => { if (!field.contains(event.relatedTarget)) close() });
  field.addEventListener('keydown', event => {
    if (suggestions.hidden) return;
    if (event.key === 'Escape') { event.preventDefault(); input.focus({preventScroll: true}); close() }
    else if (event.key === 'ArrowDown' && event.target === input) { event.preventDefault(); suggestions.querySelector('button').focus() }
  });
  return field
}
function templateRepeater(field, owner, key, change, refresh, names) {
  owner[key] ??= [];
  if (!Array.isArray(owner[key])) owner[key] = [];
  const box = el('div', {class: 'stack'});
  const render = () => {
    box.replaceChildren(el('span', {class: 'label'}, field.label));
    owner[key].forEach((rawRowData, index) => {
      const rowData = rawRowData && typeof rawRowData === 'object' && !Array.isArray(rawRowData) ? rawRowData : (owner[key][index] = {});
      const rowNode = el('div', {class: 'template-repeater-row'});
      for (const column of field.rowFields || []) {
        const input = el(column.type === 'textarea' ? 'textarea' : 'input', {type: column.type === 'textarea' ? null : column.type, value: column.type === 'checkbox' ? null : (rowData[column.path] ?? ''), checked: column.type === 'checkbox' ? !!rowData[column.path] : null, required: !!column.required});
        input.dataset.rowPath = column.path;
        const validate = () => { const invalid = !!column.required && templateSemanticEmpty(column, rowData[column.path]); input.setAttribute('aria-invalid', String(invalid)); return !invalid };
        input.addEventListener(column.type === 'checkbox' ? 'change' : 'input', event => { rowData[column.path] = column.type === 'checkbox' ? event.target.checked : event.target.value; validate(); change(); refresh('change') });
        if (column.type === 'checkbox') {
          rowNode.append(el('label', {class: 'check'}, input, el('span', {class: 'label'}, column.label)))
        } else {
          rowNode.append(names?.length && column.type === 'text' && ['name', 'vermerk'].includes(column.path)
            ? personNameSuggestions(input, column.label, names) : label(column.label, input))
        }
        validate()
      }
      const remove = button('Zeile entfernen', () => { if (owner[key].length <= (field.minRows || 0)) return; owner[key].splice(index, 1); change(); render(); refresh('change') }, 'danger');
      remove.disabled = owner[key].length <= (field.minRows || 0);
      rowNode.append(remove);
      box.append(rowNode)
    });
    const minimumError = el('span', {class: 'field-error', role: 'status'});
    if (owner[key].length < (field.minRows || 0)) minimumError.textContent = `Mindestens ${field.minRows} Zeilen erforderlich`;
    box.setAttribute('data-invalid', String(owner[key].length < (field.minRows || 0)));
    box.append(minimumError, button('+ ' + (field.addLabel || 'Zeile hinzufügen'), () => { const row = {}; for (const column of field.rowFields || []) row[column.path] = column.type === 'checkbox' ? false : ''; owner[key].push(row); change(); render(); refresh('change') }))
  };
  box.templateRowsValid = () => owner[key].length >= (field.minRows || 0) && [...box.querySelectorAll('[aria-invalid="true"]')].length === 0;
  render();
  return box
}
function templateField(field, report, settings, change, refresh, inlineProgress, template) {
  const data = report.data, [owner, key] = pathOwner(data, field.path);
  const helpers = () => templateHelperNodes(field, true, inlineProgress);
  const special = child => { const error = el('span', {class: 'field-error', role: 'status'}), wrapper = el('div', {class: 'field'}, ...helpers(), child, error); wrapper.templateError = error; wrapper.templateField = field; return wrapper };
  const isPersonField = field.source === 'settings.persons' ||
    (template.core && Object.prototype.hasOwnProperty.call(CORE_PERSON_FIELDS, template.id) && CORE_PERSON_FIELDS[template.id].includes(field.path));
  const decoratePerson = input => isPersonField ? personNameSuggestions(input, field.label, rosterNames(settings), false) : input;
  if (field.type === 'list') return special(listEditor(owner, key, field.label, field.addLabel || 'Eintrag hinzufügen', () => { change(); refresh('change') }, undefined, decoratePerson));
  if (field.type === 'signature') return special(signature(owner, key, field.label, () => { change(); refresh('change') }));
  if (field.type === 'photo') return special(photos(report, () => { change(); refresh('change') }));
  if (field.type === 'repeater') {
    const names = template.core && template.id === 'de.ffw.core.sicherheitswache' && field.path === 'posten' ? rosterNames(settings) : null;
    return special(templateRepeater(field, owner, key, change, refresh, names))
  }
  if (field.type === 'attendance' || (field.type === 'multi' && isPersonField)) {
    const picker = attendance(owner, key, settings, () => { change(); refresh('change') });
    return special(field.type === 'multi' ? stack(el('span', {class: 'label'}, field.label), picker) : picker)
  }
  if (field.type === 'multi') return special(el('div', {class: 'field'}, el('span', {class: 'label'}, field.label), multi(owner, key, templateSource(field, settings), () => { change(); refresh('change') })));
  if (field.type === 'stepper') {
    const materialCount = template.core && template.id === 'de.ffw.core.einsatz' && /^geraete\.[^.]+\.anzahl$/.test(field.path);
    return special(step(owner, key, field.label, () => { change(); refresh('change') },
      materialCount ? {...field, min: field.min ?? 0} : field))
  }
  const error = el('span', {class: 'field-error', role: 'status'});
  const calendarField = field.type === 'date' || field.type === 'time';
  let input, editingDateTime = false;
  const changed = event => {
    const control = event.target;
    editingDateTime = calendarField && control.type === field.type && (control.validity.badInput || (!control.value && Boolean(owner[key])));
    if (!editingDateTime) { owner[key] = field.type === 'checkbox' ? control.checked : control.value; change() }
    refresh('change')
  };
  if (field.type === 'textarea') input = el('textarea', {value: owner[key] ?? '', oninput: changed});
  else if (field.type === 'checkbox') input = el('input', {type: 'checkbox', checked: !!owner[key], onchange: changed});
  else if (field.type === 'select') input = el('select', {onchange: changed}, el('option', {value: ''}, 'Bitte auswählen'), (field.options || []).map(option => el('option', {value: option.value}, option.label)));
  else input = el('input', {type: ({number: 'number', date: 'date', time: 'time'}[field.type] || 'text'), value: owner[key] ?? '', oninput: changed});
  for (const [name, value] of Object.entries({pattern: field.pattern, minlength: field.minlength, maxlength: field.maxlength, min: field.min, max: field.max, step: field.step})) if (value !== undefined && value !== '') input.setAttribute(name, String(value));
  if (field.type === 'select') input.value = owner[key] ?? '';
  // Give the label its own node so the explanatory text follows it without
  // becoming part of the input's accessible name.
  const fieldId = `report-field-${field.path}`, description = templateHelperNodes(field, false, inlineProgress);
  input.id = fieldId;
  const heading = field.heading ? el('div', {class: 'subheading'}, field.heading) : null;
  const helpBlock = description.length ? el('div', {id: `report-help-${field.path}`}, description) : null;
  error.id = `report-error-${field.path}`;
  input.setAttribute('aria-describedby', [helpBlock?.id, error.id].filter(Boolean).join(' '));
  const fieldLabel = el('label', {class: 'label', for: fieldId}, field.label);
  const wrapper = field.type === 'checkbox'
    ? el('div', {class: 'field'}, heading, el('div', {class: 'check'}, input, fieldLabel), helpBlock, error)
    : el('div', {class: 'field'}, heading, fieldLabel, helpBlock,
        calendarField ? el('div', {class: 'template-datetime-picker'}, input) : field.type === 'text' ? decoratePerson(input) : input, error);
  if (calendarField) {
    input.addEventListener('change', changed);
    wrapper.templateDateTimePending = () => editingDateTime || input.validity.badInput;
    const setValue = value => { editingDateTime = false; input.value = owner[key] = value; change(); refresh('change') };
    const nowValue = () => {
      const now = new Date(), pad = value => String(value).padStart(2, '0');
      return field.type === 'date' ? `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}` : `${pad(now.getHours())}:${pad(now.getMinutes())}`
    };
    wrapper.append(el('div', {class: 'row'}, button(field.type === 'date' ? 'Heute' : 'Jetzt', () => setValue(nowValue())), button('Leeren', () => setValue(''))))
  }
  if (field.action === 'insertLocation') {
    const locate = button('Aktuellen Standort einfügen', async () => {
      if (locate.disabled) return;
      locate.disabled = true;
      locate.setAttribute('aria-busy', 'true');
      loading.textContent = 'Standort wird ermittelt …';
      try {
        const value = await rpc('location');
        if (value && current === report && canEditReport(report)) { owner[key] = ((owner[key] || '') + '\n' + value).trim(); input.value = owner[key]; change(); refresh('change') }
      } catch (error) {
        if (current === report) notifyError(error)
      } finally {
        locate.disabled = !canEditReport(report);
        locate.removeAttribute('aria-busy');
        loading.textContent = ''
      }
    });
    const loading = el('span', {class: 'help', role: 'status'});
    wrapper.append(locate, loading)
  }
  wrapper.templateInput = input; wrapper.templateError = error; wrapper.templateField = field;
  input.addEventListener('blur', () => refresh('blur'));
  return wrapper
}
function templatePatternValid(field, input) {
  if (!field.pattern || input.value === '') return true;
  try {
    return new RegExp(`^(?:${field.pattern})$`, 'v').test(input.value)
  } catch (_) {
    return false
  }
}
function templateFieldMessage(field, input, patternValid) {
  const v = input.validity;
  if (v.valueMissing) return '';
  if (field.message) return field.message;
  if (v.badInput || v.typeMismatch) return 'Bitte einen gültigen Wert eingeben.';
  if (v.rangeUnderflow || v.rangeOverflow) return 'Der Wert liegt außerhalb des zulässigen Bereichs.';
  if (v.stepMismatch) return 'Bitte einen Wert in der vorgegebenen Schrittweite eingeben.';
  if (v.tooShort || v.tooLong) return 'Die Eingabe hat nicht die erforderliche Länge.';
  if (v.patternMismatch || !patternValid) return 'Die Eingabe entspricht nicht dem erwarteten Format.';
  return 'Ungültige Eingabe.'
}
function templateCompare(left, right, op) {
  const numericPattern = /^[+-]?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)(?:[eE][+-]?[0-9]+)?$/;
  const numericValue = value => typeof value === 'number' && Number.isFinite(value) ? value :
      (typeof value === 'string' && numericPattern.test(value) && Number.isFinite(Number(value)) ? Number(value) : null);
  const an = numericValue(left), bn = numericValue(right), numeric = an !== null && bn !== null,
        a = numeric ? an : templateDisplay(left), b = numeric ? bn : templateDisplay(right);
  return ({'==': a === b, '!=': a !== b, '<': a < b, '<=': a <= b, '>': a > b, '>=': a >= b})[op] || false
}
function templateCalendarValid(value) {
  if (typeof value !== 'string' || value.length !== 10 || !/^\d{4}-\d{2}-\d{2}$/.test(value)) return false;
  const [year, month, day] = value.split('-').map(Number);
  const leap = year % 4 === 0 && (year % 100 !== 0 || year % 400 === 0);
  return day > 0 && day <= [31, leap ? 29 : 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31][month - 1]
}
function templateClockValid(value) {
  return typeof value === 'string' && (value.length === 5 || value.length === 8) && /^(?:[01]\d|2[0-3]):[0-5]\d(?::[0-5]\d)?$/.test(value)
}
function templateRuleFailed(rule, data) {
  const left = pathValue(data, rule.left), right = rule.right ? pathValue(data, rule.right) : rule.rightValue;
  if (rule.kind !== 'dateTimeOrder') return !templateCompare(left, right, rule.op);
  const end = pathValue(data, rule.leftDate), start = pathValue(data, rule.rightDate);
  if (!templateCalendarValid(end) || !templateCalendarValid(start)) return false;
  if (end !== start) return end < start;
  const seconds = value => value.length === 5 ? `${value}:00` : value;
  return templateClockValid(left) && templateClockValid(right) && seconds(left) < seconds(right)
}
function templateDisplay(value) {
  if (value == null) return '';
  if (value === true) return 'Ja';
  if (value === false) return 'Nein';
  if (Array.isArray(value)) return value.map(templateDisplay).join('\n');
  if (typeof value === 'object') return JSON.stringify(value);
  return String(value)
}
const CORE_DATE_TIME_PAIRS = {
  'de.ffw.core.einsatz': {datum: 'beginn', endeDatum: 'ende'},
  'de.ffw.core.uebung': {datum: 'beginn', endeDatum: 'ende'},
  'de.ffw.core.sicherheitswache': {
    beginnVeranstaltungDatum: 'beginnVeranstaltung', endeVeranstaltungDatum: 'endeVeranstaltung',
    datum: 'dienstantritt', endeDatum: 'dienstende'
  }
};
function coreDateTimeFields(source, fields, template) {
  const pairs = template.core && CORE_DATE_TIME_PAIRS[template.id];
  if (!pairs || !source.classList.contains('template-period') || source.children.length !== 2) return null;
  const [date, clock] = [...source.children].map(child => fields.get(child.getAttribute('data-bind')));
  if (date?.type !== 'date' || clock?.type !== 'time' || pairs[date.path] !== clock.path ||
      date.page !== clock.page || date.group !== clock.group) return null;
  // Only fold the plain calendar/clock widgets of the built-in periods. Leave
  // any definition with independent visibility, constraints or actions alone.
  if ([date, clock].some(field => field.visibleWhen || field.pattern || field.min != null || field.max != null ||
      field.minlength != null || field.maxlength != null || field.step != null || field.helpers?.length ||
      field.heading || field.action || field.message || field.severity === 'warning')) return null;
  return [date, clock]
}
function templateDateTime([date, clock], report, change, refresh) {
  const {data} = report;
  const inputId = `report-field-${date.path}`, name = clock.label.replace(/ – Uhrzeit$/, ''),
        retained = el('p', {class: 'help', id: `report-retained-${date.path}`}),
        error = el('span', {class: 'field-error', id: `report-error-${date.path}`, role: 'status'}),
        input = el('input', {id: inputId, type: 'datetime-local', step: 'any', 'aria-describedby': `${retained.id} ${error.id}`});
  // A browser without a native datetime-local control can still edit the two
  // native field types through the ordinary renderer.
  if (input.type !== 'datetime-local') return null;
  const [dateOwner, dateKey] = pathOwner(data, date.path), [clockOwner, clockKey] = pathOwner(data, clock.path);
  const saved = () => [dateOwner[dateKey] ?? '', clockOwner[clockKey] ?? ''];
  const required = field => field.required || (field.requiredWhen && templateCondition(field.requiredWhen, data));
  const pad = value => String(value).padStart(2, '0');
  const localDay = value => `${value.getFullYear()}-${pad(value.getMonth() + 1)}-${pad(value.getDate())}`;
  const [initialDate, initialClock] = saved();
  if (templateCalendarValid(initialDate) && templateClockValid(initialClock)) input.value = `${initialDate}T${initialClock}`;
  let editing = false;
  const update = (day, time) => {
    editing = false;
    if (dateOwner[dateKey] !== day || clockOwner[clockKey] !== time) {
      dateOwner[dateKey] = day;
      clockOwner[clockKey] = time;
      change()
    }
    refresh('change')
  };
  const set = (day, time) => { input.value = templateCalendarValid(day) && templateClockValid(time) ? `${day}T${time}` : ''; update(day, time) };
  const edited = () => {
    const [day, time] = input.value.split('T');
    if (templateCalendarValid(day) && templateClockValid(time) && !input.validity.badInput) update(day, time);
    else {
      // Native controls expose an incomplete calendar/clock edit as an empty
      // string. Do not lose either saved value; Leeren clears both on purpose.
      editing = Boolean(input.value || input.validity.badInput || saved().some(Boolean));
      refresh('change')
    }
  };
  input.addEventListener('input', edited);
  input.addEventListener('change', edited);
  input.addEventListener('blur', () => refresh('blur'));
  const now = button('Jetzt', () => {
    const local = new Date();
    set(localDay(local),
        `${pad(local.getHours())}:${pad(local.getMinutes())}`)
  });
  const clear = button('Leeren', () => set('', ''));
  now.setAttribute('aria-label', `${name}: Jetzt`);
  clear.setAttribute('aria-label', `${name}: Leeren`);

  const slot = el('div', {class: 'field template-datetime', 'data-field-path': date.path, 'data-paired-field-path': clock.path},
    el('label', {class: 'label', for: inputId}, name), el('div', {class: 'template-datetime-picker'}, input), retained, error, el('div', {class: 'row'}, now, clear));
  slot.templateInput = input;
  slot.templateError = error;
  slot.templateDateTimePending = () => editing || input.validity.badInput;
  slot.templateDateTimeRefresh = () => {
    const [day, time] = saved(), pending = slot.templateDateTimePending();
    const noDate = templateSemanticEmpty(date, day), noTime = templateSemanticEmpty(clock, time);
    const needsDate = required(date), needsTime = required(clock);
    const hasValue = Boolean(input.value) && !pending;
    const previous = !hasValue && [!noDate && `Datum: ${displayDate(templateDisplay(day))}`,
      !noTime && `Uhrzeit: ${templateDisplay(time)}`].filter(Boolean).join(' · ');
    retained.textContent = previous ? `Gespeichert – ${previous}` : '';
    retained.hidden = !previous;
    retained.classList.toggle('retained-default-date', report.status === 'entwurf' && !pending && noTime &&
        date.defaultSource === 'today' && day === localDay(new Date(report.createdAt)) && day === localDay(new Date()));
    const badDate = !noDate && !templateCalendarValid(day), badTime = !noTime && !templateClockValid(time);
    const requiredPair = Boolean(needsDate || needsTime || !noDate || !noTime);
    const missing = requiredPair && (noDate || noTime);
    let message = '';
    if (pending) message = 'Bitte Datum und Uhrzeit vollständig eingeben oder den Eintrag leeren.';
    else if (badDate || badTime || (!noDate && !noTime && !hasValue)) message = 'Bitte ein gültiges Datum und eine gültige Uhrzeit eingeben.';
    input.toggleAttribute('required', requiredPair);
    input.setAttribute('aria-invalid', String(missing || Boolean(message)));
    error.textContent = message
  };
  return slot
}
function templateQuantityList(group) {
  const slots = [...group.children].filter(child => child.hasAttribute('data-field-path'));
  if (!slots.length || slots.length % 2) return;
  const pairs = [];
  for (let i = 0; i < slots.length; i += 2) {
    const [count, duration] = [slots[i], slots[i + 1]], field = count.templateField;
    const key = /^geraete\.[^.]+(?=\.anzahl$)/.exec(field.path)?.[0];
    const stepper = count.querySelector('.stepper-row'), input = stepper?.querySelector('input');
    const minutes = duration.templateInput;
    if (!key || field.type !== 'stepper' || duration.dataset.fieldPath !== `${key}.zeit` ||
        !input || duration.templateField.type !== 'text' || !minutes) return;
    pairs.push({count, duration, stepper, input, minutes, name: field.label.replace(/ – Anzahl$/, '')})
  }
  const list = el('div', {class: 'quantity-list'}, el('div', {class: 'quantity-list-line muted', 'aria-hidden': 'true'},
    el('span', {}, 'Gerät'), el('span', {}, 'Anzahl'), el('span', {}, 'Min.')));
  for (const {count, duration, stepper, input, minutes, name} of pairs) {
    const durationCell = el('div'), dash = el('span', {class: 'muted', 'aria-hidden': 'true'}, '–');
    input.setAttribute('aria-label', `${name} – Anzahl`);
    input.setAttribute('inputmode', 'numeric');
    input.placeholder = '0';
    minutes.setAttribute('aria-label', `${name} – Einsatzzeit in Minuten`);
    minutes.setAttribute('inputmode', 'numeric');
    count.querySelector('label').replaceWith(stepper);
    duration.querySelector('label').remove();
    durationCell.append(duration, dash);
    const row = el('div', {class: 'quantity-list-line'}, el('span', {class: 'quantity-list-name'}, name), count, durationCell);
    row.updateQuantityDuration = () => {
      // Do not hide or silently erase any previously recorded duration.
      const visible = Number(input.value) > 0 || minutes.value !== '';
      duration.hidden = !visible;
      dash.hidden = visible;
    };
    list.append(row)
  }
  group.append(list)
}
function rebuildTemplateNode(source, fields, report, settings, change, refresh, template, inlineProgress = true) {
  if (source.nodeType === Node.TEXT_NODE) return document.createTextNode(source.textContent || '');
  if (source.nodeType !== Node.ELEMENT_NODE || !TEMPLATE_ALLOWED_NODES.has(source.localName)) return null;
  const binding = source.getAttribute('data-bind');
  if (binding) { const widget = templateField(fields.get(binding), report, settings, change, refresh, inlineProgress, template); widget.dataset.fieldPath = binding; return widget }
  const node = document.createElement(source.localName);
  for (const attribute of source.attributes) if (TEMPLATE_ALLOWED_ATTRS.has(attribute.name)) node.setAttribute(attribute.name, attribute.value);
  const pair = coreDateTimeFields(source, fields, template);
  if (pair) {
    const widget = templateDateTime(pair, report, change, refresh);
    if (widget) { node.append(widget); return node }
  }
  const asset = source.getAttribute('data-asset');
  if (source.localName === 'img' && asset) {
    const encoded = template.assets?.[asset], mime = /\.png$/i.test(asset) ? 'image/png' : 'image/jpeg';
    if (encoded) node.src = `data:${mime};base64,${encoded}`
  }
  const key = source.getAttribute('data-i18n');
  if (key) {
    const locales = navigator.languages || [navigator.language || 'de'];
    for (const locale of locales) { const catalog = template.translations?.[locale] || template.translations?.[locale.split('-')[0]]; if (catalog?.[key]) { node.textContent = catalog[key]; return node } }
  }
  // Fix the presentation of all pinned built-in versions without changing their digests.
  const checklistHeading = template.core && template.id === 'de.ffw.core.sicherheitswache' &&
      source.getAttribute('data-group') === 'sw_checkliste' && [...source.children].find(child => child.localName === 'h3');
  for (const child of source.childNodes) {
    const safe = rebuildTemplateNode(child, fields, report, settings, change, refresh, template, inlineProgress && !checklistHeading);
    if (safe) node.append(safe);
    if (child === checklistHeading) node.append(el('div', {class: 'field'}, ...checklistProgressNodes()))
  }
  if (template.core && template.id === 'de.ffw.core.einsatz' && source.getAttribute('data-group') === 'geraete') templateQuantityList(node);
  return node
}
function templatePageStrip(tabs) {
  const viewport = el('div', {class: 'template-tab-viewport'}, tabs);
  const scroll = direction => { viewport.scrollLeft += direction * Math.max(1, Math.floor(viewport.clientWidth * .8)); update() };
  const arrow = (side, label, glyph, direction) => el('button', {type: 'button', class: `template-scroll-${side}`,
    'aria-label': label, title: label, hidden: true, disabled: true, onclick: () => scroll(direction)}, glyph);
  const left = arrow('left', 'Seitenleiste nach links scrollen', '‹', -1);
  const right = arrow('right', 'Seitenleiste nach rechts scrollen', '›', 1);
  const strip = el('div', {class: 'template-tab-strip', dir: 'ltr'}, left, viewport, right);
  const update = () => {
    const overflow = tabs.getBoundingClientRect().width > strip.clientWidth + .5;
    left.hidden = right.hidden = !overflow;
    left.disabled = !overflow || viewport.scrollLeft <= 1;
    right.disabled = !overflow || viewport.scrollLeft + viewport.clientWidth >= viewport.scrollWidth - 1;
  };
  const reveal = tab => {
    update();
    if (!tab || !viewport.clientWidth) return;
    const visible = viewport.getBoundingClientRect(), item = tab.getBoundingClientRect();
    if (item.left < visible.left || item.width > visible.width) viewport.scrollLeft += item.left - visible.left;
    else if (item.right > visible.right) viewport.scrollLeft += item.right - visible.right;
    update();
  };
  viewport.addEventListener('scroll', update, {passive: true});
  tabs.addEventListener('focusin', event => reveal(event.target));
  const observe = () => {
    const fit = () => reveal(tabs.querySelector('[aria-current="page"]'));
    const observer = new ResizeObserver(fit);
    observer.observe(strip);
    observer.observe(tabs);
    window.addEventListener('resize', fit);
    fit();
    return () => { observer.disconnect(); window.removeEventListener('resize', fit) }
  };
  return {strip, reveal, observe}
}
function templateForms(report, template, settings, change) {
  const host = el('div', {class: 'template-form' + (template.core ? ' template-form-core' : ''), 'data-template-host': `${template.id}@${template.version}`}), shadow = host.attachShadow({mode: 'open'}), style = el('style', {});
  style.textContent = TEMPLATE_BASE_CSS + '\n' + (template.formCSS || '');
  const shell = el('div', {class: 'template-shell'}), tabs = el('nav', {class: 'template-page-menu', 'aria-label': 'Formularseiten'}), fields = new Map((template.schema.fields || []).map(field => [field.path, field]));
  const pageStrip = templatePageStrip(tabs);
  let active = 0, pages = [], touched = new Set();
  const fieldSlot = path => {
    const escaped = CSS.escape(path);
    return shadow.querySelector(`[data-field-path="${escaped}"], [data-paired-field-path="${escaped}"]`)
  };
  const show = index => {
    active = Math.max(0, Math.min(pages.length - 1, index));
    pages.forEach((page, i) => {
      page.hidden = i !== active;
      // A template's own !important layout rule must not expose another page.
      if (page.hidden) page.style.setProperty('display', 'none', 'important');
      else page.style.removeProperty('display')
    });
    [...tabs.children].forEach((tab, i) => tab.setAttribute('aria-current', i === active ? 'page' : 'false'));
    pageStrip.reveal(tabs.children[active]);
    shell.querySelector('.template-prev').disabled = active === 0;
    shell.querySelector('.template-next').disabled = active === pages.length - 1;
    window.scrollTo(0, 0)
  };
  const refresh = timing => {
    for (const slot of shadow.querySelectorAll('[data-field-path]')) {
      const field = fields.get(slot.dataset.fieldPath), pageID = slot.closest('[data-page]')?.dataset.page,
            group = template.schema.pages.find(item => item.id === pageID)?.groups.find(item => item.id === slot.closest('[data-group]')?.dataset.group),
            visible = (!group?.visibleWhen || templateCondition(group.visibleWhen, report.data)) && (!field.visibleWhen || templateCondition(field.visibleWhen, report.data));
      slot.hidden = !visible;
      if (!visible) { slot.templateInput?.setAttribute('aria-invalid', 'false'); slot.setAttribute('data-invalid', 'false'); if (slot.templateError) slot.templateError.textContent = ''; continue }
      if (slot.templateDateTimeRefresh) { slot.templateDateTimeRefresh(); continue }
      // Match the built-in report check without changing the pinned template.
      const requiredControlSignature = template.core && template.id === 'de.ffw.core.sicherheitswache' &&
          field.type === 'signature' && field.path === 'unterschriften.kontrolle';
      const required = requiredControlSignature || field.required || (field.requiredWhen && templateCondition(field.requiredWhen, report.data));
      const warning = (field.severity || 'error') === 'warning';
      slot.classList.toggle('field-warning', warning);
      if (!slot.templateInput) {
        const value = field.type === 'photo' ? report.photos : pathValue(report.data, field.path), empty = templateSemanticEmpty(field, value);
        const invalid = !!required && empty, shouldShow = timing === 'submit' || field.timing === 'change' || (field.timing || 'blur') === timing;
        slot.setAttribute('data-invalid', String(invalid && !warning));
        slot.setAttribute('data-warning', String(invalid && warning));
        slot.templateError.textContent = invalid && shouldShow ? (field.message || '') : '';
        continue
      }
      slot.templateInput.toggleAttribute('required', !!required);
      const shouldShow = timing === 'submit' || field.timing === 'change' || (field.timing || 'blur') === timing || touched.has(field.path);
      if (timing === 'blur') touched.add(field.path);
      const patternValid = templatePatternValid(field, slot.templateInput);
      const pending = slot.templateDateTimePending?.();
      const valid = slot.templateInput.validity.valid && patternValid && !pending;
      slot.templateInput.setAttribute('aria-invalid', String(!valid && !warning));
      slot.setAttribute('data-warning', String(!valid && warning));
      slot.templateError.textContent = pending ? (field.type === 'date' ? 'Bitte das Datum vollständig eingeben oder den Eintrag leeren.' : 'Bitte die Uhrzeit vollständig eingeben oder den Eintrag leeren.') :
          !valid && shouldShow ? templateFieldMessage(field, slot.templateInput, patternValid) : ''
    }
    for (const group of shadow.querySelectorAll('[data-group]')) { const pageID = group.closest('[data-page]')?.dataset.page, schema = template.schema.pages.find(item => item.id === pageID)?.groups.find(item => item.id === group.dataset.group); group.hidden = !!schema?.visibleWhen && !templateCondition(schema.visibleWhen, report.data) }
    for (const row of shadow.querySelectorAll('.quantity-list-line')) row.updateQuantityDuration?.();
    const checklistFields = (template.schema.fields || []).filter(field => field.path.startsWith('checkliste.'));
    const checklistDone = checklistFields.filter(field => !!pathValue(report.data, field.path)).length;
    for (const count of shadow.querySelectorAll('[data-checklist-count]')) count.textContent = `${checklistDone} von ${checklistFields.length} Punkten erledigt`;
    for (const progress of shadow.querySelectorAll('[data-checklist-progress]')) { progress.max = checklistFields.length; progress.value = checklistDone }
    for (const rule of template.validation.rules || []) {
      if (rule.when && !templateCondition(rule.when, report.data)) continue;
      if ([rule.right, rule.leftDate, rule.rightDate].some(path => path && fieldSlot(path)?.hidden)) continue;
      if (templateRuleFailed(rule, report.data)) {
        const slot = fieldSlot(rule.left), warning = rule.severity === 'warning';
        if (slot && !slot.hidden && !slot.templateDateTimePending?.() && !slot.closest('[data-group]')?.hidden && (timing === 'submit' || rule.timing === 'change' || (rule.timing || 'blur') === timing)) {
          slot.templateError.textContent = rule.message;
          slot.classList.toggle('field-warning', warning);
          if (warning) slot.setAttribute('data-warning', 'true');
          else if (slot.templateInput) slot.templateInput.setAttribute('aria-invalid', 'true');
          else slot.setAttribute('data-invalid', 'true')
        }
      }
    }
    pages.forEach((page, index) => tabs.children[index]?.classList.toggle('has-errors', !!page.querySelector('[aria-invalid="true"], [data-invalid="true"]')))
  };
  const parsed = new DOMParser().parseFromString(`<body>${template.formHTML || ''}</body>`, 'text/html');
  for (const child of parsed.body.childNodes) { const safe = rebuildTemplateNode(child, fields, report, settings, change, refresh, template); if (safe) shell.append(safe) }
  pages = [...shell.querySelectorAll('[data-page]')];
  for (const [index, page] of pages.entries()) {
    const pageSchema = template.schema.pages.find(item => item.id === page.dataset.page);
    tabs.append(button(pageSchema?.title || page.dataset.page, () => show(index), 'template-page-tab'))
  }
  shell.prepend(pageStrip.strip);
  shell.append(el('nav', {class: 'template-steps', 'aria-label': 'Seitennavigation'},
      el('button', {type: 'button', class: 'template-prev', 'aria-label': 'Vorherige Seite', title: 'Vorherige Seite', onclick: () => show(active - 1)}, '←'),
      el('button', {type: 'button', class: 'template-next primary', 'aria-label': 'Nächste Seite', title: 'Nächste Seite', onclick: () => show(active + 1)}, '→')));
  shadow.append(style, shell);
  host.observePageTabs = pageStrip.observe;
  host.templateShowField = ({path, rowIndex, rowPath}) => {
    const slot = fieldSlot(path);
    const index = pages.indexOf(slot?.closest('[data-page]'));
    if (index < 0) return;
    refresh('submit');
    show(index);
    // Persisted shape issues may refer to a conditionally hidden field.
    // Reveal just its group and slot for inspection without rewriting data.
    const group = slot.closest('[data-group]');
    if (group) group.hidden = false;
    slot.hidden = false;
    const row = Number.isInteger(rowIndex) ? slot.querySelectorAll('.template-repeater-row')[rowIndex] : null;
    const region = row || slot;
    const controls = [...region.querySelectorAll('input:not(:disabled):not([type="hidden"]), select:not(:disabled), textarea:not(:disabled), button:not(:disabled)')]
      .filter(control => !control.closest('[hidden]') && control.getClientRects().length);
    const control = (rowPath && controls.find(node => node.dataset.rowPath === rowPath)) || slot.templateInput ||
        controls.find(node => node.getAttribute('aria-invalid') === 'true') ||
        controls.find(node => node.matches('input, select, textarea')) || controls[0] || region;
    if (control === region) region.tabIndex = -1;
    control.focus({preventScroll: true});
    control.scrollIntoView({block: 'center', inline: 'nearest'})
  };
  host.templateDateTimeIssues = () => [...shadow.querySelectorAll('[data-field-path]')]
    .filter(slot => !slot.hidden && !slot.closest('[data-group]')?.hidden && slot.templateDateTimePending?.())
    .map(slot => ({path: slot.dataset.fieldPath,
      message: `${slot.templateInput.labels[0]?.textContent || fields.get(slot.dataset.fieldPath).label}: Die unvollständige Eingabe wird nicht gespeichert. Es bleibt beim zuletzt gespeicherten Wert.`}));
  show(0); refresh('change');
  return [host]
}

function showEditor(r, back) {
  current = r;
  returnTo = back;
  dirty = false;
  saveFn = null;
  const b = body('editor'), title = el('div', {class: 'report-title'}, r.title),
        status = el('span', {class: 'muted'}, reportStatusLabel(r.status) + ' · Gespeichert');
  let reportShareBusy = false;
  const change = () => {
    if (current !== r || !canEditReport(r)) return;
    status.textContent = 'Wird gespeichert…';
    queueSave(() => {
      const snapshot = JSON.parse(JSON.stringify(r));
      return async () => {
        try {
          const x = await rpc('save', {report: snapshot});
          if (current === r) {
            r.title = x.title;
            title.textContent = x.title;
            if (!dirty) status.textContent = x.validation?.length ?
                `${reportStatusLabel(r.status)} · Gespeichert · ${x.validation.length} Eingabefehler` : `${reportStatusLabel(r.status)} · Gespeichert`
          }
        } catch (e) {
          status.textContent = 'Speichern fehlgeschlagen';
          throw e
        }
      }
    })
  };
  const template = reportTemplate(r);
  if (!template) {
    notifyError(new Error('Template fehlt'));
    return nav(back)
  }
  const forms = templateForms(r, template, settings, change);
  const form = forms[0];
  const lockFields = () => {
    const controls = [...form.shadowRoot.querySelectorAll('[data-page] input, [data-page] select, [data-page] textarea, [data-page] button:not(.photo-thumbnail)')].filter(node => !node.disabled || node.hasAttribute('aria-busy'));
    controls.forEach(node => { node.disabled = true });
    return () => controls.forEach(node => { node.disabled = node.hasAttribute('aria-busy') })
  };
  if (r.status === 'fertig') lockFields();
  const share = async () => {
    if (reportShareBusy || current !== r) return;
    reportShareBusy = true;
    let unlock = () => {};
    try {
      if (r.status === 'fertig') return await exportPDF(r, 'share');
      let saving, review;
      do {
        const pending = flush();
        saving = saveChain;
        await pending;
        if (current !== r) return;
        if (dirty || saving !== saveChain) continue;
        review = await rpc('report.issues', {id: r.id});
        if (current !== r) return
      } while (dirty || saving !== saveChain);
      if (!await confirmReportFinalization([...(review.issues || []), ...form.templateDateTimeIssues()], issue => {
        if (current === r) form.templateShowField(issue)
      }) || current !== r) return;
      if (dirty || saving !== saveChain) throw new Error('Der Bericht wurde während der Prüfung geändert. Bitte wähle erneut „Bericht teilen“.');
      reportsFinalizing.add(r);
      unlock = lockFields();
      const finished = await rpc('report.finalize', {id: r.id, acceptIssues: true, revision: review.revision});
      if (current === r) showEditor(finished, back);
      await exportPDF(finished, 'share')
    } catch (e) {
      notifyError(e)
    } finally {
      reportsFinalizing.delete(r);
      if (current === r) unlock();
      reportShareBusy = false
    }
  };
  b.append(
      el('div', {class: 'card row'}, el('div', {class: 'grow'}, title, status),
         button('⋮', () => actions(r, back, share), 'iconbtn')),
      ...forms);
  mount(
      header(template.name, back, template), b,
      el('div', {class: 'footer'}, button('Vorschau / Drucken', () => exportPDF(r, 'print')),
         button('Bericht teilen', share, 'primary')));
  stopPageTabObserver = form.observePageTabs?.();
  return share;
}
function reorderGrip(label, helpID) {
  return el('button', {type: 'button', class: 'reorder-grip', 'aria-label': `${label} verschieben`,
    'aria-describedby': helpID, 'aria-haspopup': 'dialog', 'aria-keyshortcuts': 'ArrowUp ArrowDown', title: 'Reihenfolge ändern'},
    el('span', {'aria-hidden': 'true'}))
}
function openReorderOptions(title, detail, from, count, move, onClose) {
  const step = to => {
    closeAppDialog(dialog);
    move(to)
  };
  const up = button('Nach oben', () => step(from - 1));
  const down = button('Nach unten', () => step(from + 1));
  up.disabled = from === 0;
  down.disabled = from === count - 1;
  const dialog = el('dialog', {class: 'app-dialog', 'aria-labelledby': 'reorder-title'},
      el('h2', {id: 'reorder-title'}, title), el('p', {}, detail),
      el('div', {class: 'grid'}, up, down), button('Abbrechen', () => closeAppDialog(dialog), 'full'));
  openAppDialog(dialog, up.disabled ? down : up, onClose);
  return dialog
}
function installRowReorder(list, head, entries, canMove, move, choose) {
  let drag = null;
  const place = () => {
    const top = drag.y - drag.offset;
    drag.entry.node.style.top = `${top}px`;
    const center = top + drag.height / 2;
    const next = drag.others.findIndex(({node}) => {
      const bounds = node.getBoundingClientRect();
      return center < bounds.top + bounds.height / 2
    });
    const to = next < 0 ? drag.others.length : next;
    if (to !== drag.to) {
      list.insertBefore(drag.slot, drag.others[to]?.node || null);
      drag.to = to
    }
  };
  const autoscroll = () => {
    const top = head.getBoundingClientRect().bottom;
    const bottom = window.innerHeight;
    const edge = Math.min(60, (bottom - top) / 3);
    const distance = drag.y < top + edge ? drag.y - top - edge : Math.max(0, drag.y - bottom + edge);
    if (distance) {
      const before = window.scrollY;
      window.scrollBy(0, Math.sign(distance) * Math.min(18, Math.ceil(Math.abs(distance) / 4)));
      if (window.scrollY !== before) place()
    }
    drag.frame = requestAnimationFrame(autoscroll)
  };
  const finish = (drop = false) => {
    if (!drag) return;
    const {entry, id, slot, frame, events, from, to} = drag;
    drag = null;
    events.abort();
    if (entry.grip.hasPointerCapture(id)) entry.grip.releasePointerCapture(id);
    if (!slot) return;
    cancelAnimationFrame(frame);
    slot.remove();
    entry.node.classList.remove('reorder-dragging');
    for (const property of ['top', 'left', 'width']) entry.node.style.removeProperty(property);
    if (drop && from !== to) move(entry, to)
  };
  const cancel = () => finish();
  const onMove = event => {
    if (drag.id !== event.pointerId) return;
    if (event.pointerType === 'mouse' && !(event.buttons & 1)) return cancel();
    drag.y = event.clientY;
    if (!drag.slot) {
      if (Math.abs(drag.y - drag.start) < 6) return;
      const {entry} = drag, {node} = entry;
      const {top, left, height, width} = node.getBoundingClientRect();
      // Move only the placeholder until drop; moving the real row breaks pointer capture.
      const slot = el('div', {class: 'reorder-drop-slot', 'aria-hidden': 'true'});
      slot.style.height = `${height}px`;
      list.insertBefore(slot, node);
      drag.slot = slot;
      entry.suppressPointerClick = true;
      drag.offset = drag.start - top;
      drag.height = height;
      drag.others = entries.filter(item => item !== entry);
      node.style.left = `${left}px`;
      node.style.width = `${width}px`;
      node.classList.add('reorder-dragging');
      drag.frame = requestAnimationFrame(autoscroll)
    }
    place()
  };
  for (const entry of entries) {
    const {grip} = entry;
    grip.addEventListener('pointerdown', event => {
      if (drag || !event.isPrimary || event.button !== 0) return;
      entry.suppressPointerClick = false;
      if (!canMove() || entries.length < 2) return;
      const {pointerId: id, clientY: y} = event;
      grip.setPointerCapture(id);
      const events = new AbortController(), options = {signal: events.signal};
      const from = entries.indexOf(entry);
      drag = {entry, id, events, start: y, y, from, to: from};
      window.addEventListener('pointerdown', e => { if (e.pointerId !== id) cancel() }, {...options, capture: true});
      window.addEventListener('pointermove', onMove, options);
      // Scroll does not bubble from nested containers; observe it in capture.
      window.addEventListener('scroll', () => { if (drag?.slot) place() }, {...options, capture: true, passive: true});
      window.addEventListener('pointerup', e => {
        if (e.pointerId !== id) return;
        if (drag.slot) { drag.y = e.clientY; place() }
        finish(true)
      }, options);
      const cancelPointer = e => { if (e.pointerId === id) cancel() };
      window.addEventListener('pointercancel', cancelPointer, options);
      grip.addEventListener('lostpointercapture', cancelPointer, options);
      window.addEventListener('keydown', e => {
        if (e.key === 'Escape') { e.preventDefault(); cancel() }
      }, options);
      for (const type of ['blur', 'pagehide', 'resize']) window.addEventListener(type, cancel, options);
      document.addEventListener('visibilitychange', () => { if (document.hidden) cancel() }, options)
    });
    grip.addEventListener('click', event => {
      // A drag can still produce a pointer click; keyboard and AT clicks have detail 0.
      if ((event.detail && entry.suppressPointerClick) || drag || !canMove() || entries.length < 2) return;
      choose(entry)
    });
    grip.addEventListener('contextmenu', event => event.preventDefault());
    grip.addEventListener('keydown', event => {
      if (event.key !== 'ArrowUp' && event.key !== 'ArrowDown') return;
      event.preventDefault();
      if (!drag && canMove()) move(entry, entries.indexOf(entry) + (event.key === 'ArrowUp' ? -1 : 1))
    })
  }
  return cancel
}

async function showTemplates() {
  const b = body('template-management');
  const head = header('Vorlagen verwalten', 'settings');
  const orderHelp = el('p', {class: 'help', id: 'template-order-help'},
      'Zum Sortieren den Griff links ziehen oder antippen. Mit der Tastatur auch direkt über Pfeil hoch und Pfeil runter.');
  const status = el('p', {class: 'reorder-status', role: 'status'});
  const list = el('div', {class: 'template-order-list'});
  const entries = [];
  let cancelDrag, chooser;
  const close = () => {
    cancelDrag?.();
    if (chooser) closeAppDialog(chooser)
  };
  const isCurrent = () => closeReorderView === close;
  mount(head, b);
  closeReorderView = close;
  const updateControls = () => {
    importButton.disabled = !!templateMutation;
    for (const {template, grip, active, remove} of entries) {
      grip.setAttribute('aria-disabled', String(!!templateMutation || entries.length < 2));
      active.disabled = !!templateMutation || !!template.historical;
      remove.disabled = !!templateMutation || !!template.core
    }
  };
  const mutate = async task => {
    if (!isCurrent() || templateMutation) return;
    close();
    const job = Promise.resolve().then(task);
    templateMutation = job;
    updateControls();
    try { return await job }
    catch (e) { if (isCurrent()) notifyError(e) }
    finally {
      templateMutation = null;
      if (isCurrent()) updateControls()
    }
  };
  const importButton = button('Vorlage (.ffwt) importieren', () => pickFile('.ffwt,application/zip', async file => {
    const imported = await mutate(async () => {
      const data = await asData(file);
      if (!isCurrent()) return;
      const added = await rpc('template.import', {data});
      // The registry changed even if the user left management during import.
      templates = [...templates, ...added];
      return true
    });
    if (imported && isCurrent()) {
      toast('Vorlage importiert');
      showTemplates()
    }
  }), 'primary full');
  const move = (entry, to) => {
    const from = entries.indexOf(entry);
    if (from === to || to < 0 || to >= entries.length) return;
    mutate(async () => {
      const {grip, node, template} = entry;
      const others = entries.filter(item => item !== entry);
      // The registry retains hidden versions for pinned reports, so use its
      // indices rather than the visible row indices for the persisted move.
      const registryFrom = templates.indexOf(template);
      const registryTo = templates.indexOf(entries[to].template);
      const place = index => {
        if (!isCurrent()) return;
        const restoreFocus = document.activeElement === grip;
        list.insertBefore(node, others[index]?.node || null);
        if (restoreFocus) {
          grip.focus({preventScroll: true});
          grip.scrollIntoView({block: 'nearest'})
        }
      };
      place(to);
      try {
        await rpc('template.move', {template: templateRef(template), direction: registryTo - registryFrom})
      } catch (e) {
        place(from);
        throw e
      }
      entries.splice(from, 1);
      entries.splice(to, 0, entry);
      templates.splice(registryFrom, 1);
      templates.splice(registryTo, 0, template);
      templates.forEach((item, order) => { item.order = order });
      if (isCurrent()) status.textContent = `${template.name}, Version ${template.version}: Position ${to + 1} von ${entries.length}.`
    })
  };
  const choose = entry => {
    if (chooser) return;
    const from = entries.indexOf(entry);
    chooser = openReorderOptions(`${entry.template.name} verschieben`,
        `Version ${entry.template.version} · Position ${from + 1} von ${entries.length}`,
        from, entries.length, to => move(entry, to), () => {
          chooser = null;
          if (isCurrent()) entry.grip.focus({preventScroll: true})
        })
  };
  try {
    if (templateMutation) await templateMutation.catch(() => {});
    if (!isCurrent()) return;
    const initialized = await rpc('init');
    if (!isCurrent()) return;
    templates = (initialized.templates || []).sort((a, b) => a.order - b.order);
    b.append(help('Vorlagen werden vollständig lokal geprüft und gespeichert. Aktive Versionen erscheinen in der festgelegten Reihenfolge auf der Startseite.'),
        importButton, orderHelp, list, status);
    for (const template of templates) {
      if (template.core && template.historical && template.version === '1.0.0') continue;
      const label = `${template.name}, Version ${template.version}`;
      const grip = reorderGrip(label, orderHelp.id);
      const active = el('input', {type: 'checkbox', checked: template.active, 'aria-label': `${label} aktiv`, onchange: async () => {
        const checked = active.checked;
        await mutate(async () => {
          await rpc('template.active', {template: templateRef(template), active: checked});
          template.active = checked
        });
        active.checked = template.active
      }});
      if (template.historical) active.title = 'Nur für bestehende Berichte';
      const deleteHint = template.core ? 'Mitgelieferte Vorlagen können nicht gelöscht werden' : 'Vorlagenversion löschen';
      const remove = el('button', {type: 'button', class: 'iconbtn danger template-delete', title: deleteHint,
        'aria-label': template.core ? `${label}: ${deleteHint}` : `${label} löschen`, onclick: async () => {
          if (remove.disabled || template.core) return;
          const deleted = await mutate(async () => {
            const info = await rpc('template.references', {template: templateRef(template)});
            const message = info.references ?
                `Diese Vorlagenversion wird von ${info.references} Bericht(en) verwendet. Nach dem Löschen bleiben sie als „Template fehlt“ sichtbar und können erst nach exakter Neuinstallation wieder geöffnet werden. Endgültig löschen?` :
                'Diese Vorlagenversion endgültig löschen?';
            if (!isCurrent() || !confirm(message)) return;
            await rpc('template.delete', {template: templateRef(template)});
            templates = templates.filter(item => item !== template);
            templates.forEach((item, order) => { item.order = order });
            return true
          });
          if (!isCurrent()) return;
          if (!deleted) {
            remove.focus({preventScroll: true});
            return
          }
          const index = entries.findIndex(entry => entry.node === node);
          entries.splice(index, 1);
          node.remove();
          updateControls();
          const neighbor = entries[index] || entries[index - 1];
          const focus = entries.length > 1 ? neighbor.grip : neighbor && !neighbor.active.disabled ? neighbor.active : importButton;
          focus.focus()
        }}, el('span', {'aria-hidden': 'true'}));
      const node = el('div', {class: 'card row template-row'}, grip, active,
          el('div', {class: 'grow'}, el('strong', {}, template.name),
             el('p', {class: 'muted'}, `Version ${template.version}${template.historical ? ' · Nur für bestehende Berichte' : template.core ? ' · Mitgeliefert' : ''}`)),
          remove);
      entries.push({template, node, grip, active, remove});
      list.append(node)
    }
    updateControls();
    cancelDrag = installRowReorder(list, head, entries, () => isCurrent() && !templateMutation && !chooser, move, choose)
  } catch (e) { if (isCurrent()) notifyError(e) }
}

function identityPasswordDialog(importing, data) {
  const title = importing ? 'Signaturidentität importieren' : 'Signaturidentität sichern';
  const password = el('input', {type: 'password', autocomplete: importing ? 'off' : 'new-password', required: !importing});
  const confirmation = importing ? null : el('input', {type: 'password', autocomplete: 'new-password', required: true});
  const error = el('p', {class: 'validation-error', role: 'alert'});
  const submit = el('button', {type: 'submit', class: 'primary'}, importing ? 'Identität ersetzen' : 'Sicherung teilen');
  const cancel = button('Abbrechen', () => closeAppDialog(dialog));
  const form = el('form', {novalidate: true}, stack(label(importing ? 'Passwort der Datei (falls gesetzt)' : 'Passwort für die Sicherung', password),
      confirmation ? label('Passwort wiederholen', confirmation) : null, error, grid(cancel, submit)));
  const dialog = el('dialog', {class: 'app-dialog', 'aria-label': title}, el('h2', {}, title),
      help(importing ? 'Der Import ersetzt die bisherige Signaturidentität auf diesem Gerät. Sichere sie vorher, falls du sie weiter benötigst.' :
          'Die Sicherung enthält deinen privaten Signaturschlüssel. Teile die Datei nur über einen sicheren Weg und bewahre das Passwort getrennt auf.'), form);
  const clearPasswords = () => { password.value = ''; if (confirmation) confirmation.value = '' };
  if (importing) dialog.addEventListener('keydown', event => {
    // A replacement must be deliberately activated, not implicitly submitted by the password input.
    if (event.key === 'Enter' && event.target === password) event.preventDefault()
  });
  form.addEventListener('submit', async event => {
    event.preventDefault();
    if (identityBusy) return;
    if (confirmation && (!password.value.trim() || password.value !== confirmation.value)) {
      error.textContent = password.value.trim() ? 'Die Passwörter stimmen nicht überein.' : 'Bitte gib ein Passwort für die Sicherung ein.';
      clearPasswords();
      password.focus();
      return
    }
    error.textContent = '';
    identityBusy = true;
    lockedDialogs.add(dialog);
    const fields = [password, confirmation, submit, cancel].filter(Boolean);
    if (dialog.classList.contains('app-dialog-fallback')) dialog.focus();
    fields.forEach(node => node.disabled = true);
    const request = importing ? rpc('identity.import', {data, password: password.value}) :
        rpc('identity.backup', {password: password.value});
    clearPasswords();
    try {
      const result = await request;
      if (importing) {
        setPDFSecurity(result);
        toast('Signaturidentität importiert')
      }
      lockedDialogs.delete(dialog);
      closeAppDialog(dialog)
    } catch {
      // Do not display or log arbitrary bridge responses to password-bearing requests.
      error.textContent = importing ? 'Import fehlgeschlagen. Prüfe die Datei und ihr Passwort.' :
          'Die Signaturidentität konnte nicht gesichert werden. Prüfe, ob eine Identität vorhanden ist.';
    } finally {
      identityBusy = false;
      lockedDialogs.delete(dialog);
      fields.forEach(node => node.disabled = false);
      if (dialog.open) password.focus()
    }
  });
  openAppDialog(dialog, password, clearPasswords)
}
function pdfSecuritySettings(s, change) {
  const status = kind => el('p', {class: 'security-detail', role: 'status', [`data-pdf-detail-${kind}`]: ''}, securityStatusDetails(kind));
  const available = () => s === settings && !identityBusy && !document.querySelector('dialog[open]');
  const runIdentityAction = action => async () => {
    if (!available()) return;
    try { await flush(); if (available()) await action() }
    catch { toast('Die Aktion konnte nicht gestartet werden.') }
  };
  const importIdentity = () => {
    if (!available()) return;
    // Keep the file picker in the trusted click; WebKit can lose activation across a save RPC.
    pickFile('.p12,.pfx,application/x-pkcs12', async file => {
      if (file.size > (1 << 20)) { toast('Die PKCS#12-Datei darf höchstens 1 MiB groß sein.'); return }
      try {
        const data = await asData(file);
        await flush();
        if (available()) identityPasswordDialog(true, data)
      } catch { toast('Die Datei konnte nicht für den Import vorbereitet werden.') }
    })
  };
  const sharePublic = runIdentityAction(async () => {
    identityBusy = true;
    try { await rpc('identity.sharePublic', {}) }
    catch { toast('Das öffentliche Zertifikat konnte nicht geteilt werden. Prüfe, ob eine Identität vorhanden ist.') }
    finally { identityBusy = false }
  });
  return section('PDF-Sicherheit', 'shield-check', false,
      help('Beide Schutzfunktionen gelten beim Teilen von Berichten und lassen sich unabhängig voneinander einstellen.'),
      section('PDF-Verschlüsselung', 'lock', true,
          check(s, 'pdfEncryptionEnabled', 'PDF-Verschlüsselung verwenden', change), status('encryption'),
          el('div', {class: 'certificate-input'}, textField(s, 'pdfZertifikat', 'PDF-Verschlüsselungszertifikat', change, {multi: true})),
          help('Öffentliches X.509-Zertifikat im PEM-Format.')),
      section('PDF-Signatur', 'draw-pen', true,
          check(s, 'pdfSigningEnabled', 'PDF-Signatur verwenden', change), status('signing'),
          help('Die digitale Signatur macht Änderungen nach dem Signieren erkennbar. Vertraue dem angezeigten Namen nur, wenn du das öffentliche Zertifikat oder seinen Fingerabdruck über einen verlässlichen Weg geprüft hast.'),
          stack(button('Signaturidentität importieren (.p12/.pfx)', importIdentity, 'full'),
              button('Signaturidentität sichern (.p12)', runIdentityAction(() => identityPasswordDialog(false)), 'full'),
              button('Öffentliches Signaturzertifikat teilen', sharePublic, 'full'))))
}
function showSettings() {
  const s = opts(JSON.parse(JSON.stringify(settings)));
  settings = s;
  const change = () => queueSave(() => {
    const snapshot = JSON.parse(JSON.stringify(s));
    return async () => {
      await rpc('settings.save', {settings: snapshot});
      await refreshPDFSecurity(true)
    }
  });
  const preview = el('img', {class: 'branding-preview', src: logo, alt: 'Aktuelles Feuerwehrwappen'});
  const resetWappen = button('Standardwappen verwenden', async () => {
    if (logo === cfg.logo || !confirm('Eigenes Feuerwehrwappen entfernen?')) return;
    try {
      await rpc('wappen.delete');
      logo = cfg.logo;
      preview.src = logo;
      resetWappen.disabled = true;
      toast('Standardwappen wiederhergestellt')
    } catch (e) {
      notifyError(e)
    }
  });
  resetWappen.disabled = logo === cfg.logo;
  const selectWappen = button('Feuerwehrwappen auswählen', () => {
    pickFile('image/png,image/jpeg', async f => {
      try {
        logo = await rpc('wappen.import', {data: await asData(f)});
        preview.src = logo;
        resetWappen.disabled = false;
        toast('Feuerwehrwappen gespeichert')
      } catch (e) {
        notifyError(e)
      }
    })
  });
  const b = body(), head = header('Stammdaten');
  const vehicles = vehicleListEditor(s, head, change, defaults.fahrzeuge);
  b.append(
      help(
          'Persönliche Angaben und Listen werden in neue Berichte übernommen. Feuerwehrname und -wappen erscheinen in der App und in allen künftig erzeugten PDFs. Änderungen werden automatisch gespeichert.'),
      section(
          'Feuerwehr', 'shield-check', true,
          textField(s, 'feuerwehrName', 'Name der Feuerwehr', change),
          help('Ohne eigenen Namen und eigenes Wappen werden „Feuerwehr“ und das Standardwappen verwendet.'),
          preview, grid(selectWappen, resetWappen)),
      section(
          'Meine Angaben', 'account-edit-outline', true,
          textField(s, 'ersteller', 'Mein Name', change),
          textField(s, 'standardOrt', 'Standard-Ort', change)),
      section('Fahrzeuge', 'fire-truck', false, vehicles.node));
  for (const [k, t, i] of [
           ['aktive', 'Mannschaft – Aktive', 'account-group'],
           ['jugend', 'Mannschaft – Jugend', 'account-school']]) {
    b.append(section(
        t, i, false,
        listEditor(
            s, k, '', 'Hinzufügen', change,
            render => grid(button('Alphabetisch sortieren', () => {
                             s[k].sort((a, b) => a.localeCompare(b, 'de'));
                             change();
                             render()
                           }), button('Standard wiederherstellen', () => {
                             if (confirm('Liste auf den lokalen Standard zurücksetzen?')) {
                               s[k] = [...(defaults[k] || [])];
                               change();
                               render()
                             }
                           })))))
  }
  b.append(
      section(
          'Vorlagen', 'clipboard-text-outline', false,
          help('Aktiviere, sortiere, importiere oder entferne Berichtsvorlagen versionsgenau.'),
          button('Vorlagen verwalten', () => nav('templates'), 'full')),
      section(
          'Datenverwaltung', 'clipboard-text-outline', false,
          help(
              'Importiert nur die in der JSON-Datei enthaltenen Bereiche: Feuerwehrname und -wappen, persönliche Angaben, Fahrzeug-, Aktiven- und Jugendlisten sowie das PDF-Zertifikat. Nicht enthaltene Bereiche bleiben unverändert. Feuerwehrwappen und öffentliches Zertifikat können vollständig in derselben JSON-Datei enthalten sein.'),
          button(
              'Stammdaten aus JSON importieren',
              () => pickSettingsJSON(
                  async f => {
                    try {
                      let v;
                      try { v = JSON.parse((await f.text()).replace(/^\uFEFF/, '')) }
                      catch (_) { throw new Error('Die gewählte Datei ist keine lesbare JSON-Stammdatendatei.') }
                      if (!v || typeof v !== 'object' || Array.isArray(v))
                        throw new Error('Die JSON-Stammdatendatei muss ein Objekt enthalten.');
                      await flush();
                      await rpc('settings.import', {import: v});
                      const x = await rpc('init');
                      applyInit(x);
                      if (x.needsName) { await requireIdentity(); await showHome() }
                      else showSettings()
                    } catch (e) {
                      notifyError(e)
                    }
                  }),
              'full')),
      pdfSecuritySettings(s, change),
      help('Alle Daten werden lokal auf diesem Gerät gespeichert.'),
      section('Erweiterte Informationen', 'clipboard-text-outline', true,
          el('label', {class: 'check'}, el('input', {type: 'checkbox', checked: s.advancedInformation, onchange: e => {
            s.advancedInformation = e.target.checked;
            change()
          }}), 'Erweiterte Informationen anzeigen'),
          help('Zeigt Vorlagenversionen, Kurzbeschreibungen und den PDF-Sicherheitsstatus in den Ansichten an. Warnungen beim Teilen bleiben immer sichtbar.')),
      section('Build-Informationen', 'clipboard-text-outline', true,
          buildInfo?.revision ? help('Git-Commit: ' + buildInfo.revision) : help('Keine Git-Informationen verfügbar.'),
          buildInfo?.revision && buildInfo.tag ?
              el('p', {class: 'help', style: 'overflow-wrap:anywhere'}, 'Git-Tag: ' + buildInfo.tag) : null));
  mount(head, b);
  closeReorderView = vehicles.close
}
(async () => {
  try {
    const x = await rpc('init');
    applyInit(x);
    if (x.needsName) await requireIdentity();
    await showHome()
  } catch (e) {
    app.replaceChildren(
        el('div', {class: 'content'}, el('h1', {}, 'Anwendung konnte nicht gestartet werden'),
           help(e.message)));
    notifyError(e)
  }
})();
