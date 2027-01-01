package polls

import "testing"

func TestFormats(t *testing.T) {
	for _, tc := range []struct {
		format, x, y string
		ok           bool
	}{
		{"date", "2027-02-29", "2027-02-01", false},
		{"date", "2028-02-29", "2027-02-01", true},
		{"time", "24:00", "12:00", false},
		{"time", "13:00", "13:00", false},
		{"time", "12:00", "00:00", true},
		{"weekday", "Monday", "Friday", true},
		{"weekday", "Monday", "Mondays", false},
		{"datetime-local", "2027-01-12T20:00", "2027-01-13T13:00", true},
	} {
		d := draft{input: input{Question: "When?", Options: []string{tc.x, tc.y}}, Rules: rules{Format: tc.format}}
		if (d.validate() == nil) != tc.ok {
			t.Errorf("validation mismatch %+v", tc)
		}
		if tc.format == "datetime-local" && d.Options[0] != "Tue, 12 Jan 2027 · 8:00 PM IST" {
			t.Fatal(d.Options)
		}
	}
}
func TestBallots(t *testing.T) {
	p := poll{Rules: rules{Min: 2, Max: 2}, Options: make([]option, 3)}
	for _, s := range []string{"A", "AA", "ABC", "AD", "aB", "é"} {
		if _, ok := p.normalize(s); ok {
			t.Fatal(s)
		}
	}
	if v, ok := p.normalize("BA"); !ok || v != "AB" {
		t.Fatal(v)
	}
	p.Rules = rules{Kind: "ranking"}
	if v, ok := p.normalize("BAC"); !ok || v != "BAC" || p.points(v, "A") != 2 || p.points(v, "B") != 3 || p.points(v, "C") != 1 {
		t.Fatal(v)
	}
	if _, ok := p.normalize("AB"); ok {
		t.Fatal("incomplete ranking")
	}
	p.Rules = rules{}
	if _, ok := p.normalize("AB"); ok {
		t.Fatal("legacy multi-vote")
	}
}
