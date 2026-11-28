package handler

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
)

func TestTriggerSuccessTargetsToastAndCloseOutsideModal(t *testing.T) {
	response := httptest.NewRecorder()
	TriggerSuccess(response, "Stok berhasil diperbarui.", true)

	var events map[string]map[string]string
	if err := json.Unmarshal([]byte(response.Header().Get("HX-Trigger-After-Settle")), &events); err != nil {
		t.Fatal(err)
	}
	if events["closeModal"]["target"] != "body" || events["showToast"]["target"] != "body" {
		t.Fatalf("expected both events to target the body, got %v", events)
	}
	if got := events["showToast"]["message"]; got != "Stok berhasil diperbarui." {
		t.Fatalf("toast message = %q", got)
	}
}
