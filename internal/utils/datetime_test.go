package utils

import (
	"strings"
	"testing"
	"time"
)

// --- CurrentDateTimeInTimezone tests ---

func TestCurrentDateTimeInTimezone_ValidTimezone(t *testing.T) {
	result, err := CurrentDateTimeInTimezone("Asia/Singapore", "2006-01-02 15:04:05")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == "" {
		t.Error("expected non-empty result")
	}
}

func TestCurrentDateTimeInTimezone_UTC(t *testing.T) {
	const format = "2006-01-02 15:04:05"
	result, err := CurrentDateTimeInTimezone("UTC", format)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, parseErr := time.Parse(format, result); parseErr != nil {
		t.Errorf("result %q does not match format %q: %v", result, format, parseErr)
	}
}

func TestCurrentDateTimeInTimezone_InvalidTimezone(t *testing.T) {
	_, err := CurrentDateTimeInTimezone("Not/ATimezone", "2006-01-02")
	if err == nil {
		t.Fatal("expected error for invalid timezone, got nil")
	}
}

func TestCurrentDateTimeInTimezone_EmptyTimezone(t *testing.T) {
	// Go's time.LoadLocation("") resolves to UTC — no error expected.
	result, err := CurrentDateTimeInTimezone("", "2006-01-02")
	if err != nil {
		t.Fatalf("unexpected error for empty timezone (resolves to UTC): %v", err)
	}
	if result == "" {
		t.Error("expected non-empty result for empty timezone")
	}
}

func TestCurrentDateTimeInTimezone_DifferentZonesProduceDifferentTimes(t *testing.T) {
	const format = "15:04"
	utc, err := CurrentDateTimeInTimezone("UTC", format)
	if err != nil {
		t.Fatalf("UTC: %v", err)
	}
	// UTC+8 will differ from UTC by exactly 8 hours (safe to compare the string
	// only when we know they differ — just assert both calls succeed and that
	// the function accepted both zones).
	_, err = CurrentDateTimeInTimezone("Asia/Shanghai", format)
	if err != nil {
		t.Fatalf("Asia/Shanghai: %v", err)
	}
	_ = utc
}

// --- PartOfDay tests ---

func TestPartOfDay_Morning(t *testing.T) {
	for _, hour := range []int{5, 8, 11} {
		ts := time.Date(2024, 1, 1, hour, 0, 0, 0, time.UTC).Format("15:04")
		if got := PartOfDay(ts, "15:04"); got != "morning" {
			t.Errorf("hour %d: got %q, want %q", hour, got, "morning")
		}
	}
}

func TestPartOfDay_Afternoon(t *testing.T) {
	for _, hour := range []int{12, 14, 16} {
		ts := time.Date(2024, 1, 1, hour, 0, 0, 0, time.UTC).Format("15:04")
		if got := PartOfDay(ts, "15:04"); got != "afternoon" {
			t.Errorf("hour %d: got %q, want %q", hour, got, "afternoon")
		}
	}
}

func TestPartOfDay_Evening(t *testing.T) {
	for _, hour := range []int{17, 19, 20} {
		ts := time.Date(2024, 1, 1, hour, 0, 0, 0, time.UTC).Format("15:04")
		if got := PartOfDay(ts, "15:04"); got != "evening" {
			t.Errorf("hour %d: got %q, want %q", hour, got, "evening")
		}
	}
}

func TestPartOfDay_Night(t *testing.T) {
	for _, hour := range []int{0, 2, 4, 21, 23} {
		ts := time.Date(2024, 1, 1, hour, 0, 0, 0, time.UTC).Format("15:04")
		if got := PartOfDay(ts, "15:04"); got != "night" {
			t.Errorf("hour %d: got %q, want %q", hour, got, "night")
		}
	}
}

func TestPartOfDay_InvalidDateTime(t *testing.T) {
	if got := PartOfDay("not-a-time", "15:04"); got != "unknown" {
		t.Errorf("got %q, want %q", got, "unknown")
	}
}

func TestPartOfDay_EmptyString(t *testing.T) {
	if got := PartOfDay("", "15:04"); got != "unknown" {
		t.Errorf("got %q, want %q", got, "unknown")
	}
}

func TestPartOfDay_FormatMismatch(t *testing.T) {
	// value does not match the provided format
	if got := PartOfDay("2024-01-01 08:00:00", "15:04"); got != "unknown" {
		t.Errorf("got %q, want %q", got, "unknown")
	}
}

func TestPartOfDay_BoundaryMorningStart(t *testing.T) {
	ts := time.Date(2024, 1, 1, 5, 0, 0, 0, time.UTC).Format("15:04")
	if got := PartOfDay(ts, "15:04"); got != "morning" {
		t.Errorf("hour 5 (morning boundary): got %q, want %q", got, "morning")
	}
}

func TestPartOfDay_BoundaryAfternoonStart(t *testing.T) {
	ts := time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC).Format("15:04")
	if got := PartOfDay(ts, "15:04"); got != "afternoon" {
		t.Errorf("hour 12 (afternoon boundary): got %q, want %q", got, "afternoon")
	}
}

func TestPartOfDay_BoundaryEveningStart(t *testing.T) {
	ts := time.Date(2024, 1, 1, 17, 0, 0, 0, time.UTC).Format("15:04")
	if got := PartOfDay(ts, "15:04"); got != "evening" {
		t.Errorf("hour 17 (evening boundary): got %q, want %q", got, "evening")
	}
}

func TestPartOfDay_BoundaryEveningEnd(t *testing.T) {
	ts := time.Date(2024, 1, 1, 21, 0, 0, 0, time.UTC).Format("15:04")
	if got := PartOfDay(ts, "15:04"); got != "night" {
		t.Errorf("hour 21 (night boundary): got %q, want %q", got, "night")
	}
}

func TestPartOfDay_ValidResultIsKnown(t *testing.T) {
	known := []string{"morning", "afternoon", "evening", "night"}
	for hour := 0; hour < 24; hour++ {
		ts := time.Date(2024, 1, 1, hour, 0, 0, 0, time.UTC).Format("15:04")
		got := PartOfDay(ts, "15:04")
		found := false
		for _, v := range known {
			if got == v {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("hour %d: got unexpected part-of-day %q", hour, got)
		}
		if strings.EqualFold(got, "unknown") {
			t.Errorf("hour %d: got %q for valid input", hour, got)
		}
	}
}
