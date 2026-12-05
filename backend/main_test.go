package main

import "testing"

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
