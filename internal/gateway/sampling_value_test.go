package gateway

import (
	"slices"
	"testing"
)

func TestRefusedSamplingIgnoresValueRejection(t *testing.T) {
	tempBody := []byte(`{"model":"m1","temperature":1.5,"top_p":2.0}`)
	valueErr := []byte(`{"error":{"message":"'1.5' is not supported for 'temperature' on this model. Supported range: 0 to 1."}}`)
	if got := refusedSampling(400, valueErr, tempBody); len(got) != 0 {
		t.Fatalf("refusedSampling matched value-specific temperature error: got %v, want empty", got)
	}

	topPValueErr := []byte(`{"error":{"message":"'2.0' is not supported for 'top_p' on this model."}}`)
	if got := refusedSampling(400, topPValueErr, tempBody); len(got) != 0 {
		t.Fatalf("refusedSampling matched value-specific top_p error: got %v, want empty", got)
	}

	// Genuine parameter-level rejection still triggers sampling strip.
	paramErr := []byte(`{"error":{"message":"Unsupported parameter: 'temperature'"}}`)
	if got := refusedSampling(400, paramErr, tempBody); !slices.Equal(got, []string{"temperature"}) {
		t.Fatalf("refusedSampling missed parameter-level rejection: got %v, want [temperature]", got)
	}

	// Optional fields like service_tier still match valueRejectedForField.
	tierBody := []byte(`{"model":"m1","service_tier":"priority"}`)
	tierErr := []byte(`{"error":{"message":"'priority' is not supported for 'service_tier' on this model"}}`)
	if got := refusedFields(400, tierErr, tierBody, []string{"service_tier"}); !slices.Equal(got, []string{"service_tier"}) {
		t.Fatalf("refusedFields regressed service_tier value rejection: got %v, want [service_tier]", got)
	}
}
