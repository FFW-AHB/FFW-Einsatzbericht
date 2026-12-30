package reporttemplate

import (
	"errors"
	"ffw-einsatzbericht/internal/model"
	"fmt"
	"strings"
	"time"
)

const dateLayout = "2006-01-02"
const timeLayout = "15:04:05"

func parseCalendarDate(value string) (time.Time, bool) {
	d, err := time.Parse(dateLayout, value)
	return d, err == nil && d.Format(dateLayout) == value
}

func parseClockTime(value string) (time.Time, bool) {
	if len(value) == 5 {
		value += ":00"
	}
	t, err := time.Parse(timeLayout, value)
	return t, err == nil && t.Format(timeLayout) == value
}

func periodEndBeforeStart(rule Rule, data map[string]any) bool {
	end, endOK := parseCalendarDate(Display(Get(data, rule.LeftDate)))
	start, startOK := parseCalendarDate(Display(Get(data, rule.RightDate)))
	if !endOK || !startOK {
		return false
	}
	if !end.Equal(start) {
		return end.Before(start)
	}
	endTime, endOK := parseClockTime(Display(Get(data, rule.Left)))
	startTime, startOK := parseClockTime(Display(Get(data, rule.Right)))
	return endOK && startOK && endTime.Before(startTime)
}

func validateDateMapping(c Computed, fields map[string]Field) error {
	var types []string
	switch c.Op {
	case "dateRange":
		types = []string{"date", "date"}
	case "dateTime":
		types = []string{"date", "time"}
	case "dateTimeDuration":
		types = []string{"date", "time", "date", "time"}
	}
	if len(c.Paths) != len(types) || c.Separator != "" {
		return errors.New("Ungültige Datums-/Zeit-Mapping-Parameter")
	}
	for i, path := range c.Paths {
		if fields[path].Type != types[i] {
			return fmt.Errorf("Mapping-Bindung %q benötigt den Feldtyp %s", path, types[i])
		}
	}
	return nil
}

func dateMapping(c Computed, data map[string]any) string {
	text := func(i int) string { return Display(Get(data, c.Paths[i])) }
	join := func(sep string, values ...string) string {
		parts := make([]string, 0, len(values))
		for _, v := range values {
			if v != "" {
				parts = append(parts, v)
			}
		}
		return strings.Join(parts, sep)
	}
	switch c.Op {
	case "dateRange":
		if len(c.Paths) == 2 {
			start, end := model.Date(text(0)), model.Date(text(1))
			if start == end {
				return start
			}
			return join(" - ", start, end)
		}
	case "dateTime":
		if len(c.Paths) == 2 {
			date, clock := text(0), text(1)
			if _, dateOK := parseCalendarDate(date); dateOK {
				if _, clockOK := parseClockTime(clock); clockOK {
					return model.Date(date) + " " + clock + " Uhr"
				}
			}
		}
	case "dateTimeDuration":
		if len(c.Paths) != 4 {
			return ""
		}
		startDate, startDateOK := parseCalendarDate(text(0))
		startTime, startTimeOK := parseClockTime(text(1))
		endDate, endDateOK := parseCalendarDate(text(2))
		endTime, endTimeOK := parseClockTime(text(3))
		if startDateOK && startTimeOK && endDateOK && endTimeOK {
			// Forms capture civil times, without timezone or DST metadata.
			seconds := endDate.Unix() - startDate.Unix() + endTime.Unix() - startTime.Unix()
			if seconds >= 0 {
				return fmt.Sprintf("%d:%02d h", seconds/3600, seconds/60%60)
			}
		}
	}
	return ""
}
