// Package pricing converts upstream USD prices to user IDR (with markup).
package pricing

import "math"

// CostMicroIDR computes the user's charge in micro-IDR for a chat request.
//
//	cost_usd       = in_tokens  * priceIn  / 1M  +  out_tokens * priceOut / 1M
//	cost_idr_micro = round( cost_usd * usd_to_idr * (1 + markup%/100) * 1_000_000 )
func CostMicroIDR(promptTokens, completionTokens int, priceInUSDPer1M, priceOutUSDPer1M, usdToIDR, markupPercent float64) (int64, float64) {
	costUSD := float64(promptTokens)*priceInUSDPer1M/1_000_000.0 +
		float64(completionTokens)*priceOutUSDPer1M/1_000_000.0
	markup := 1 + (markupPercent / 100)
	costIDR := costUSD * usdToIDR * markup
	micro := int64(math.Round(costIDR * 1_000_000))
	if micro < 0 {
		micro = 0
	}
	return micro, costUSD
}

// EstimatePromptTokens returns a coarse estimate when no tokenizer is available.
// Roughly 1 token per ~3.5 characters across mixed-content prompts.
func EstimatePromptTokens(text string) int {
	if text == "" {
		return 0
	}
	t := int(math.Ceil(float64(len(text)) / 3.5))
	if t < 1 {
		t = 1
	}
	return t
}
