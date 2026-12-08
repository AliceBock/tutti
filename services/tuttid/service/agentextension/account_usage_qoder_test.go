package agentextension

import (
	"encoding/json"
	"testing"
)

func TestDecodeQoderUsageProjectsExactCredits(t *testing.T) {
	quota, err := decodeQoderUsage(json.RawMessage(`{
		"usage": {
			"userId":"discarded",
			"userQuota":{"total":100,"remaining":0,"unit":"credits"},
			"addOnQuota":{"total":50,"remaining":12.5,"unit":"credits"},
			"orgResourcePackage":{"cap":50,"remaining":25,"unit":"credits","available":true}
		},
		"session":{"total_credits": 6}
	}`))
	if err != nil || quota == nil {
		t.Fatalf("quota = %+v, error = %v", quota, err)
	}
	if quota.QuotaType != "credits" || *quota.AmountRemaining != 37.5 ||
		*quota.AmountLimit != 200 || quota.PercentRemaining != 18.75 || quota.ResetsAtUnixMS != nil {
		t.Fatalf("incorrect aggregate credits: %+v", quota)
	}
}

func TestDecodeQoderUsageDistinguishesZeroAndUnavailable(t *testing.T) {
	for _, scenario := range []struct {
		name, payload string
		wantZero      bool
	}{
		{"zero from provider", `{"usage":{"userQuota":{"total":0,"remaining":0,"unit":"credits"}}}`, true},
		{"session only", `{"usage":null,"session":{"total_credits":2}}`, false},
		{"partial balance", `{"usage":{"userQuota":{"total":100,"remaining":20,"unit":"credits"},"addOnQuota":{"total":10,"unit":"credits"}}}`, false},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			quota, err := decodeQoderUsage(json.RawMessage(scenario.payload))
			if err != nil {
				t.Fatal(err)
			}
			if !scenario.wantZero {
				if quota != nil {
					t.Fatalf("missing account balance appeared as quota %+v", quota)
				}
				return
			}
			if quota == nil || quota.AmountRemaining == nil || *quota.AmountRemaining != 0 ||
				quota.AmountLimit == nil || *quota.AmountLimit != 0 || quota.PercentRemaining != 0 {
				t.Fatalf("explicit zero balance lost: %+v", quota)
			}
		})
	}
}
