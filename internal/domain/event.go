package domain

// EventRecord is the authoritative stored shape for an event.
type EventRecord struct {
	ID      EventID
	Source  Source
	Type    EventType
	UserIDs []UserID
}

// ValidCollect returns (record, true) if all fields are present and enums are valid.
// userIDs must be non-empty and must not contain empty strings.
func ValidCollect(id EventID, source Source, typ EventType, userIDs []UserID) (EventRecord, bool) {
	if id == "" || !ValidSource(source) || !ValidEventType(typ) {
		return EventRecord{}, false
	}
	if len(userIDs) == 0 || !userIDsAllNonEmpty(userIDs) {
		return EventRecord{}, false
	}
	return EventRecord{ID: id, Source: source, Type: typ, UserIDs: append([]UserID(nil), userIDs...)}, true
}

// ValidUpdateUserIDs returns true if the update payload is structurally acceptable:
// non-empty list and no empty string elements.
func ValidUpdateUserIDs(userIDs []UserID) bool {
	return len(userIDs) > 0 && userIDsAllNonEmpty(userIDs)
}

func userIDsAllNonEmpty(userIDs []UserID) bool {
	for _, u := range userIDs {
		if u == "" {
			return false
		}
	}
	return true
}
