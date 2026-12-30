package pdf

import (
	"bytes"
	"crypto/rand"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"ffw-einsatzbericht/internal/model"
	"ffw-einsatzbericht/internal/reporttemplate"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// WriteTemplate renders an installed declarative template without an external renderer.
func WriteTemplate(path string, r *model.Report, tpl *reporttemplate.Template, logo []byte, feuerwehrName string, photoPath func(string) string) error {
	return writeTemplatePDF(path, r, tpl, logo, feuerwehrName, photoPath, nil)
}

// WriteTemplateEncrypted preserves the existing PDF public-key encryption path.
func WriteTemplateEncrypted(path string, r *model.Report, tpl *reporttemplate.Template, logo []byte, feuerwehrName string, photoPath func(string) string, cert *x509.Certificate) error {
	crypt, err := newPublicKeyEncryption(cert, rand.Reader)
	if err != nil {
		return err
	}
	return writeTemplatePDF(path, r, tpl, logo, feuerwehrName, photoPath, crypt)
}

func writeTemplatePDF(path string, r *model.Report, tpl *reporttemplate.Template, logo []byte, feuerwehrName string, photoPath func(string) string, crypt *publicKeyEncryption) error {
	raw, err := renderTemplatePDF(r, tpl, logo, feuerwehrName, photoPath, crypt, nil)
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0600)
}

