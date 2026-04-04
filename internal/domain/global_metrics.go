package domain

// GlobalMetrics holds precomputed counters returned by GET /metrics.
type GlobalMetrics struct {
	UniqueUsers      int `json:"uniqueUsers"`
	BouncedUsers     int `json:"bouncedUsers"`
	CrossDeviceUsers int `json:"crossDeviceUsers"`
}
