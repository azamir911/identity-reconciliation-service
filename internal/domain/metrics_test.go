package domain

import "testing"

func TestIsBouncedUser(t *testing.T) {
	if !IsBouncedUser(1, 0) {
		t.Fatal("expected bounced")
	}
	if IsBouncedUser(0, 0) || IsBouncedUser(2, 0) || IsBouncedUser(1, 1) {
		t.Fatal("unexpected bounced")
	}
}

func TestIsCrossDeviceUser(t *testing.T) {
	if !IsCrossDeviceUser(1, 1) {
		t.Fatal("expected cross device")
	}
	if IsCrossDeviceUser(0, 1) || IsCrossDeviceUser(1, 0) {
		t.Fatal("unexpected cross device")
	}
}

func TestValidCollect(t *testing.T) {
	_, ok := ValidCollect("", SourceWebpage, TypeDisplay, []UserID{"u1"})
	if ok {
		t.Fatal("empty id invalid")
	}
	_, ok = ValidCollect("e1", SourceWebpage, TypeDisplay, nil)
	if ok {
		t.Fatal("nil userIds invalid")
	}
	_, ok = ValidCollect("e1", SourceWebpage, TypeDisplay, []UserID{})
	if ok {
		t.Fatal("empty userIds invalid")
	}
	_, ok = ValidCollect("e1", SourceWebpage, TypeDisplay, []UserID{"u1", ""})
	if ok {
		t.Fatal("empty string userId invalid")
	}
	if ValidUpdateUserIDs([]UserID{"u1", ""}) {
		t.Fatal("empty string userId invalid on update")
	}
	rec, ok := ValidCollect("e1", SourceWebpage, TypeDisplay, []UserID{"u1"})
	if !ok || rec.ID != "e1" {
		t.Fatalf("got %+v ok=%v", rec, ok)
	}
}
