package service

import (
	"fmt"
	"sort"
	"time"

	"coffeelog/internal/store"
)

// ValidateIntervals validates weekly operating hour windows and rejects overlaps.
func ValidateIntervals(intervals []store.ShopHoursInterval) error {
	byDay := make(map[int][]store.ShopHoursInterval)
	for i, iv := range intervals {
		if iv.DayOfWeek < 0 || iv.DayOfWeek > 6 {
			return fmt.Errorf("interval %d: day_of_week must be between 0 and 6", i)
		}
		if iv.OpenMinute < 0 || iv.OpenMinute > 1439 {
			return fmt.Errorf("interval %d: open_minute must be between 0 and 1439", i)
		}
		if iv.CloseMinute < 1 || iv.CloseMinute > 2880 {
			return fmt.Errorf("interval %d: close_minute must be between 1 and 2880", i)
		}
		if iv.CloseMinute <= iv.OpenMinute {
			return fmt.Errorf("interval %d: close_minute must exceed open_minute", i)
		}
		byDay[iv.DayOfWeek] = append(byDay[iv.DayOfWeek], iv)
	}

	for day, list := range byDay {
		sort.Slice(list, func(i, j int) bool {
			return list[i].OpenMinute < list[j].OpenMinute
		})
		for i := 1; i < len(list); i++ {
			if list[i].OpenMinute < list[i-1].CloseMinute {
				return fmt.Errorf("day %d: overlapping hours intervals", day)
			}
		}
	}
	return nil
}

// IsOpenNow evaluates whether now falls inside any weekly interval using timezone.
// Returns nil when no operating hours are recorded. Handles split shifts and overnight intervals.
func IsOpenNow(intervals []store.ShopHoursInterval, timezone string, now time.Time) *bool {
	if len(intervals) == 0 {
		return nil
	}
	loc, err := time.LoadLocation(timezone)
	if err != nil || loc == nil {
		loc = time.UTC
	}
	local := now.In(loc)
	day := int(local.Weekday())
	prevDay := (day + 6) % 7
	minute := local.Hour()*60 + local.Minute()

	open := false
	for _, iv := range intervals {
		if iv.DayOfWeek == day && minute >= iv.OpenMinute && minute < iv.CloseMinute {
			open = true
			break
		}
		if iv.DayOfWeek == prevDay && iv.CloseMinute > 1440 && minute+1440 < iv.CloseMinute {
			open = true
			break
		}
	}
	return &open
}
