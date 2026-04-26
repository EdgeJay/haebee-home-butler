package utils

import "time"

func CurrentDateTimeInTimezone(timezone, format string) (string, error) {
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		return "", err
	}
	return time.Now().In(loc).Format(format), nil
}

func PartOfDay(currentDateTime, format string) string {
	// parse currentDateTime back to time.Time to determine part of day
	t, err := time.Parse(format, currentDateTime)

	if err != nil {
		return "unknown"
	}

	hour := t.Hour()
	switch {
	case hour >= 5 && hour < 12:
		return "morning"
	case hour >= 12 && hour < 17:
		return "afternoon"
	case hour >= 17 && hour < 21:
		return "evening"
	default:
		return "night"
	}
}
