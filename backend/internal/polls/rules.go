package polls

import (
	"errors"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// Rules are immutable after creation. Missing rules denote a legacy single-choice poll.
type rules struct {
	Kind   string `json:"kind" bson:"kind"`
	Format string `json:"format" bson:"format"`
	Min    int    `json:"min" bson:"min"`
	Max    int    `json:"max" bson:"max"`
	Low    string `json:"low" bson:"low"`
	High   string `json:"high" bson:"high"`
}
type draft struct {
	Duration *int       `json:"durationMinutes"`
	EndsAt   *time.Time `json:"endsAt"`
	input
	Rules rules `json:"rules"`
}

func (d *draft) validate() error {
	r := &d.Rules
	if r.Kind == "" {
		r.Kind = "choice"
	}
	if r.Format == "" {
		r.Format = "text"
	}
	if r.Min == 0 && r.Max == 0 {
		r.Min = 1
		r.Max = 1
	}
	bad := errors.New("Check the poll type, format and selection limits.")
	if r.Min < 1 || r.Max < r.Min || r.Max > len(d.Options) {
		return bad
	}
	switch r.Kind {
	case "choice":
	case "rating":
		if len(d.Options) != 5 || r.Max != 1 {
			return bad
		}
		for i := range d.Options {
			d.Options[i] = string(rune('1'+i)) + " ★"
		}
	case "ranking":
		if r.Max != 1 {
			return bad
		}
	default:
		return bad
	}
	if r.Kind != "choice" && r.Format != "text" {
		return bad
	}
	r.Low = strings.TrimSpace(r.Low)
	r.High = strings.TrimSpace(r.High)
	if (r.Kind != "rating" && (r.Low != "" || r.High != "")) || utf8.RuneCountInString(r.Low) > 32 || utf8.RuneCountInString(r.High) > 32 {
		return bad
	}
	if err := d.input.validate(); err != nil {
		return err
	}
	// Schedule options are labels in a fixed IST zone. Never shift dates to viewer time.
	for i, value := range d.Options {
		var layout, display string
		switch r.Format {
		case "text":
			continue
		case "weekday":
			valid := false
			for j := 0; j < 7; j++ {
				if value == time.Weekday(j).String() {
					valid = true
				}
			}
			if !valid {
				return bad
			}
			continue
		case "date":
			layout, display = "2006-01-02", "Mon, 2 Jan 2006"
		case "time":
			layout, display = "15:04", "3:04 PM IST"
		case "datetime-local":
			layout, display = "2006-01-02T15:04", "Mon, 2 Jan 2006 · 3:04 PM IST"
		default:
			return bad
		}
		t, err := time.Parse(layout, value)
		if err != nil || t.Format(layout) != value || (r.Format != "time" && t.Year() == 0) {
			return errors.New("Use valid dates and times, to the minute.")
		}
		d.Options[i] = t.Format(display)
	}
	return nil
}
func (p poll) counted() bool { return p.Rules.Kind == "ranking" || p.Rules.Max > 1 }

// IDs are single ASCII letters A–J. Canonicalise sets while preserving ranked order.
func (p poll) normalize(s string) (string, bool) {
	lo, hi := p.Rules.Min, p.Rules.Max
	if hi == 0 {
		lo, hi = 1, 1
	}
	if p.Rules.Kind == "ranking" {
		lo, hi = len(p.Options), len(p.Options)
	}
	if len(s) < lo || len(s) > hi {
		return "", false
	}
	ids := strings.Split(s, "")
	seen := map[string]bool{}
	for _, id := range ids {
		if len(id) != 1 || id[0] < 'A' || int(id[0]-'A') >= len(p.Options) || seen[id] {
			return "", false
		}
		seen[id] = true
	}
	if p.Rules.Kind != "ranking" {
		sort.Strings(ids)
	}
	return strings.Join(ids, ""), true
}
