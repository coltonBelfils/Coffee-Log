package service

import (
	"testing"
	"time"

	"coffeelog/internal/store"
)

func TestValidateIntervals(t *testing.T) {
	valid := []store.ShopHoursInterval{
		{DayOfWeek: 1, OpenMinute: 420, CloseMinute: 660},
		{DayOfWeek: 1, OpenMinute: 780, CloseMinute: 1080},  // split shift
		{DayOfWeek: 5, OpenMinute: 1080, CloseMinute: 1560}, // overnight Fri 18:00 -> Sat 02:00
	}
	if err := ValidateIntervals(valid); err != nil {
		t.Fatalf("unexpected error for valid intervals: %v", err)
	}

	cases := []struct {
		name string
		ivs  []store.ShopHoursInterval
	}{
		{"bad day", []store.ShopHoursInterval{{DayOfWeek: 7, OpenMinute: 0, CloseMinute: 60}}},
		{"bad open", []store.ShopHoursInterval{{DayOfWeek: 0, OpenMinute: 1440, CloseMinute: 1500}}},
		{"close <= open", []store.ShopHoursInterval{{DayOfWeek: 0, OpenMinute: 600, CloseMinute: 600}}},
		{"overlap same day", []store.ShopHoursInterval{
			{DayOfWeek: 2, OpenMinute: 480, CloseMinute: 720},
			{DayOfWeek: 2, OpenMinute: 700, CloseMinute: 900},
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := ValidateIntervals(tc.ivs); err == nil {
				t.Fatal("expected validation error, got nil")
			}
		})
	}
}

func TestIsOpenNow(t *testing.T) {
	if got := IsOpenNow(nil, "America/New_York", time.Now()); got != nil {
		t.Fatalf("expected nil for empty hours, got %v", *got)
	}

	ivs := []store.ShopHoursInterval{
		// Monday split shift: 07:00-11:00 and 13:00-17:00
		{DayOfWeek: 1, OpenMinute: 420, CloseMinute: 660},
		{DayOfWeek: 1, OpenMinute: 780, CloseMinute: 1020},
		// Friday overnight: 18:00-02:00 Sat
		{DayOfWeek: 5, OpenMinute: 1080, CloseMinute: 1560},
	}

	cases := []struct {
		name string
		utc  string
		tz   string
		want bool
	}{
		{"Mon morning open EST", "2026-01-05T13:00:00Z", "America/New_York", true},  // 08:00 EST
		{"Mon midday gap EST", "2026-01-05T17:00:00Z", "America/New_York", false},   // 12:00 EST
		{"Mon afternoon open EST", "2026-01-05T20:00:00Z", "America/New_York", true}, // 15:00 EST
		{"Sat 01:30 AM from Fri overnight", "2026-01-03T06:30:00Z", "America/New_York", true},
		{"Sat 02:00 AM closed boundary", "2026-01-03T07:00:00Z", "America/New_York", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			now, err := time.Parse(time.RFC3339, tc.utc)
			if err != nil {
				t.Fatalf("parse time: %v", err)
			}
			got := IsOpenNow(ivs, tc.tz, now)
			if got == nil || *got != tc.want {
				t.Errorf("IsOpenNow = %v, want %v", got, tc.want)
			}
		})
	}
}
