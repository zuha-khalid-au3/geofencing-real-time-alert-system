package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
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

func TestPolygonWKT(t *testing.T) {
	coords := []Coordinate{{28.61, 77.205}, {28.61, 77.225}, {28.625, 77.225}, {28.625, 77.205}, {28.61, 77.205}}
	wkt, err := polygonWKT(coords)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(wkt, "POLYGON((") {
		t.Fatalf("unexpected wkt: %s", wkt)
	}
	if !strings.Contains(wkt, "77.205000 28.610000") {
		t.Fatalf("expected lng lat ordering in %s", wkt)
	}
}

func TestSlicePage(t *testing.T) {
	in := []int{1, 2, 3, 4, 5}
	got := slicePage(in, 2, 2)
	if len(got) != 2 || got[0] != 3 || got[1] != 4 {
		t.Fatalf("unexpected page: %#v", got)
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
}

func TestPageParams(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/x?limit=10&offset=5", nil)
	limit, offset := pageParams(r, 50)
	if limit != 10 || offset != 5 {
		t.Fatalf("got limit=%d offset=%d", limit, offset)
	}
}
