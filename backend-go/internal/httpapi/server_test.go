package httpapi

import "testing"

func TestNewBuildsHandlerWithoutDuplicateRoutes(t *testing.T) {
	if handler := New(nil); handler == nil {
		t.Fatal("New returned a nil handler")
	}
}