func renderTemplatePDF(r *model.Report, tpl *reporttemplate.Template, logo []byte, feuerwehrName string, photoPath func(string) string, crypt *publicKeyEncryption, signer *pdfSigner) ([]byte, error) {
	if tpl == nil {
		return nil, fmt.Errorf("Template fehlt")
	}
	if r == nil {
		return nil, fmt.Errorf("Bericht fehlt")
	}
	if tpl.PDF.LogoAsset != "" {
		asset, ok := tpl.Assets[tpl.PDF.LogoAsset]
		if !ok {
			return nil, fmt.Errorf("Template-PDF-Logo fehlt")
		}
		logo = asset
	}
	validationData := make(map[string]any, len(r.Data)+1)
	for key, value := range r.Data {
		validationData[key] = value
	}
	validationData["photos"] = r.Photos
	if validation := reporttemplate.ValidateRuntimeShapes(tpl, validationData); len(validation) > 0 {
		return nil, fmt.Errorf("ungültige Berichtsdaten: %s", strings.Join(validation, "; "))
	}
	feuerwehrName = strings.TrimSpace(feuerwehrName)
	signatureContact := feuerwehrName
	if feuerwehrName == "" {
		feuerwehrName = "Feuerwehr"
	}
	footer := tpl.PDF.Footer
	// Update the app label at render time without changing pinned templates.
	if tpl.Core && footer == "Feuerwehr Einsatzbericht" {
		footer = "Feuerwehr Berichte"
	}
	if tpl.PDF.FooterDatePath != "" {
		footer += " · " + model.Date(reporttemplate.Display(reporttemplate.Get(map[string]any(r.Data), tpl.PDF.FooterDatePath)))
	}
	if tpl.PDF.FooterStand {
		if stamp, err := time.Parse(time.RFC3339Nano, r.UpdatedAt); err == nil {
			footer += " · Stand " + stamp.Local().Format("02.01.2006 15:04")
		}
	}
	d := &doc{images: map[string]int{}, refs: map[string]int{}, brand: strings.ToUpper(feuerwehrName), footer: footer, crypt: crypt}
	d.obj([]byte("<< /Type /Catalog /Pages 2 0 R >>"))
	d.obj(nil)
	d.obj([]byte("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>"))
	d.obj([]byte("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold /Encoding /WinAnsiEncoding >>"))
	data := reporttemplate.ApplyMapping(tpl, map[string]any(r.Data))
	d.page()
	subtitle := reporttemplate.Display(reporttemplate.Get(data, tpl.PDF.SubtitlePath))
	if len(tpl.PDF.Subtitle) > 0 {
		parts := []string{}
		for _, item := range tpl.PDF.Subtitle {
			if item.When == nil || reporttemplate.Evaluate(*item.When, data) {
				if value := templateValue(tpl, data, item); value != "" || item.PreserveEmpty {
					parts = append(parts, value)
				}
			}
		}
		separator := tpl.PDF.SubtitleSeparator
		if separator == "" {
			separator = " · "
		}
		subtitle = strings.Join(parts, separator)
	}
	d.header(tpl.PDF.Title, subtitle, logo)
	photosRendered := false
	// The bundled 1.0.0 definitions also render pinned historical reports.
	largePhotos := !tpl.Core || tpl.Version != "1.0.0"
	for _, block := range tpl.PDF.Blocks {
		if block.When != nil && !reporttemplate.Evaluate(*block.When, data) {
			continue
		}
		if len(block.WhenAny) > 0 {
			matched := false
			for _, condition := range block.WhenAny {
				if reporttemplate.Evaluate(condition, data) {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		}
		if block.KeepTogether {
			d.need(55)
		}
		switch block.Type {
		case "header":
			d.header(firstNonEmpty(block.Title, tpl.PDF.Title), reporttemplate.Display(reporttemplate.Get(data, block.Path)), logo)
		case "footer":
			d.footer = firstNonEmpty(block.Title, block.Label)
		case "section":
			if block.OmitEmpty {
				nonempty := false
				for _, item := range block.Items {
					if strings.TrimSpace(templateValue(tpl, data, item)) != "" {
						nonempty = true
						break
					}
				}
				if !nonempty {
					continue
				}
			}
			d.section(block.Title)
		case "rows":
			items := make([]reporttemplate.PDFItem, 0, len(block.Items))
			for _, item := range block.Items {
				if (item.When == nil || reporttemplate.Evaluate(*item.When, data)) && (!block.OmitEmpty || strings.TrimSpace(templateValue(tpl, data, item)) != "") {
					items = append(items, item)
				}
			}
			if len(items) == 0 && block.EmptyText != "" {
				d.row(block.EmptyText)
				continue
			}
			if block.Columns <= 1 {
				for _, item := range items {
					label, value := templateRowLabel(data, item), templateValue(tpl, data, item)
					if label == "" {
						d.row(value)
					} else {
						d.row(label, value)
					}
				}
			} else {
				for i := 0; i < len(items); i += block.Columns {
					values := []string{}
					for _, item := range items[i:min(i+block.Columns, len(items))] {
						values = append(values, templateRowLabel(data, item), templateValue(tpl, data, item))
					}
					if len(block.Widths) == len(values) {
						d.rowWidths(block.Widths, values...)
					} else {
						d.row(values...)
					}
				}
			}
		case "paragraph":
			if block.Title != "" {
				d.section(block.Title)
			}
			value := block.Label
			if block.Path != "" {
				value = reporttemplate.Display(reporttemplate.Get(data, block.Path))
			}
			d.row(value)
		case "itemTable":
			rows := [][]string{}
			for _, item := range block.Items {
				values := []string{item.Label}
				nonempty := false
				for _, path := range item.Paths {
					value := reporttemplate.Display(reporttemplate.Get(data, path))
					values = append(values, value)
					nonempty = nonempty || strings.TrimSpace(value) != ""
				}
				if nonempty {
					rows = append(rows, values)
				}
			}
			if len(rows) == 0 {
				if block.EmptyText != "" {
					d.row(block.EmptyText)
				}
			} else {
				if len(block.Header) > 0 {
					d.rowWidths(block.Widths, block.Header...)
				}
				for _, values := range rows {
					d.rowWidths(block.Widths, values...)
				}
			}
		case "numberedList":
			entries := templateListPreservingRows(reporttemplate.Get(data, block.Path))
			if len(entries) == 0 && block.EmptyText != "" {
				d.row(block.EmptyText)
			}
			for index, entry := range entries {
				d.row(fmt.Sprintf("%s %d", block.Label, index+1), entry)
			}
		case "listSummary":
			entries := []string{}
			for _, item := range block.Items {
				entries = append(entries, cleanTemplateList(reporttemplate.Get(data, item.Path))...)
			}
			if block.Title != "" {
				d.section(strings.ReplaceAll(block.Title, "{count}", strconv.Itoa(len(entries))))
			}
			if len(entries) == 0 {
				d.row(block.EmptyText)
			} else {
				d.row(strings.Join(entries, "\n"))
			}
		case "checkboxSummary":
			values := []string{}
			for _, item := range block.Items {
				checked, _ := reporttemplate.Get(data, item.Path).(bool)
				values = append(values, check(checked, item.Label))
			}
			d.row(strings.Join(values, "  "))
		case "checklist":
			renderChecklist(d, reporttemplate.Get(data, block.Path), block.Items, block.Columns)
		case "table", "repeater":
			renderTemplateTable(d, reporttemplate.Get(data, block.Path), block)
		case "signatures":
			if len(block.Items) > 0 {
				renderTemplateSignatures(d, data, block.Items)
			} else {
				d.signatures(model.Data(data))
			}
		case "photos":
			if err := renderTemplatePhotos(d, r, photoPath, largePhotos); err != nil {
				return nil, err
			}
			photosRendered = true
		case "pageBreak":
			d.page()
			if block.Title != "" {
				parts := []string{}
				for _, item := range block.Items {
					if value := templateValue(tpl, data, item); value != "" || item.PreserveEmpty {
						parts = append(parts, value)
					}
				}
				d.header(block.Title, strings.Join(parts, " · "), logo)
			}
		}
	}
	if len(r.Photos) > 0 && !photosRendered {
		if err := renderTemplatePhotos(d, r, photoPath, largePhotos); err != nil {
			return nil, err
		}
	}
	var metadata signatureMetadata
	if signer != nil {
		metadata = reportSignatureMetadata(r, tpl, signatureContact)
	}
	return finishTemplatePDF(d, signer, metadata)
}

func cleanTemplateList(value any) []string {
	out := []string{}
	switch list := value.(type) {
	case []any:
		for _, entry := range list {
			if text := strings.TrimSpace(reporttemplate.Display(entry)); text != "" {
				out = append(out, text)
			}
		}
	case []string:
		for _, entry := range list {
			if text := strings.TrimSpace(entry); text != "" {
				out = append(out, text)
			}
		}
	}
	return out
}

func templateListPreservingRows(value any) []string {
	result := []string{}
	switch list := value.(type) {
	case []any:
		for _, entry := range list {
			result = append(result, reporttemplate.Display(entry))
		}
	case []string:
		result = append(result, list...)
	}
	return result
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
func templateRowLabel(data map[string]any, item reporttemplate.PDFItem) string {
	if item.Format != "checkedDetail" || len(item.Paths) < 1 {
		return item.Label
	}
	checked, _ := reporttemplate.Get(data, item.Paths[0]).(bool)
	return check(checked, item.Label)
}

func templateValue(tpl *reporttemplate.Template, data map[string]any, item reporttemplate.PDFItem) string {
	if item.Value != "" {
		return item.Value
	}
	paths := item.Paths
	if len(paths) == 0 && item.Path != "" {
		paths = []string{item.Path}
	}
	values := make([]any, len(paths))
	for i, path := range paths {
		values[i] = reporttemplate.Get(data, path)
	}
	var result string
	if len(values) > 0 {
		result = reporttemplate.Display(values[0])
	}
	switch item.Format {
	case "date":
		result = model.Date(result)
	case "time":
		result = timeVal(result)
	case "duration":
		if len(values) >= 2 {
			result = duration(reporttemplate.Display(values[0]), reporttemplate.Display(values[1]))
		}
	case "dateRangeDuration":
		if len(values) >= 3 {
			date := model.Date(reporttemplate.Display(values[0]))
			begin, end := reporttemplate.Display(values[1]), reporttemplate.Display(values[2])
			result = date + " · " + begin + " – " + end + " · " + duration(begin, end)
		}
	case "endDuration":
		if len(values) >= 2 {
			begin, end := reporttemplate.Display(values[0]), reporttemplate.Display(values[1])
			result = timeVal(end)
			if elapsed := duration(begin, end); elapsed != "" {
				result += " " + elapsed
			}
		}
	case "checkedDetail":
		if len(values) >= 2 {
			checked, _ := values[0].(bool)
			if checked {
				result = reporttemplate.Display(values[1])
			} else {
				result = ""
			}
		}
	case "period":
		if len(values) >= 2 {
			begin, end := reporttemplate.Display(values[0]), reporttemplate.Display(values[1])
			result = timeVal(begin) + " – " + timeVal(end)
			if elapsed := duration(begin, end); elapsed != "" {
				result += " " + elapsed
			}
		}
	case "curtain":
		if len(values) >= 2 {
			result = "geprüft: " + timeVal(reporttemplate.Display(values[0])) + " · herabgelassen: " + timeVal(reporttemplate.Display(values[1]))
		}
	case "options":
		if len(paths) > 0 {
			for _, field := range tpl.Schema.Fields {
				if field.Path == paths[0] {
					checks := []string{}
					for _, option := range field.Options {
						checks = append(checks, check(option.Value == result, option.Label))
					}
					result = strings.Join(checks, "  ")
					break
				}
			}
		}
	case "list", "commaList":
		list := []string{}
		if len(values) > 0 {
			if raw, ok := values[0].([]any); ok {
				for _, entry := range raw {
					if text := strings.TrimSpace(reporttemplate.Display(entry)); text != "" {
						list = append(list, text)
					}
				}
			}
		}
		separator := "\n"
		if item.Format == "commaList" {
			separator = ", "
		}
		result = strings.Join(list, separator)
	case "yes":
		result = yes(result)
	case "checked":
		checked, _ := values[0].(bool)
		if checked {
			result = "Ja"
		} else {
			result = ""
		}
	case "count":
		if len(values) > 0 {
			if raw, ok := values[0].([]any); ok {
				count := 0
				for _, entry := range raw {
					if strings.TrimSpace(reporttemplate.Display(entry)) != "" {
						count++
					}
				}
				result = strconv.Itoa(count)
			}
		}
	}
	if len(values) > 1 && item.Format == "" {
		pieces := []string{}
		for _, value := range values {
			if text := reporttemplate.Display(value); text != "" {
				pieces = append(pieces, text)
			}
		}
		result = strings.Join(pieces, item.Separator)
	}
	if result != "" {
		result = item.Prefix + result + item.Suffix
	}
	if item.Format != "" || len(item.Paths) > 0 {
		return result
	}
	value := reporttemplate.Get(data, item.Path)
	for _, field := range tpl.Schema.Fields {
		if field.Path != item.Path {
			continue
		}
		switch field.Type {
		case "date":
			return model.Date(reporttemplate.Display(value))
		case "time":
			return timeVal(reporttemplate.Display(value))
		case "select":
			for _, option := range field.Options {
				if option.Value == reporttemplate.Display(value) {
					return option.Label
				}
			}
		}
		break
	}
	return reporttemplate.Display(value)
}
func renderCompactChecklistRow(d *doc, columns int, values []string) {
	cellWidth := (right - left) / float64(columns)
	lines := make([][]string, len(values))
	maxLines := 1
	for i, value := range values {
		lines[i] = wrap(value, cellWidth-10, 8)
		maxLines = max(maxLines, len(lines[i]))
	}
	height := float64(maxLines)*9 + 5
	d.need(height)
	for i, itemLines := range lines {
		x := left + float64(i)*cellWidth
		d.rect(x, d.y-height, cellWidth, height, false, .82, .82, .84)
		for line, text := range itemLines {
			d.text(x+5, d.y-10-float64(line)*9, 8, text, false, .11, .11, .12)
		}
	}
	d.y -= height
}

func renderChecklist(d *doc, value any, declared []reporttemplate.PDFItem, columns int) {
	if len(declared) > 0 {
		m, _ := value.(map[string]any)
		values := make([]string, 0, len(declared))
		for _, item := range declared {
			v := reporttemplate.Get(m, item.Path)
			checked, _ := v.(bool)
			values = append(values, check(checked, item.Label))
		}
		if columns < 1 {
			columns = 1
		}
		for i := 0; i < len(values); i += columns {
			chunk := values[i:min(i+columns, len(values))]
			if columns > 1 {
				renderCompactChecklistRow(d, columns, chunk)
			} else {
				d.row(chunk...)
			}
		}
		return
	}
	switch list := value.(type) {
	case []any:
		for _, item := range list {
			d.row(check(true, reporttemplate.Display(item)))
		}
	case map[string]any:
		keys := make([]string, 0, len(list))
		for key := range list {
			keys = append(keys, key)
		}
		slicesSort(keys)
		for _, key := range keys {
			checked, _ := list[key].(bool)
			d.row(check(checked, key))
		}
	default:
		d.row(check(false, "Keine Auswahl"))
	}
}
func slicesSort(values []string) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && values[j] < values[j-1]; j-- {
			values[j], values[j-1] = values[j-1], values[j]
		}
	}
}
func renderTemplateTable(d *doc, value any, block reporttemplate.PDFBlock) {
	fields := block.Fields
	if len(fields) == 0 {
		fields = block.Items
	}
	if len(block.Header) > 0 {
		d.rowWidths(block.Widths, block.Header...)
	} else if len(fields) > 0 {
		head := make([]string, len(fields))
		for i, f := range fields {
			head[i] = f.Label
		}
		d.rowWidths(block.Widths, head...)
	}
	rows, _ := value.([]any)
	for index, raw := range rows {
		row, _ := raw.(map[string]any)
		values := make([]string, len(fields))
		for i, field := range fields {
			values[i] = reporttemplate.Display(reporttemplate.Get(row, field.Path))
		}
		if block.FlagPath != "" {
			if flagged, _ := reporttemplate.Get(row, block.FlagPath).(bool); flagged && len(values) > 0 {
				values[0] += block.FlagSuffix
			}
		}
		if block.Numbered {
			values = append([]string{strconv.Itoa(index + 1)}, values...)
		}
		d.rowWidths(block.Widths, values...)
	}
	if len(rows) == 0 {
		d.row("Keine Einträge")
	}
}
func renderTemplateSignatures(d *doc, data map[string]any, items []reporttemplate.PDFItem) {
	if len(items) == 0 {
		return
	}
	d.need(110)
	width := (right - left) / float64(len(items))
	pathPattern := regexp.MustCompile(`([ML])\s*(-?[0-9.]+)\s+(-?[0-9.]+)`)
	for index, item := range items {
		x := left + float64(index)*width
		d.rect(x, d.y-100, width, 100, false, .8, .8, .83)
		d.text(x+5, d.y-13, 9, item.Label, true, .1, .1, .1)
		if len(item.MetaPaths) > 0 {
			meta := []string{}
			for _, path := range item.MetaPaths {
				meta = append(meta, reporttemplate.Display(reporttemplate.Get(data, path)))
			}
			d.text(x+5, d.y-26, 9, strings.Join(meta, " bis "), false, .1, .1, .1)
		}
		if item.NamePath != "" {
			d.text(x+5, d.y-92, 8, reporttemplate.Display(reporttemplate.Get(data, item.NamePath)), false, .3, .3, .3)
		}
		var signature model.Signature
		raw, _ := json.Marshal(reporttemplate.Get(data, item.Path))
		if json.Unmarshal(raw, &signature) != nil || signature.Width <= 0 || signature.Height <= 0 {
			continue
		}
		scale := min((width-10)/float64(signature.Width), 53/float64(signature.Height))
		d.cmd("0.06 0.13 0.29 RG 1.5 w 1 J 1 j")
		for _, path := range signature.Paths {
			started := false
			for _, match := range pathPattern.FindAllStringSubmatch(path, -1) {
				px, _ := strconv.ParseFloat(match[2], 64)
				py, _ := strconv.ParseFloat(match[3], 64)
				if match[1] == "M" || !started {
					d.cmd("%.2f %.2f m", x+5+px*scale, d.y-30-py*scale)
					started = true
				} else {
					d.cmd("%.2f %.2f l", x+5+px*scale, d.y-30-py*scale)
				}
			}
			if started {
				d.cmd("S")
			}
		}
	}
	d.y -= 100
}

func renderTemplatePhotos(d *doc, r *model.Report, photoPath func(string) string, large bool) error {
	if len(r.Photos) == 0 {
		return nil
	}
	if photoPath == nil {
		return fmt.Errorf("Fotopfad-Auflösung fehlt")
	}
	d.page()
	d.section(fmt.Sprintf("Fotos (%d)", len(r.Photos)))
	for i, p := range r.Photos {
		n, w, h, err := d.reportPhoto(p, photoPath)
		if err != nil {
			return err
		}
		if large {
			drawTemplatePhoto(d, n, w, h, p.Caption, i+1)
			continue
		}
		scale := min(250/w, 245/h)
		w *= scale
		h *= scale
		d.need(h + 30)
		d.drawImage(n, left, d.y-h, w, h)
		d.y -= h + 5
		d.row(p.Caption)
	}
	return nil
}

const (
	photoGap         = 8.0
	photoCaptionGap  = 4.0
	photoCaptionFont = 10.0
	photoCaptionLine = 12.0
	photoMaxHeight   = 520.0
	photoMinHeight   = 120.0
)

func drawTemplatePhoto(d *doc, name string, w, h float64, caption string, number int) {
	width := right - left
	lines := wrapPhotoCaption(caption, width)
	usable := pageH - 40 - bottom
	if number == 1 {
		usable = d.y - bottom // Keep the first image with the section heading.
	}
	budget := usable - photoGap - photoCaptionGap
	minHeight := min(photoMinHeight, h*width/w)
	firstPageLines := min(len(lines), int((budget-minHeight)/photoCaptionLine))
	scale := min(width/w, min(photoMaxHeight, budget-float64(firstPageLines)*photoCaptionLine)/h)
	w, h = w*scale, h*scale
	if number > 1 {
		d.need(photoGap + h + photoCaptionGap + float64(firstPageLines)*photoCaptionLine)
	}
	d.y -= photoGap + h
	d.drawImage(name, left, d.y, w, h)
	d.y -= photoCaptionGap
	drawPhotoCaptionLines(d, lines[:firstPageLines])

	// Preserve all text even if an exceptionally long caption cannot fit next
	// to a usable image on a whole page. Identify the photo on continuation pages.
	for rest := lines[firstPageLines:]; len(rest) > 0; {
		d.page()
		d.text(left, d.y-10, photoCaptionFont, fmt.Sprintf("Bildunterschrift zu Foto %d (Fortsetzung)", number), true, .11, .11, .12)
		d.y -= 2 * photoCaptionLine
		count := min(len(rest), int((d.y-bottom)/photoCaptionLine))
		drawPhotoCaptionLines(d, rest[:count])
		rest = rest[count:]
	}
}

func drawPhotoCaptionLines(d *doc, lines []string) {
	for _, line := range lines {
		d.text(left, d.y-9, photoCaptionFont, line, false, .11, .11, .12)
		d.y -= photoCaptionLine
	}
}

func wrapPhotoCaption(caption string, maxWidth float64) []string {
	if strings.TrimSpace(caption) == "" {
		return []string{"–"}
	}
	var lines []string
	var line strings.Builder
	lineWidth := 0.0
	flush := func() {
		lines = append(lines, line.String())
		line.Reset()
		lineWidth = 0
	}
	space := headerWidth(" ", photoCaptionFont)
	for _, paragraph := range strings.Split(caption, "\n") {
		for _, word := range strings.Fields(paragraph) {
			wordWidth := headerWidth(word, photoCaptionFont)
			if line.Len() > 0 {
				if lineWidth+space+wordWidth > maxWidth {
					flush()
				} else {
					line.WriteByte(' ')
					lineWidth += space
				}
			}
			if wordWidth <= maxWidth {
				line.WriteString(word)
				lineWidth += wordWidth
				continue
			}
			for _, r := range word {
				glyph := helveticaGlyphWidth(r) * photoCaptionFont / 1000
				if line.Len() > 0 && lineWidth+glyph > maxWidth {
					flush()
				}
				line.WriteRune(r)
				lineWidth += glyph
			}
		}
		flush()
	}
	return lines
}

func finishTemplatePDF(d *doc, signer *pdfSigner, metadata signatureMetadata) ([]byte, error) {
	d.finishPage()
	if d.err != nil {
		return nil, fmt.Errorf("%w: %w", ErrEncryption, d.err)
	}
	var kids strings.Builder
	for _, id := range d.pages {
		fmt.Fprintf(&kids, "%d 0 R ", id)
	}
	d.objs[1] = []byte(fmt.Sprintf("<< /Type /Pages /Count %d /Kids [%s] >>", len(d.pages), kids.String()))
	encryptID := 0
	var fileID []byte
	if d.crypt != nil {
		dict := fmt.Sprintf("<< /Filter /Adobe.PubSec /SubFilter /adbe.pkcs7.s5 /V 4 /P -1 /CF << /DefaultCryptFilter << /Type /CryptFilter /CFM /AESV2 /AuthEvent /DocOpen /Length 128 /Recipients [<%s>] /EncryptMetadata true >> >> /StmF /DefaultCryptFilter /StrF /DefaultCryptFilter >>", hex.EncodeToString(d.crypt.recipientCMS))
		encryptID = d.obj([]byte(dict))
		var err error
		fileID, err = randomBytes(d.crypt.rand, 16)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrEncryption, err)
		}
	}
	var signature signaturePlaceholder
	if signer != nil {
		var err error
		signature, err = signer.addField(d, time.Now(), metadata)
		if err != nil {
			return nil, err
		}
	}
	var out bytes.Buffer
	if signer != nil {
		out.WriteString("%PDF-1.7\n%\xe2\xe3\xcf\xd3\n")
	} else if d.crypt != nil {
		out.WriteString("%PDF-1.6\n%\xe2\xe3\xcf\xd3\n")
	} else {
		out.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
	}
	offsets := []int{0}
	signatureStart := 0
	for i, object := range d.objs {
		offsets = append(offsets, out.Len())
		fmt.Fprintf(&out, "%d 0 obj\n", i+1)
		if i+1 == signature.object {
			signatureStart = out.Len()
		}
		out.Write(object)
		out.WriteString("\nendobj\n")
	}
	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(offsets))
	for _, offset := range offsets[1:] {
		fmt.Fprintf(&out, "%010d 00000 n \n", offset)
	}
	if encryptID != 0 {
		id := hex.EncodeToString(fileID)
		fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R /Encrypt %d 0 R /ID [<%s> <%s>] >>\nstartxref\n%d\n%%%%EOF\n", len(offsets), encryptID, id, id, xref)
	} else {
		fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets), xref)
	}
	raw := out.Bytes()
	if signer != nil {
		if err := signer.fillSignature(raw, signatureStart, signature); err != nil {
			return nil, fmt.Errorf("%w: %w", ErrSigning, err)
		}
	}
	return raw, nil
}
