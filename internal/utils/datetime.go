package utils

import "time"

func CurrentDateTimeInTimezone(timezone string) (string, error) {
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		return "", err
	}
	return time.Now().In(loc).Format("Mon 2 Jan 2006 15:04:05 MST"), nil
}
