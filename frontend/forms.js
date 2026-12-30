'use strict';
// Shared field catalog is supplied by the existing Go model, so PDF and form
// selection values stay compatible. Section definitions are frontend-only.
function forms(report, settings, change) {
  const d = report.data;
  const obj = (o, k) => o[k] ??= ({});
  const t = (k, l, m = false) => textField(d, k, l, change, {multi: m});
  const date = (k, l) => dateField(d, k, l, change);
  const time = (k, l) => dateField(d, k, l, change, false);
  const list = (k, l, a) => listEditor(d, k, l, a, change);
  const sec = section;
  if (report.type === 'einsatz') {
    const haft = yes(d, 'haftungsschein', 'Haftungsschein?', change);
    const vis = () => haft.hidden = d.einsatzart !== 'thl_freiw';
    vis();
    const ort = t('ort', 'Ort', true);
    const loc = button('Aktuellen Standort einfügen', async () => {
      try {
        const v = await rpc('location');
        if (v) {
          d.ort = ((d.ort || '') + '\n' + v).trim();
          ort.querySelector('textarea').value = d.ort;
          change()
        }
      } catch (e) {
        notifyError(e)
      }
    });
    return [
      sec('Einsatzart & Einsatzdaten', 'alarm-light', true,
          choice(d, 'einsatzart', 'Einsatzart', cfg.einsatzarten, change, vis), haft,
          date('datum', 'Datum'),
          grid(time('beginn', 'Einsatzbeginn'), time('ende', 'Einsatzende')),
          yes(d, 'sondersignal', 'Sondersignal', change), t('einsatzleiter', 'Einsatzleiter')),
      sec('Berichtstext', 'text-box-edit-outline', false,
          help('Kilometerangabe, Bezeichnung, Straße, Landkreis, Bahnkilometer, Koordinaten'), ort,
          loc, help('Lage Eintreffen, Lage n. Erkundung, Lageentwicklung'), t('lage', 'Lage', true),
          help('Einsatzaufträge, Material, Geräte, Wirkung'), t('massnahmen', 'Maßnahmen', true),
          help('Lage Einsatzende, Übergabe an, Hinweise'),
          t('schluss', 'Schlussbemerkungen', true)),
      sec('Eingesetzte Fahrzeuge', 'fire-truck', false,
          multi(d, 'fahrzeuge', settings.fahrzeuge, change), t('fahrzeugeSonstiges', 'Sonstiges')),
      sec('Geräte, Material', 'toolbox-outline', false, cfg.geraete.map(g => {
        const x = obj(obj(d, 'geraete'), g.Key);
        return [
          subhead(g.Label),
          grid(step(x, 'anzahl', 'Anzahl', change), textField(x, 'zeit', 'Einsatzzeit', change))
        ]
      })),
      sec('Wasserentnahme', 'water', false,
          cfg.wasser.map(g => step(obj(d, 'wasser'), g.Key, g.Label, change))),
      sec('Personenrettung', 'account-heart-outline', false,
          cfg.rettung.map(
              g => g.Key === 'einsatzzeit' ? textField(obj(d, 'rettung'), g.Key, g.Label, change) :
                                             step(obj(d, 'rettung'), g.Key, g.Label, change))),
      sec('Beteiligte', 'card-account-details-outline', false,
          help('Adressen / Verursacher oder Kennzeichen / Geburtstag'),
          list('beteiligte', '', 'Beteiligten hinzufügen'),
          t('sonstigeBeteiligte', 'Sonstige Beteiligte', true)),
      sec('Brandumfang', 'fire', false, t('brandobjekt', 'Brandobjekt'),
          t('ausbreitung', 'Ausbreitung'), t('brandgut', 'Brandgut')),
      sec('Einsatzanwesenheitsliste', 'account-group', false, attendance(d, settings, change),
          list('anwesendZusatz', 'Weitere anwesende Personen', 'Person hinzufügen'),
          list('andereFeuerwehren', 'Andere Feuerwehren', 'Feuerwehr hinzufügen'),
          subhead('Sonstige Stellen – inkl. Funkrufnamen und Namen'),
          cfg.stellen.map(g => textField(obj(d, 'stellen'), g.Key, g.Label, change)),
          t('sonstigeStellen', 'sons. anwesende Stellen', true)),
      sec('Interner Vermerk', 'clipboard-text-outline', false,
          textField(obj(d, 'intern'), 'einsatznummer', 'Einsatznummer', change),
          grid(
              textField(d.intern, 'zenBericht', 'zEN Bericht', change),
              textField(d.intern, 'mpFeuer', 'MP-Feuer', change)),
          textField(d.intern, 'nachbearbeiter', 'Nachbearbeiter', change),
          dateField(d.intern, 'datumBericht', 'Datum Bericht', change))
    ];
  }
  if (report.type === 'sicherheitswache') {
    const c = obj(d, 'checkliste'), all = cfg.checkliste.flatMap(g => g.Items),
          progress = el('progress', {max: all.length}), count = el('span', {class: 'muted'});
    const refresh = () => {
      const n = all.filter(i => c[i.Key]).length;
      count.textContent = `${n} von ${all.length} Punkten erledigt`;
      progress.value = n
    };
    refresh();
    const post = el('div');
    d.posten ??= [];
    const renderPost = () => {
      post.replaceChildren(
          ...d.posten.map(
              (r, i) =>
                  el('div', {class: 'card'}, subhead('Posten ' + (i + 1)),
                     textField(r, 'name', 'Name', change),
                     textField(r, 'vermerk', 'Ersatz- bzw. Fehlvermerk', change),
                     check(r, 'zusatz', 'Freiwilliger Zusatzmann („Z“)', change))),
          button('+ Posten hinzufügen', () => {
            d.posten.push({name: '', vermerk: '', zusatz: false});
            change();
            renderPost()
          }, 'full'));
      if (d.posten.length > 1)
        post.append(button('Letzten entfernen', () => {
          d.posten.pop();
          change();
          renderPost()
        }, 'full danger'))
    };
    renderPost();
    const sig = obj(d, 'unterschriften');
    return [
      sec('Checkliste Ablauf', 'format-list-checks', false, count, progress,
          cfg.checkliste.map(
              g =>
                  [subhead(g.Title),
                   g.Items.map(
                       i => check(
                           c, i.Key, i.Label,
                           () => {
                             change();
                             refresh()
                           }))]),
          subhead('Verhalten bei einem Schadensereignis'),
          cfg.schadensereignis.map((s, i) => help(`${i + 1}. ${s}`))),
      sec('Veranstaltung & Zeiten', 'calendar-clock', true, t('ort', 'Ort'), date('datum', 'Datum'),
          t('veranstaltungsort', 'Veranstaltungsort (Theater, Gebäude)'),
          t('veranstaltung', 'Veranstaltung'),
          grid(
              time('beginnVeranstaltung', 'Beginn Veranstaltung'),
              time('endeVeranstaltung', 'Ende Veranstaltung')),
          grid(
              time('dienstantritt', 'Dienstantritt Wache'), time('dienstende', 'Dienstende Wache')),
          t('wachhabender', 'Wachhabender')),
      sec('Posten', 'account-multiple', false, post,
          help(
              'Bei Nichterscheinen eines Postens sofort die Feuerwache/den Kommandanten verständigen.')),
      sec('Eingesetzt & Schutzvorhang', 'fire-alert', false,
          help('Mengenangabe und Zeitpunkt der Handlung (Akt, Bild usw.)'),
          cfg.eingesetzt.map(i => {
            const x = obj(obj(d, 'eingesetzt'), i.Key);
            return [
              check(x, 'aktiv', i.Label, change),
              textField(x, 'details', 'Menge, Zeitpunkt', change)
            ]
          }),
          subhead('Der Schutzvorhang wurde um …'),
          grid(
              time('schutzvorhangGeprueft', 'geprüft'),
              time('schutzvorhangHerabgelassen', 'herabgelassen'))),
      sec('Besondere Vorkommnisse', 'alert-circle-outline', false,
          cfg.vorkommnisse.map(i => check(obj(d, 'vorkommnisse'), i.Key, i.Label, change)),
          t('vorkommnisseText', 'Beschreibung', true),
          t('weitereHinweise', 'Weitere Hinweise', true)),
      sec('Kontrolle & Unterschriften', 'draw-pen', false,
          grid(time('kontrolleVon', 'von'), time('kontrolleBis', 'bis')),
          t('kontrolleName', 'Name Kontrolle'),
          signature(sig, 'kontrolle', 'Unterschrift Kontrolle', change),
          signature(sig, 'wachhabender', 'Unterschrift des Wachhabenden', change),
          t('betreiberName', 'Name Betreiber/Veranstalter'),
          signature(sig, 'betreiber', 'Unterschrift für Betreiber/Veranstalter', change))
    ];
  }
  return [
    sec('Thema & Zeit', 'calendar-text', true, t('thema', 'Thema'), date('datum', 'Datum'),
        grid(time('beginn', 'Uhrzeit Beginn'), time('ende', 'Uhrzeit Ende'))),
    sec('Übungsleiter', 'account-tie', false, list('leiter', '', 'Übungsleiter hinzufügen')),
    sec('Beschreibung der Übung', 'text-box-outline', true, t('beschreibung', '', true)),
    sec('Vermittelte Themen', 'lightbulb-on-outline', false,
        list('themen', '', 'Thema hinzufügen')),
    sec('UVV-Themen und Sicherheitshinweise', 'shield-check', false,
        list('uvv', '', 'Hinweis hinzufügen'))
  ];
}
