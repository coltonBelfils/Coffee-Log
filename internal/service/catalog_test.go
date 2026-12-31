package service_test

import (
	"context"
	"errors"
	"testing"

	"coffeelog/internal/service"
	"coffeelog/internal/store"
)

func TestCatalogServiceValidation(t *testing.T) {
	svc := service.NewCatalogService(nil, nil)
	ctx := context.Background()

	// Empty roaster name rejected.
	if _, err := svc.CreateRoaster(ctx, service.CreateRoasterInput{Name: "   "}, "u1"); err == nil {
		t.Fatal("expected validation error for empty roaster name")
	}

	// Origin percentage sum > 100 rejected.
	p60, p50 := 60, 50
	_, err := svc.CreateBean(ctx, service.CreateBeanInput{
		RoasterID: "r1",
		Name:      "House Blend",
		Origins: []store.BeanOrigin{
			{Country: "Brazil", Percentage: &p60},
			{Country: "Colombia", Percentage: &p50},
		},
	}, "u1")
	var verr *service.ValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("expected ValidationError for percentage sum > 100, got %v", err)
	}

	// Elevation max < min rejected.
	minE, maxE := 2000, 1800
	_, err = svc.CreateBean(ctx, service.CreateBeanInput{
		RoasterID: "r1",
		Name:      "Bad Elev",
		Origins: []store.BeanOrigin{
			{Country: "Kenya", ElevationMetersMin: &minE, ElevationMetersMax: &maxE},
		},
	}, "u1")
	if !errors.As(err, &verr) {
		t.Fatalf("expected ValidationError for max < min elevation, got %v", err)
	}

	// Invalid shop-bean currency rejected.
	cur := "US"
	_, err = svc.UpsertShopBean(ctx, service.UpsertShopBeanInput{
		ShopID:       "s1",
		BeanID:       "b1",
		Availability: store.ShopBeanAvailabilityOnBar,
		Currency:     &cur,
	}, "u1")
	if !errors.As(err, &verr) {
		t.Fatalf("expected ValidationError for 2-letter currency, got %v", err)
	}
}
