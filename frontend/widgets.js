'use strict';
const cfg = window.FFW_CONFIG;
function el(tag, attrs = {}, ...children) {
  const n = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs)) {
    if (k === 'class')
      n.className = v;
    else if (k === 'text')
      n.textContent = v;
    else if (k.startsWith('on'))
      n.addEventListener(k.slice(2), v);
    else if (k === 'value' || k === 'checked' || k === 'open')
      n[k] = v;
    else if (v !== false && v != null)
      n.setAttribute(k, v === true ? '' : v)
  }
  for (const c of children.flat(Infinity)) {
    if (c != null) n.append(c instanceof Node ? c : document.createTextNode(String(c)))
  }
  return n
}
const button = (text, fn, cls = '') =>
    el('button', {type: 'button', class: cls, onclick: fn}, text);
const icon = (name) => el(
    'img', {class: 'icon', src: cfg.icons[name] || cfg.icons['clipboard-text-outline'], alt: ''});
const iconTile = (name, red = false) =>
    el('span', {class: 'icon-tile' + (red ? ' red' : '')}, icon(name));
const row = (...c) => el('div', {class: 'row'}, c), grid = (...c) => el('div', {class: 'grid'}, c),
      stack = (...c) => el('div', {class: 'stack'}, c);
const help = t => el('p', {class: 'help'}, t), subhead = t => el('div', {class: 'subheading'}, t),
      label = (t, child) =>
          el('label', {class: 'field'}, t ? el('span', {class: 'label'}, t) : null, child);
function section(title, ico, open, ...children) {
  const body = el('div', {class: 'section-body'}, children);
  return el('details', {open}, el('summary', {}, iconTile(ico), title), body)
}
function textField(o, k, title, change, {multi = false, type = 'text'} = {}) {
  const input = el(multi ? 'textarea' : 'input', {
    type: multi ? null : type,
    value: o[k] ?? '',
    oninput: e => {
      o[k] = e.target.value;
      change()
    }
  });
  return label(title, input)
}
function dateField(o, k, title, change, date = true) {
  const input = el('input', {
    type: date ? 'date' : 'time',
    value: o[k] || '',
    oninput: e => {
      o[k] = e.target.value;
      quick.textContent = o[k] ? '×' : date ? 'Heute' : 'Jetzt';
      change()
    }
  });
  const quick = button(
      o[k]     ? '×' :
          date ? 'Heute' :
                 'Jetzt',
      () => {
        let now = new Date();
        const pad = n => String(n).padStart(2, '0');
        o[k] = o[k] ? '' :
            date    ? `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}` :
                      `${pad(now.getHours())}:${pad(now.getMinutes())}`;
        input.value = o[k];
        quick.textContent = o[k] ? '×' : date ? 'Heute' : 'Jetzt';
        change()
      });
  return label(title, row(input, quick))
}
function choice(o, k, title, options, change, after = () => {}) {
  const b = options.map(x => button(x.Label, () => {
                          o[k] = o[k] === x.Key ? '' : x.Key;
                          b.forEach((v, i) => {
                            v.classList.toggle('selected', o[k] === options[i].Key);
                            v.setAttribute('aria-pressed', String(o[k] === options[i].Key))
                          });
                          change();
                          after()
                        }, 'choice' + (o[k] === x.Key ? ' selected' : '')));
  b.forEach((v, i) => v.setAttribute('aria-pressed', String(o[k] === options[i].Key)));
  return el('div', {class: 'field'}, el('span', {class: 'label'}, title), grid(b))
}
const yes = (o, k, title, change) =>
    choice(o, k, title, [{Key: 'ja', Label: 'Ja'}, {Key: 'nein', Label: 'Nein'}], change);
