package domain

// Source is where the event originated.
type Source string

const (
	SourceWebpage   Source = "webpage"
	SourceAppscreen Source = "appscreen"
)

// ValidSource reports whether s is an allowed source value.
func ValidSource(s Source) bool {
	switch s {
	case SourceWebpage, SourceAppscreen:
		return true
	default:
		return false
	}
}
