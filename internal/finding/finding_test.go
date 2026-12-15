package finding

import (
	"encoding/json"
	"testing"
)

func TestSeverityRoundTrip(t *testing.T) {
	for s := Info; s <= Critical; s++ {
		b, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		var got Severity
		if err := json.Unmarshal(b, &got); err != nil || got != s {
			t.Fatalf("round trip %v: got %v, err %v", s, got, err)
		}
	}
	if _, err := ParseSeverity("urgent"); err == nil {
		t.Fatal("expected error for unknown severity")
	}
}

func TestFingerprintIgnoresLinesAndOrder(t *testing.T) {
	a := Finding{RuleID: "MIG005", Locations: []Location{
		{File: "m/1.sql", Line: 3, Object: "users"},
		{File: "m/2.sql", Line: 9},
	}}
	b := Finding{RuleID: "MIG005", Locations: []Location{
		{File: "m/2.sql", Line: 40},
		{File: "m/1.sql", Line: 1, Object: "users"},
	}}
	if a.ComputeFingerprint() != b.ComputeFingerprint() {
		t.Fatal("fingerprint must not depend on line numbers or location order")
	}
	c := a
	c.RuleID = "MIG006"
	if a.ComputeFingerprint() == c.ComputeFingerprint() {
		t.Fatal("fingerprint must depend on rule id")
	}
}

func TestSort(t *testing.T) {
	fs := []Finding{
		{RuleID: "B", Severity: Low},
		{RuleID: "A", Severity: High, Locations: []Location{{File: "b.sql"}}},
		{RuleID: "A", Severity: High, Locations: []Location{{File: "a.sql"}}},
	}
	Sort(fs)
	if fs[0].Locations[0].File != "a.sql" || fs[1].Locations[0].File != "b.sql" || fs[2].RuleID != "B" {
		t.Fatalf("unexpected order: %+v", fs)
	}
}
