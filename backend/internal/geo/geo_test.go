package geo

import (
	"strings"
	"testing"

	"geofencing-alert-system/internal/models"
)

func TestPointInPolygon(t *testing.T) {
	poly := []models.Coordinate{{10, 10}, {10, 20}, {20, 20}, {20, 10}, {10, 10}}
	if !PointInPolygon(15, 15, poly) {
		t.Fatal("expected point inside")
	}
	if PointInPolygon(25, 15, poly) {
		t.Fatal("expected point outside")
	}
}

func TestValidatePolygon(t *testing.T) {
	if err := ValidatePolygon([]models.Coordinate{{0, 0}, {0, 1}, {1, 1}}); err == nil {
		t.Fatal("expected invalid polygon")
	}
	if err := ValidatePolygon([]models.Coordinate{{0, 0}, {0, 1}, {1, 1}, {0, 0}}); err != nil {
		t.Fatal(err)
	}
}

func TestPolygonWKT(t *testing.T) {
	coords := []models.Coordinate{{28.61, 77.205}, {28.61, 77.225}, {28.625, 77.225}, {28.625, 77.205}, {28.61, 77.205}}
	wkt, err := PolygonWKT(coords)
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
