package pricing

import "testing"

func TestCostMicroIDR(t *testing.T) {
	// 1000 prompt @ $5/M + 500 completion @ $15/M = $0.005 + $0.0075 = $0.0125
	// markup 30% -> $0.01625
	// USD->IDR = 16500 -> 268.125 IDR
	// micro = 268_125_000 (rounded)
	micro, costUSD := CostMicroIDR(1000, 500, 5, 15, 16500, 30)
	if costUSD != 0.0125 {
		t.Fatalf("costUSD: got %v want 0.0125", costUSD)
	}
	if micro < 268_125_000-50 || micro > 268_125_000+50 {
		t.Fatalf("micro: got %d, want ~268125000", micro)
	}
}

func TestEstimatePromptTokens(t *testing.T) {
	if EstimatePromptTokens("") != 0 {
		t.Fatalf("empty must be 0")
	}
	got := EstimatePromptTokens("hello world this is a prompt")
	if got < 4 || got > 14 {
		t.Fatalf("estimate out of range: %d", got)
	}
}
