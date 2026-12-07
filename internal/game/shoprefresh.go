package game

// The shops' official refresh times: when each shop's stock and purchase
// limits start again. A build can change a shop's period through
// shopPeriodEndExt and shopPeriodStartExt (motor_ext.go): each one asks them first.

import "time"

// streetRefreshAt is when the general shop's stock refreshes next: at the
// exercise attempt refills.
func streetRefreshAt(now time.Time) time.Time {
	if t, ok := shopPeriodEndExt(refreshStreet, now); ok { // motor: an extension point (motor_ext.go)
		return t
	}
	return nextExerciseReset(now)
}

// meritRefreshAt is when the merit shop's stock refreshes next: midnight.
func meritRefreshAt(now time.Time) time.Time {
	if t, ok := shopPeriodEndExt(refreshMerit, now); ok { // motor: an extension point (motor_ext.go)
		return t
	}
	return nextDay(now)
}

// meritPeriodStart is when the merit shop's current stock began: its manual
// refreshes count from then.
func meritPeriodStart(now time.Time) time.Time {
	if t, ok := shopPeriodStartExt(refreshMerit, now); ok { // motor: an extension point (motor_ext.go)
		return t
	}
	return startOfDay(now)
}

// oilResetAt is when the oil bought stops counting: midnight.
func oilResetAt(now time.Time) time.Time {
	if t, ok := shopPeriodEndExt(refreshOil, now); ok { // motor: an extension point (motor_ext.go)
		return t
	}
	return nextDay(now)
}

// medalShopRefreshAt is when the medal exchange refreshes next: the next
// month.
func medalShopRefreshAt(now time.Time) time.Time {
	if t, ok := shopPeriodEndExt(refreshMedal, now); ok { // motor: an extension point (motor_ext.go)
		return t
	}
	return nextMonth(now)
}

// miniGameShopPeriodStart is when the Prize Shop's month_re limits started
// counting: the month's start.
func miniGameShopPeriodStart(now time.Time) time.Time {
	if t, ok := shopPeriodStartExt(refreshMiniGame, now); ok { // motor: an extension point (motor_ext.go)
		return t
	}
	return startOfMonth(now)
}

// miniGameShopRefreshAt is when the Prize Shop's month_re limits reset next.
func miniGameShopRefreshAt(now time.Time) time.Time {
	if t, ok := shopPeriodEndExt(refreshMiniGame, now); ok { // motor: an extension point (motor_ext.go)
		return t
	}
	return nextMonth(now)
}
