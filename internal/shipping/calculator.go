package shipping

import (
	"fmt"
	"math"
	"strings"

	"geo-service/internal/domain"
)

// PricingRule configures tiered distance + weight shipping fee calculation.
type PricingRule struct {
	ID                    string  `json:"id"`
	Currency              string  `json:"currency"`
	BaseKm                float64 `json:"base_km"`
	BaseFee               int64   `json:"base_fee"`
	PricePerExtraKm       int64   `json:"price_per_extra_km"`
	MaxDeliveryDistanceKm float64 `json:"max_delivery_distance_km"`
	FreeWeightKg          float64 `json:"free_weight_kg"`
	PricePerExtraKg       int64   `json:"price_per_extra_kg"`
}

// Calculator computes tiered shipping fees from road distance and weight.
type Calculator struct {
	rules map[string]PricingRule
}

// NewDefaultCalculator initializes standard Vietnam VND tiered shipping rules.
func NewDefaultCalculator() *Calculator {
	return NewCalculator(map[string]PricingRule{
		"standard": {
			ID:                    "standard",
			Currency:              "VND",
			BaseKm:                2.0,
			BaseFee:               15000,
			PricePerExtraKm:       5000,
			MaxDeliveryDistanceKm: 50.0,
			FreeWeightKg:          3.0,
			PricePerExtraKg:       3000,
		},
		"express": {
			ID:                    "express",
			Currency:              "VND",
			BaseKm:                2.0,
			BaseFee:               25000,
			PricePerExtraKm:       8000,
			MaxDeliveryDistanceKm: 30.0,
			FreeWeightKg:          2.0,
			PricePerExtraKg:       5000,
		},
		"bulky": {
			ID:                    "bulky",
			Currency:              "VND",
			BaseKm:                3.0,
			BaseFee:               40000,
			PricePerExtraKm:       10000,
			MaxDeliveryDistanceKm: 100.0,
			FreeWeightKg:          10.0,
			PricePerExtraKg:       4000,
		},
	})
}

func NewCalculator(rules map[string]PricingRule) *Calculator {
	m := make(map[string]PricingRule, len(rules))
	for k, v := range rules {
		m[strings.ToLower(strings.TrimSpace(k))] = v
	}
	return &Calculator{rules: m}
}

func (c *Calculator) Rules() map[string]PricingRule {
	out := make(map[string]PricingRule, len(c.rules))
	for k, v := range c.rules {
		out[k] = v
	}
	return out
}

// Calculate computes the shipping fee and itemized breakdown for a given distance (km) and weight (kg).
func (c *Calculator) Calculate(ruleID string, distanceKm, weightKg float64) (int64, string, domain.ShippingFeeBreakdown, error) {
	id := strings.ToLower(strings.TrimSpace(ruleID))
	if id == "" {
		id = "standard"
	}
	rule, ok := c.rules[id]
	if !ok {
		return 0, "", domain.ShippingFeeBreakdown{}, fmt.Errorf("%w: %q", domain.ErrRuleNotFound, ruleID)
	}
	if distanceKm < 0 {
		distanceKm = 0
	}
	if rule.MaxDeliveryDistanceKm > 0 && distanceKm > rule.MaxDeliveryDistanceKm {
		return 0, "", domain.ShippingFeeBreakdown{}, fmt.Errorf("%w: %.2f km exceeds max %.2f km for rule %q",
			domain.ErrDistanceExceeded, distanceKm, rule.MaxDeliveryDistanceKm, rule.ID)
	}

	extraKm := 0.0
	if distanceKm > rule.BaseKm {
		extraKm = math.Ceil((distanceKm-rule.BaseKm)*10) / 10 // round up to 0.1 km
	}
	extraKmFee := int64(math.Round(extraKm * float64(rule.PricePerExtraKm)))

	weightSurcharge := int64(0)
	if weightKg > rule.FreeWeightKg && rule.PricePerExtraKg > 0 {
		extraKg := math.Ceil(weightKg - rule.FreeWeightKg)
		weightSurcharge = int64(extraKg) * rule.PricePerExtraKg
	}

	total := rule.BaseFee + extraKmFee + weightSurcharge
	breakdown := domain.ShippingFeeBreakdown{
		RuleID:          rule.ID,
		BaseKm:          rule.BaseKm,
		BaseFee:         rule.BaseFee,
		ExtraKm:         extraKm,
		ExtraKmFee:      extraKmFee,
		WeightKg:        weightKg,
		WeightSurcharge: weightSurcharge,
	}
	return total, rule.Currency, breakdown, nil
}
