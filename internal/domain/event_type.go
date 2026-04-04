package domain

// EventType classifies the event for metrics (display vs buy).
type EventType string

const (
	TypeDisplay EventType = "display"
	TypeBuy     EventType = "buy"
)

// ValidEventType reports whether t is an allowed type value.
func ValidEventType(t EventType) bool {
	switch t {
	case TypeDisplay, TypeBuy:
		return true
	default:
		return false
	}
}
