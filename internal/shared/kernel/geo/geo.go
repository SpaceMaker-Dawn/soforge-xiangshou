// Package geo holds the coordinate helpers the server trusts for location-based rules.
// Distances are always recomputed server-side from coordinates; a client-reported distance
// is never a gate input (see docs/工程规范与约定.md §5 合规红线).
package geo

import "math"

// MeanEarthRadiusMeters is the IUGG mean radius used by the haversine formula.
const MeanEarthRadiusMeters = 6371008.8

// ValidCoordinates reports whether a point can be used for distance maths.
// 0/0 is the "no coordinate" sentinel used across the schema, so it is not valid input.
func ValidCoordinates(lat, lng float64) bool {
	if lat == 0 && lng == 0 {
		return false
	}
	if math.IsNaN(lat) || math.IsNaN(lng) || math.IsInf(lat, 0) || math.IsInf(lng, 0) {
		return false
	}
	return lat >= -90 && lat <= 90 && lng >= -180 && lng <= 180
}

// DistanceMeters returns the great-circle distance between two points, rounded to whole metres.
func DistanceMeters(latA, lngA, latB, lngB float64) int {
	fa := toRadians(latA)
	fb := toRadians(latB)
	df := toRadians(latB - latA)
	dl := toRadians(lngB - lngA)
	h := math.Sin(df/2)*math.Sin(df/2) + math.Cos(fa)*math.Cos(fb)*math.Sin(dl/2)*math.Sin(dl/2)
	return int(math.Round(2 * MeanEarthRadiusMeters * math.Asin(math.Sqrt(h))))
}

func toRadians(deg float64) float64 {
	return deg * math.Pi / 180
}
