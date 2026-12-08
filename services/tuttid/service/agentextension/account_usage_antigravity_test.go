package agentextension

import (
	"testing"
	"time"
)

func TestDecodeAntigravityAccountUsage(t *testing.T) {
	resetTime := time.Date(2026, 12, 13, 7, 3, 10, 0, time.UTC).UnixMilli()
	quotas, err := decodeAntigravityAccountUsage([]byte(`{
		"status":"SUCCESS",
		"response":"Presentation text, unrelated to the structured quota data",
		"command":{"name":"usage","data":{"groups":[
			{"name":"Gemini Models","buckets":[
				{"window":"weekly","remaining_fraction":0.64,"reset_time":"2026-12-13T07:03:10Z"},
				{"window":"5h","remaining_fraction":0.5}
			]},
			{"name":"Claude and GPT models","buckets":[
				{"window":"weekly","remaining_fraction":0},
				{"window":"5h","disabled":true,"remaining_fraction":1}
			]}
		]}}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(quotas) != 3 {
		t.Fatalf("got %d active quota rows, want 3", len(quotas))
	}
	expected := []struct {
		group, window string
		remaining     float64
	}{
		{"Gemini Models", "weekly", 64},
		{"Gemini Models", "session", 50},
		{"Claude and GPT models", "weekly", 0},
	}
	for i, want := range expected {
		got := quotas[i]
		if got.ModelName != want.group || got.QuotaType != want.window || got.PercentRemaining != want.remaining {
			t.Errorf("quota %d = %+v, want %+v", i, got, want)
		}
	}
	if got := quotas[0].ResetsAtUnixMS; got == nil || *got != resetTime {
		t.Errorf("weekly quota reset = %v, want %d", got, resetTime)
	}
}

func TestDecodeAntigravityAccountUsageRejectsInvalidActiveBucket(t *testing.T) {
	for _, bucket := range []string{
		`{"window":"weekly"}`,
		`{"window":"weekly","remaining_fraction":1.25}`,
		`{"window":"weekly","remaining_fraction":0.5,"reset_time":"tomorrow"}`,
	} {
		raw := `{"status":"SUCCESS","command":{"name":"usage","data":{"groups":[{"name":"Gemini Models","buckets":[` + bucket + `]}]}}}`
		if _, err := decodeAntigravityAccountUsage([]byte(raw)); err == nil {
			t.Errorf("accepted invalid bucket %s", bucket)
		}
	}
}