function check(o, k, title, change) {
  const i = el('input', {
    type: 'checkbox',
    checked: !!o[k],
    onchange: e => {
      o[k] = e.target.checked;
      change()
    }
  });
  return el('label', {class: 'check'}, i, el('span', {}, title))
}
function listEditor(o, k, title, add, change, extra, decorateEntry = entry => entry) {
  o[k] ??= [];
  const box = el('div', {class: 'stack'});
  function render() {
    box.replaceChildren();
    if (title) box.append(el('span', {class: 'label'}, title));
    o[k].forEach((v, i) => {
      const entry = el('input', {
        value: v,
        oninput: e => {
          o[k][i] = e.target.value;
          change()
        },
        'aria-label': title || 'Eintrag'
      });
      const remove = button('×', () => {
        o[k].splice(i, 1);
        change();
        render()
      }, 'danger');
      remove.setAttribute('aria-label', `Eintrag ${i + 1} entfernen`);
      box.append(el('div', {class: 'list-entry'}, decorateEntry(entry), remove))
    });
    box.append(button('+ ' + add, () => {
      o[k].push('');
      change();
      render()
    }));
    if (extra) box.append(extra(render))
  }
  render();
  return box
}
function vehicleListEditor(settings, head, change, defaults = []) {
  const instructions = el('p', {class: 'help', id: 'vehicle-order-help'},
      'Zum Sortieren den Griff links ziehen oder antippen. Mit der Tastatur auch direkt über Pfeil hoch und Pfeil runter.');
  const list = el('div', {class: 'stack'});
  const status = el('p', {class: 'reorder-status', role: 'status'});
  let entries, cancelDrag, chooser;
  const close = () => {
    cancelDrag?.();
    if (chooser) closeAppDialog(chooser)
  };
  const isCurrent = () => closeReorderView === close;
  const vehicleName = (entry, index) => entry.input.value.trim() || `Fahrzeug ${index + 1}`;
  const updateLabels = (entry, index) => {
    const name = vehicleName(entry, index);
    entry.grip.setAttribute('aria-label', `${name} verschieben`);
    entry.input.setAttribute('aria-label', `Fahrzeug ${index + 1}`);
    entry.remove.setAttribute('aria-label', `${name} entfernen`)
  };
  const position = index => `Position ${index + 1} von ${entries.length}`;
  const move = (entry, to) => {
    const from = entries.indexOf(entry);
    if (!isCurrent() || from < 0 || from === to || to < 0 || to >= entries.length) return;
    entries.splice(from, 1);
    settings.fahrzeuge.splice(to, 0, settings.fahrzeuge.splice(from, 1)[0]);
    const {node, grip} = entry, restoreFocus = document.activeElement === grip;
    list.insertBefore(node, entries[to]?.node || null);
    entries.splice(to, 0, entry);
    entries.forEach(updateLabels);
    if (restoreFocus) {
      grip.focus({preventScroll: true});
      grip.scrollIntoView({block: 'nearest'})
    }
    status.textContent = `${vehicleName(entry, to)}: ${position(to)}.`;
    change()
  };
  const choose = entry => {
    const from = entries.indexOf(entry);
    chooser = openReorderOptions(`${vehicleName(entry, from)} verschieben`, position(from),
        from, entries.length, to => move(entry, to), () => {
          chooser = null;
          if (isCurrent()) entry.grip.focus({preventScroll: true})
        })
  };
  const render = () => {
    close();
    status.textContent = '';
    const vehicles = settings.fahrzeuge;
    entries = vehicles.map((value, i) => {
      const input = el('input', {value, oninput: () => {
        const index = entries.indexOf(entry);
        if (index < 0) return;
        settings.fahrzeuge[index] = input.value;
        updateLabels(entry, index);
        change()
      }});
      const grip = reorderGrip('', instructions.id);
      grip.setAttribute('aria-disabled', String(vehicles.length < 2));
      const remove = button('×', () => {
        const index = entries.indexOf(entry);
        if (index < 0) return;
        settings.fahrzeuge.splice(index, 1);
        change();
        render()
      }, 'danger');
      const entry = {node: el('div', {class: 'list-entry vehicle-row'}, grip, input, remove), grip, input, remove};
      updateLabels(entry, i);
      return entry
    });
    list.replaceChildren(...entries.map(entry => entry.node));
    cancelDrag = installRowReorder(list, head, entries, () => isCurrent() && !chooser, move, choose)
  };
  const add = button('+ Hinzufügen', () => {
    settings.fahrzeuge.push('');
    change();
    render()
  });
  const reset = button('Standard wiederherstellen', () => {
    if (!confirm('Liste auf den lokalen Standard zurücksetzen?')) return;
    settings.fahrzeuge = [...defaults];
    change();
    render()
  });
  render();
  return {node: el('div', {class: 'stack'}, instructions, list, status, add, reset), close}
}
function multi(o, k, options, change) {
  o[k] ??= [];
  const values = [...new Set([...options, ...o[k]])];
  return el(
      'div', {},
      values.map(
          v => el(
              'label', {class: 'check'}, el('input', {
                type: 'checkbox',
                checked: o[k].includes(v),
                onchange: e => {
                  o[k] = e.target.checked ? [...new Set([...o[k], v])] : o[k].filter(x => x !== v);
                  change()
                }
              }),
              v)))
}
function step(o, k, title, change, constraints = {}) {
  const min = constraints.min, max = constraints.max, increment = Number(constraints.step ?? 1);
  const input = el('input', {
    type: 'number',
    inputmode: 'decimal',
    value: o[k] ?? '',
    min,
    max,
    step: Number.isFinite(increment) && increment > 0 ? increment : 1,
    oninput: e => {
      o[k] = e.target.value;
      change()
    }
  });
  const inc = direction => {
    const stepValue = Number(input.step) || 1;
    const lower = min == null ? -Infinity : Number(min), upper = max == null ? Infinity : Number(max);
    let n = input.value === '' ? (Number.isFinite(lower) ? lower : 0) : Number(input.value);
    n = Math.min(upper, Math.max(lower, n + direction * stepValue));
    input.value = o[k] = String(Number(n.toFixed(12)));
    change()
  };
  const down = button('−', () => inc(-1)), up = button('+', () => inc(1));
  const updateButtons = () => {
    const value = input.value === '' ? null : Number(input.value);
    down.disabled = value !== null && min != null && value <= Number(min);
    up.disabled = value !== null && max != null && value >= Number(max)
  };
  input.addEventListener('input', updateButtons);
  down.addEventListener('click', updateButtons); up.addEventListener('click', updateButtons); updateButtons();
  down.setAttribute('aria-label', `${title}: Verringern`);
  up.setAttribute('aria-label', `${title}: Erhöhen`);
  return label(title, el('div', {class: 'stepper-row'}, down, input, up))
}
function attendance(o, key, settings, change) {
  if (typeof key !== 'string') {
    change = settings;
    settings = key;
    key = 'anwesend'
  }
  o[key] ??= [];
  if (!Array.isArray(o[key])) o[key] = [];
  const filter = el('input', {class: 'search', placeholder: 'Name suchen oder eingeben', 'aria-label': 'Name für Anwesenheitsliste'}),
        summary = el('span', {class: 'muted'}), box = el('div');
  const nameKey = name => name.trim().normalize('NFC').toLocaleLowerCase('de');
  const selectedNames = () => o[key].filter(entry => typeof entry === 'string').map(nameKey);
  const includesName = name => selectedNames().includes(nameKey(name));
  const updateSummary = () => {
    summary.textContent = `${new Set(selectedNames()).size} anwesend`;
    const typed = filter.value.trim();
    add.disabled = !typed || includesName(typed)
  };
  const add = button('Person hinzufügen', () => {
    const name = filter.value.trim();
    if (!name || includesName(name)) return;
    o[key] = [...o[key], name];
    filter.value = '';
    change();
    render();
    filter.focus()
  });
  function render() {
    updateSummary();
    const q = nameKey(filter.value);
    box.replaceChildren();
    const seen = new Set();
    for (const [title, arr] of [
             ['Aktive', settings.aktive], ['Jugend', settings.jugend],
             ['Manuell erfasst oder nicht mehr in den Stammdaten', o[key]]]) {
      const names = arr.filter(n => {
        if (typeof n !== 'string') return false;
        const normalized = nameKey(n);
        if (!normalized || seen.has(normalized)) return false;
        seen.add(normalized);
        return normalized.includes(q)
      });
      if (!names.length) continue;
      box.append(subhead(title));
      for (const n of names)
        box.append(
            el('label', {class: 'check'}, el('input', {
                 type: 'checkbox',
                 checked: includesName(n),
                 onchange: e => {
                   if (e.target.checked) {
                     if (!includesName(n)) o[key] = [...o[key], n];
                   } else {
                     const normalized = nameKey(n);
                     o[key] = o[key].filter(x => typeof x !== 'string' || nameKey(x) !== normalized)
                   }
                   updateSummary();
                   change()
                 }
               }),
               n))
    }
  }
  filter.addEventListener('input', render);
  render();
  return stack(row(el('div', {class: 'grow'}, summary), button('Alle abwählen', () => {
                     o[key] = [];
                     change();
                     render()
                   })), row(filter, add), box)
}
// Custom signature element. Pointer moves only draw new segments. The persisted
// format is the original Go vector model, with the original logical dimensions.
class FFWSignature extends HTMLElement {
  connectedCallback() {
    if (this.canvas) return;
    this.canvas = el('canvas', {class: 'signature-pad', 'aria-label': 'Unterschriftenfeld'});
    this.append(this.canvas);
    this.paths = [];
    this.pointer = null;
    this.last = null;
    this.canvas.addEventListener('pointerdown', e => this.down(e));
    this.canvas.addEventListener('pointermove', e => this.move(e));
    for (const t of ['pointerup', 'pointercancel', 'lostpointercapture'])
      this.canvas.addEventListener(t, e => this.end(e));
    this.resizeObserver = new ResizeObserver(() => this.resize());
    this.resizeObserver.observe(this.canvas);
    this.resize()
  }
  disconnectedCallback() {
    this.resizeObserver?.disconnect()
  }
  resize() {
    const r = this.canvas.getBoundingClientRect();
    if (!r.width || !r.height) return;
    const dpr = window.devicePixelRatio || 1;
    this.canvas.width = Math.round(r.width * dpr);
    this.canvas.height = Math.round(r.height * dpr);
    this.ctx = this.canvas.getContext('2d');
    this.ctx.setTransform(this.canvas.width / 320, 0, 0, this.canvas.height / 220, 0, 0);
    this.ctx.strokeStyle = '#10204a';
    this.ctx.lineWidth = 2.6;
    this.ctx.lineCap = 'round';
    this.ctx.lineJoin = 'round';
    for (const p of this.paths) this.ctx.stroke(new Path2D(p))
  }
  point(e) {
    const r = this.canvas.getBoundingClientRect();
    return [
      Math.max(0, Math.min(320, (e.clientX - r.left) * 320 / r.width)),
      Math.max(0, Math.min(220, (e.clientY - r.top) * 220 / r.height))
    ].map(x => Math.round(x * 10) / 10)
  }
  down(e) {
    if (this.pointer !== null || !this.ctx) return;
    e.preventDefault();
    this.pointer = e.pointerId;
    this.canvas.setPointerCapture(e.pointerId);
    this.last = this.point(e);
    this.paths.push(`M${this.last[0]} ${this.last[1]} L${this.last[0] + .1} ${this.last[1]}`);
    this.segment(this.last, [this.last[0] + .1, this.last[1]])
  }
  segment(a, b) {
    this.ctx.beginPath();
    this.ctx.moveTo(...a);
    this.ctx.lineTo(...b);
    this.ctx.stroke()
  }
  move(e) {
    if (e.pointerId !== this.pointer) return;
    e.preventDefault();
    const events = e.getCoalescedEvents?.() || [];
    for (const ev of events.length ? events : [e]) {
      const p = this.point(ev);
      this.segment(this.last, p);
      this.paths[this.paths.length - 1] += ` L${p[0]} ${p[1]}`;
      this.last = p
    }
  }
  end(e) {
    if (e.pointerId !== this.pointer) return;
    if (e.type === 'pointerup') this.move(e);
    this.pointer = null;
    this.last = null
  }
  clear() {
    this.paths = [];
    this.resize()
  }
  value() {
    return this.paths.length ?
        {paths: [...this.paths], width: 320, height: 220, signedAt: new Date().toISOString()} :
        null
  }
}
customElements.define('ffw-signature', FFWSignature);
function signature(o, k, title, change) {
  const box = el('div', {class: 'stack'});
  function render() {
    box.replaceChildren(el('span', {class: 'label'}, title));
    if (o[k]) {
      const s = o[k];
      const cv = el('canvas', {class: 'sigpreview', width: 320, height: 120});
      const ctx = cv.getContext('2d');
      ctx.scale(320 / (s.width || 320), 120 / (s.height || 220));
      ctx.strokeStyle = '#10204a';
      ctx.lineWidth = 3;
      ctx.lineCap = 'round';
      for (const p of s.paths || []) {
        try {
          ctx.stroke(new Path2D(p))
        } catch {
        }
      }
      box.append(cv, button('Unterschrift entfernen', () => {
                   if (confirm('Unterschrift entfernen?')) {
                     o[k] = null;
                     change();
                     render()
                   }
                 }, 'danger'))
    }
    box.append(button('Tippen zum Unterschreiben', () => {
      const pad = el('ffw-signature');
      const d =
          el('dialog', {class: 'signature-dialog'}, el('h2', {}, title), pad, button('Leeren', () => pad.clear(), 'full'),
             grid(button('Abbrechen', () => d.close()), button('Übernehmen', () => {
                    const v = pad.value();
                    if (!v) return;
                    o[k] = v;
                    change();
                    render();
                    d.close()
                  }, 'primary')));
      d.addEventListener('close', () => d.remove());
      document.body.append(d);
      d.showModal()
    }))
  }
  render();
  return box
}
