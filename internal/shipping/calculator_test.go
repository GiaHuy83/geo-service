package shipping_test

import (
	"errors"
	"testing"

	"geo-service/internal/domain"
	"geo-service/internal/shipping"
)

func TestShippingFeeCalculator_TieredPricingAndMaxDistance(t *testing.T) {
	calc := shipping.NewDefaultCalculator()

	// 1. Within base_km (1.5 km <= 2.0 km) and free_weight (2kg <= 3kg) -> base_fee 15,000 VND
	fee, ccy, bd, err := calc.Calculate("standard", 1.5, 2.0)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if fee != 15000 || ccy != "VND" || bd.ExtraKmFee != 0 || bd.WeightSurcharge != 0 {
		t.Fatalf("unexpected base fee: fee=%d ccy=%s bd=%+v", fee, ccy, bd)
	}

	// 2. 5.0 km (+3.0 extra km * 5000 = 15000) + 5.0 kg (+2 extra kg * 3000 = 6000) -> 15000 + 15000 + 6000 = 36000
	fee, _, bd, err = calc.Calculate("standard", 5.0, 5.0)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if fee != 36000 || bd.ExtraKmFee != 15000 || bd.WeightSurcharge != 6000 {
		t.Fatalf("expected 36000 VND, got %d (bd=%+v)", fee, bd)
	}

	// 3. Exceeds max_delivery_distance_km (60km > 50km) -> ErrDistanceExceeded
	if _, _, _, err := calc.Calculate("standard", 60.0, 1.0); !errors.Is(err, domain.ErrDistanceExceeded) {
		t.Fatalf("expected ErrDistanceExceeded, got %v", err)
	}
}
