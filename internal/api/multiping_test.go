package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMultiPingWebhookAndDevices(t *testing.T) {
	e := newEnv(t)

	// 1. devices.sync tanpa token (karena MultiPingWebhookSecret kosong)
	syncBody := `{
		"event": "devices.sync",
		"timestamp": "2026-12-04T14:15:00+07:00",
		"devices": [
			{"host": "10.10.1.1", "device": "Router-Cabang-A", "status": "up"},
			{"host": "10.10.1.2", "device": "Switch-Core-B", "status": "down", "down_since": "2026-12-04T14:10:00+07:00"}
		]
	}`
	if c := jsonReq(e, "POST", "/api/webhooks/multiping", syncBody, nil); c != http.StatusOK {
		t.Fatalf("devices.sync: got %d, want 200", c)
	}
	if len(e.store.mpDevices) != 2 || e.store.mpDevices[0].Host != "10.10.1.1" || e.store.mpDevices[1].DownSince == nil {
		t.Fatalf("synced devices tidak sesuai: %+v", e.store.mpDevices)
	}

	// 2. device.down
	downBody := `{"event":"device.down","host":"10.10.1.1","device":"Router-Cabang-A","timestamp":"2026-12-04T14:15:00+07:00","down_since":"2026-12-04T14:15:00+07:00"}`
	if c := jsonReq(e, "POST", "/api/webhooks/multiping", downBody, nil); c != http.StatusOK {
		t.Fatalf("device.down: got %d, want 200", c)
	}
	if e.store.mpStatus != [3]string{"10.10.1.1", "Router-Cabang-A", "down"} || e.store.mpDownAt == nil {
		t.Fatalf("status down tidak sesuai: %+v downAt=%v", e.store.mpStatus, e.store.mpDownAt)
	}

	// 3. device.up
	upBody := `{"event":"device.up","host":"10.10.1.1","device":"Router-Cabang-A","timestamp":"2026-12-04T14:25:00+07:00"}`
	if c := jsonReq(e, "POST", "/api/webhooks/multiping", upBody, nil); c != http.StatusOK {
		t.Fatalf("device.up: got %d, want 200", c)
	}
	if e.store.mpStatus != [3]string{"10.10.1.1", "Router-Cabang-A", "up"} || e.store.mpDownAt != nil {
		t.Fatalf("status up tidak sesuai: %+v downAt=%v", e.store.mpStatus, e.store.mpDownAt)
	}

	// 4. host kosong pada device.down -> 400
	if c := jsonReq(e, "POST", "/api/webhooks/multiping", `{"event":"device.down","host":""}`, nil); c != http.StatusBadRequest {
		t.Errorf("host kosong: got %d, want 400", c)
	}

	// 5. event tidak dikenal -> 200 ignored
	if c := jsonReq(e, "POST", "/api/webhooks/multiping", `{"event":"ping.info"}`, nil); c != http.StatusOK {
		t.Errorf("unknown event: got %d, want 200", c)
	}

	// 6. GET /api/multiping/devices membutuhkan sesi login
	if c := jsonReq(e, "GET", "/api/multiping/devices", "", nil); c != http.StatusUnauthorized {
		t.Errorf("tanpa login: got %d, want 401", c)
	}
	ck := loggedIn(t, e)
	r := httptest.NewRequest("GET", "/api/multiping/devices", nil)
	r.AddCookie(ck)
	rr := httptest.NewRecorder()
	e.srv.ServeHTTP(rr, r)
	if rr.Code != http.StatusOK {
		t.Fatalf("list devices: got %d", rr.Code)
	}
	var resp struct {
		Devices []struct {
			Host string `json:"host"`
		} `json:"devices"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil || len(resp.Devices) != 2 {
		t.Fatalf("parse list devices: err=%v body=%s", err, rr.Body.String())
	}

	// 7. Assign device_hosts pada POST /api/services
	if c := jsonReq(e, "POST", "/api/services", `{"customer":"PT Maju","code":"DIA-2","device_hosts":["10.10.1.1","10.10.1.2"]}`, ck); c != http.StatusCreated {
		t.Fatalf("create service with devices: got %d", c)
	}
	if e.store.svcIn == nil || e.store.svcIn.DeviceHosts == nil || len(*e.store.svcIn.DeviceHosts) != 2 {
		t.Fatalf("DeviceHosts tidak diteruskan: %+v", e.store.svcIn)
	}
}

func TestMultiPingWebhookTokenValidation(t *testing.T) {
	e := newEnv(t)
	e.sv.MultiPingWebhookSecret = "rahasia-multiping"

	postWithToken := func(token string) int {
		r := httptest.NewRequest("POST", "/api/webhooks/multiping", strings.NewReader(`{"event":"device.down","host":"10.10.1.1"}`))
		r.Header.Set("Content-Type", "application/json")
		if token != "" {
			r.Header.Set("X-Webhook-Token", token)
		}
		rr := httptest.NewRecorder()
		e.srv.ServeHTTP(rr, r)
		return rr.Code
	}

	if c := postWithToken(""); c != http.StatusUnauthorized {
		t.Errorf("tanpa token: got %d, want 401", c)
	}
	if c := postWithToken("salah"); c != http.StatusUnauthorized {
		t.Errorf("token salah: got %d, want 401", c)
	}
	if c := postWithToken("rahasia-multiping"); c != http.StatusOK {
		t.Errorf("token benar: got %d, want 200", c)
	}
}
