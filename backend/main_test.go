package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestPointInPolygon(t *testing.T) {
	poly := []Coordinate{{10, 10}, {10, 20}, {20, 20}, {20, 10}, {10, 10}}
	if !pointInPolygon(15, 15, poly) {
		t.Fatal("expected point inside")
	}
	if pointInPolygon(25, 15, poly) {
		t.Fatal("expected point outside")
	}
}

func TestValidatePolygon(t *testing.T) {
	if err := validatePolygon([]Coordinate{{0, 0}, {0, 1}, {1, 1}}); err == nil {
		t.Fatal("expected invalid polygon")
	}
	if err := validatePolygon([]Coordinate{{0, 0}, {0, 1}, {1, 1}, {0, 0}}); err != nil {
		t.Fatal(err)
	}
}

func TestSlicePage(t *testing.T) {
	in := []int{1, 2, 3, 4, 5}
	got := slicePage(in, 2, 2)
	if len(got) != 2 || got[0] != 3 || got[1] != 4 {
		t.Fatalf("unexpected page: %#v", got)
	}
	if len(slicePage(in, 10, 10)) != 0 {
		t.Fatal("expected empty page past end")
	}
}

func TestRateLimiter(t *testing.T) {
	rl := newRateLimiter()
	for i := 0; i < 3; i++ {
		if !rl.allow("a", 3, time.Minute) {
			t.Fatalf("request %d should be allowed", i)
		}
	}
	if rl.allow("a", 3, time.Minute) {
		t.Fatal("4th request should be blocked")
	}
	if !rl.allow("b", 3, time.Minute) {
		t.Fatal("different key should be allowed")
	}
}

func TestMatchesAlertRules(t *testing.T) {
	s := &Store{data: StoreData{Alerts: []AlertRule{
		{GeofenceID: "g1", VehicleID: "", EventType: "both", Status: "active"},
		{GeofenceID: "g2", VehicleID: "v1", EventType: "entry", Status: "active"},
	}}}
	if !s.matches("v9", "g1", "exit") {
		t.Fatal("global both rule should match")
	}
	if s.matches("v2", "g2", "entry") {
		t.Fatal("vehicle-specific rule should not match other vehicle")
	}
	if !s.matches("v1", "g2", "entry") {
		t.Fatal("vehicle-specific entry should match")
	}
	if s.matches("v1", "g2", "exit") {
		t.Fatal("entry-only rule should ignore exit")
	}
}

func TestPageParams(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/x?limit=10&offset=5", nil)
	limit, offset := pageParams(r, 50)
	if limit != 10 || offset != 5 {
		t.Fatalf("got limit=%d offset=%d", limit, offset)
	}
}
