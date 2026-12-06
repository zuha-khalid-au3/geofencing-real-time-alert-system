package geo

import (
	"errors"
	"fmt"
	"strings"

	"geofencing-alert-system/internal/models"
)

func ValidatePolygon(c []models.Coordinate) error {
	if len(c) < 4 || c[0] != c[len(c)-1] {
		return errors.New("coordinates must contain at least 4 points and be closed (first equals last)")
	}
	for _, p := range c {
		if p[0] < -90 || p[0] > 90 || p[1] < -180 || p[1] > 180 {
			return errors.New("latitude or longitude is out of range")
		}
	}
	return nil
}

// PolygonWKT builds WKT POLYGON((lng lat, ...)) from assignment [lat,lng] rings.
func PolygonWKT(coords []models.Coordinate) (string, error) {
	if err := ValidatePolygon(coords); err != nil {
		return "", err
	}
	parts := make([]string, 0, len(coords))
	for _, c := range coords {
		parts = append(parts, fmt.Sprintf("%f %f", c[1], c[0])) // lng lat
	}
	return "POLYGON((" + strings.Join(parts, ",") + "))", nil
}

// PointInPolygon kept for unit tests / fallback; runtime detection uses PostGIS ST_Covers.
func PointInPolygon(lat, lon float64, poly []models.Coordinate) bool {
	inside := false
	for i, j := 0, len(poly)-1; i < len(poly); j, i = i, i+1 {
		yi, xi := poly[i][0], poly[i][1]
		yj, xj := poly[j][0], poly[j][1]
		intersect := ((yi > lat) != (yj > lat)) && (lon < (xj-xi)*(lat-yi)/(yj-yi)+xi)
		if intersect {
			inside = !inside
		}
	}
	return inside
}
