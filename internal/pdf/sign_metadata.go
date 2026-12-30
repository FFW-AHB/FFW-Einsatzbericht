package pdf

import (
	"strings"
	"time"

	"ffw-einsatzbericht/internal/model"
	"ffw-einsatzbericht/internal/reporttemplate"
)

type signatureMetadata struct {
	contact, reason, location string
}

func reportSignatureMetadata(r *model.Report, tpl *reporttemplate.Template, contact string) signatureMetadata {
	data := map[string]any(r.Data)
	text := func(path string) string {
		value, _ := reporttemplate.Get(data, path).(string)
		return strings.TrimSpace(value)
	}

	var subtype, date, title, location string
	if tpl.Core {
		date = text("datum")
		switch tpl.LegacyType {
		case "einsatz":
			code := text("einsatzart")
			for _, field := range tpl.Schema.Fields {
				if field.Path == "einsatzart" {
					for _, option := range field.Options {
						if option.Value == code && code != "" {
							subtype = option.Label
							break
						}
					}
					break
				}
			}
			location = text("ort")
		case "sicherheitswache":
			title = text("veranstaltung")
			location = firstNonEmpty(text("veranstaltungsort"), text("ort"))
		case "uebung":
			title = text("thema")
		}
	} else {
		// Use only declared bindings to stored fields, not conventions from
		// built-ins, computed display values, or generated report labels.
		titlePaths, datePaths := map[string]bool{}, map[string]bool{}
		if len(tpl.PDF.Subtitle) == 0 {
			titlePaths[tpl.PDF.SubtitlePath] = true
		}
		for _, item := range tpl.PDF.Subtitle {
			if item.Value != "" || len(item.Paths) > 1 || (item.When != nil && !reporttemplate.Evaluate(*item.When, data)) {
				continue
			}
			path := item.Path
			if len(item.Paths) == 1 {
				path = item.Paths[0]
			}
			switch item.Format {
			case "":
				titlePaths[path] = true
			case "date":
				datePaths[path] = true
			}
		}
		if tpl.PDF.FooterDatePath != "" {
			datePaths = map[string]bool{tpl.PDF.FooterDatePath: true}
		}
		var titles, dates, locations []string
		for _, field := range tpl.Schema.Fields {
			switch field.Type {
			case "date":
				if datePaths[field.Path] {
					dates = append(dates, field.Path)
				}
			case "text", "textarea":
				if field.Action == "insertLocation" {
					locations = append(locations, field.Path)
				} else if titlePaths[field.Path] {
					titles = append(titles, field.Path)
				}
			}
		}
		readUnique := func(paths []string) string {
			if len(paths) == 1 {
				return text(paths[0])
			}
			return ""
		}
		date, title, location = readUnique(dates), readUnique(titles), readUnique(locations)
	}

	formattedDate := ""
	if day, err := time.Parse(time.DateOnly, date); err == nil {
		formattedDate = day.Format("02.01.2006")
	}
	return signatureMetadata{
		contact:  contact,
		reason:   strings.Join(model.Clean([]string{tpl.Name, subtype, formattedDate, title}), " · "),
		location: location,
	}
}
