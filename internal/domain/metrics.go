package domain

// IsBouncedUser reports whether a logical user matches the bounced definition:
// exactly one display event and no buy events.
func IsBouncedUser(displayCount, buyCount int) bool {
	return displayCount == 1 && buyCount == 0
}

// IsCrossDeviceUser reports whether a logical user has both webpage and appscreen coverage.
func IsCrossDeviceUser(webpageCount, appscreenCount int) bool {
	return webpageCount > 0 && appscreenCount > 0
}
