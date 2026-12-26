// Package geo_test pins the coordinate maths the check-in fence is built on.
//
// Deliberately an *external* test package: the inside/outside verdict is not computed in this package,
// it is computed by internal/modules/order/domain.EvaluateFence as
//
//	verdict.Inside = verdict.DistanceMeters <= CheckinRadiusMeters   // fulfillment.go:102 (operator "<=")
//
// and the only way to make a "<=" -> "<" (or 500 -> 501) boundary regression turn red is to call that
// production decision instead of restating it here. The import is test-only: geo itself still imports
// nothing but "math", so no production dependency on a domain package is introduced.
//
// Expected metre values below are pre-computed from the haversine formula with the IUGG mean radius
// 6371008.8 m and are given as *literals* (never derived from geo.MeanEarthRadiusMeters at run time),
// otherwise a change of the production radius constant would move the expectation together with the
// result and the test could never fail.
//
// Tolerance policy, per case:
//   - most rows: ±1 m. DistanceMeters returns int(math.Round(x)), so the only slack is the final
//     rounding step plus float32-free float64 error, which is < 1e-6 m on these magnitudes. A ±1 m
//     band therefore tolerates the rounding itself and nothing else.
//   - the Beijing->Shanghai row: ±0.5% (≈5.3 km). The commonly cited ~1067 km figure comes from an
//     ellipsoidal (WGS84) geodesic; this implementation is a sphere, so the two legitimately differ
//     by up to ~0.5%. This row guards the order of magnitude / formula, not the last metre.
package geo_test

import (
	"math"
	"testing"

	"guard-care/internal/modules/order/domain"
	"guard-care/internal/shared/kernel/geo"
)

// TestMeanEarthRadiusConstant pins the documented sphere radius. The whole fence budget (500 m) is
// calibrated against it, so an edit here must be a conscious change, not a typo.
func TestMeanEarthRadiusConstant(t *testing.T) {
	if geo.MeanEarthRadiusMeters != 6371008.8 {
		t.Errorf("MeanEarthRadiusMeters = %v, want 6371008.8 (IUGG mean radius)", geo.MeanEarthRadiusMeters)
	}
	// CheckinRadiusMeters is the documented "签到 500m 校验" figure (docs/守伴-项目架构文档.md §履约).
	// Pinned as a literal so 500 -> 501 cannot pass silently.
	if domain.CheckinRadiusMeters != 500 {
		t.Errorf("domain.CheckinRadiusMeters = %d, want 500", domain.CheckinRadiusMeters)
	}
}

func TestValidCoordinates(t *testing.T) {
	cases := []struct {
		name    string
		lat     float64
		lng     float64
		want    bool
		noteSrc string
	}{
		{"origin sentinel 0/0 is rejected", 0, 0, false, "0/0 means 'no coordinate' in the schema"},
		{"typical Wuxi point", 31.491, 120.312, true, ""},
		{"south-west hemisphere", -33.8688, 151.2093, true, ""},
		{"north lat, west lng", 51.5072, -0.1276, true, ""},
		{"north pole", 90, 0, true, "bounds are inclusive"},
		{"south pole", -90, 45, true, ""},
		{"antimeridian west edge", 12, -180, true, "bounds are inclusive"},
		{"antimeridian east edge", 12, 180, true, ""},
		{"lat out of range", 90.0001, 0, false, ""},
		{"lat under range", -90.0001, 0, false, ""},
		{"lng over range", 0, 180.0001, false, ""},
		{"lng under range", 0, -180.0001, false, ""},
		{"lat NaN", math.NaN(), 10, false, ""},
		{"lng NaN", 10, math.NaN(), false, ""},
		{"lat +Inf", math.Inf(1), 10, false, ""},
		{"lng -Inf", 10, math.Inf(-1), false, ""},
		{"0/90 is not the sentinel", 0, 90, true, "only the exact 0/0 pair is the sentinel"},
		{"90/0 is not the sentinel", 90, 0, true, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := geo.ValidCoordinates(c.lat, c.lng); got != c.want {
				t.Fatalf("ValidCoordinates(%v, %v) = %v, want %v", c.lat, c.lng, got, c.want)
			}
		})
	}
}

// TestDistanceMeters pins the great-circle maths on hand-computed pairs, including the two places where
// a sign or wrap-around bug shows up: hemisphere straddles and the ±180 antimeridian.
func TestDistanceMeters(t *testing.T) {
	const roundTol = 1 // see the tolerance policy in the file header
	cases := []struct {
		name         string
		latA, lngA   float64
		latB, lngB   float64
		want         int
		tol          int
		wantSymmetry bool
	}{
		// zero distance
		{"same point", 31.491, 120.312, 31.491, 120.312, 0, roundTol, true},
		{"same point on the equator", 0, 120.312, 0, 120.312, 0, roundTol, true},
		{"exact 0/0 pair", 0, 0, 0, 0, 0, roundTol, true},
		{"same point at the poles", -90, 0, -90, 0, 0, roundTol, true},

		// unit sanity: 1 degree on the mean sphere
		{"1 deg latitude at equator", 0, 0, 1, 0, 111195, roundTol, true},
		{"1 deg longitude at equator", 0, 0, 0, 1, 111195, roundTol, true},
		{"1 deg longitude at 60N", 60, 0, 60, 1, 55597, roundTol, true},
		{"1 deg longitude at 30.25N", 30.25, 120.15, 30.25, 121.15, 96054, roundTol, true},
		{"0.001 deg latitude", 31.491, 120.312, 31.492, 120.312, 111, roundTol, true},

		// hemisphere straddles: catches sign handling in the delta terms
		{"N+E -> S+W straddle", 30.25, 120.15, -30.25, -120.15, 14296637, roundTol, true},
		{"small lat/lng straddle", 10, 20, -10, -20, 4952350, roundTol, true},
		{"pole-to-pole meridian", -90, 0, 90, 0, 20015114, roundTol, true},
		{"across equator only", 0.5, 120.15, -0.5, 120.15, 111195, roundTol, true},

		// antimeridian: the implementation is correct because sin(dl/2)^2 is periodic in dl, so a
		// -359.8 deg delta collapses onto the same 0.2 deg arc. Asserted as an exact number: a naive
		// implementation (no wrap, or abs(dl) clipped) would report ~20 012 890 m instead of ~2 224 m,
		// which is why no t.Skip is needed here.
		{"antimeridian eq 179.9 -> -179.9", 0, 179.9, 0, -179.9, 22239, roundTol, true},
		{"antimeridian 30.25N 179.95 -> -179.95", 30.25, 179.95, 30.25, -179.95, 9605, roundTol, true},
		{"antimeridian 0.02 deg", 0, 179.99, 0, -179.99, 2224, roundTol, true},
		// pins present behaviour: 180 and -180 are the *same* meridian, so the sphere distance is 0.
		// Mathematically right, but a client that treats them as distinct edges would see a surprise.
		{"180 vs -180 are one meridian (pins present behaviour)", 0, 180, 0, -180, 0, roundTol, true},
		{"antipodal pair", 0, 0, 0, 180, 20015114, roundTol, true},

		// order of magnitude against an independent, commonly cited figure (see header for the 0.5% band)
		{"Beijing -> Shanghai", 39.9042, 116.4074, 31.2304, 121.4737, 1067312, 5337, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := geo.DistanceMeters(c.latA, c.lngA, c.latB, c.lngB)
			if diff := got - c.want; abs(diff) > c.tol {
				t.Fatalf("DistanceMeters(%g,%g,%g,%g) = %d m, want %d m ± %d m (off by %d m)",
					c.latA, c.lngA, c.latB, c.lngB, got, c.want, c.tol, diff)
			}
			if !c.wantSymmetry {
				return
			}
			// haversine is symmetric; an asymmetric result means the deltas were mixed up
			if back := geo.DistanceMeters(c.latB, c.lngB, c.latA, c.lngA); back != got {
				t.Fatalf("asymmetric: A->B = %d m but B->A = %d m", got, back)
			}
		})
	}
}

// abs keeps the tolerance comparison readable; "math.Abs" would force a float round-trip.
func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// TestEvaluateFenceCheckinThreshold walks the 500 m geofence boundary.
//
// Production decision (internal/modules/order/domain/fulfillment.go:102):
//
//	verdict.Inside = verdict.DistanceMeters <= CheckinRadiusMeters
//
// i.e. the comparison operator is "<=", so the exactly-at-500 m point IS inside. Coordinates are written
// as literals (north offsets on the 120.15 meridian from the 30.25 parallel) rather than being derived
// from geo.MeanEarthRadiusMeters, so this stays red if the radius constant moves.
func TestEvaluateFenceCheckinThreshold(t *testing.T) {
	const (
		cLat = 30.25 // hospital centre parallel (same coordinates the application tests use)
		cLng = 120.15
	)
	cases := []struct {
		name      string
		centreLat float64
		centreLng float64
		lat       float64
		lng       float64
		wantDist  int
		wantIn    bool
	}{
		{"0 m: the centre itself", cLat, cLng, cLat, cLng, 0, true},
		{"just under: 499 m north", cLat, cLng, 30.254487608615, cLng, 499, true},
		{"exactly at: 500 m north (<= keeps it inside)", cLat, cLng, 30.254496601819, cLng, 500, true},
		{"just over: 501 m north", cLat, cLng, 30.254505595022, cLng, 501, false},
		{"just under: 499 m south", cLat, cLng, 30.245512391385, cLng, 499, true},
		{"exactly at: 500 m south", cLat, cLng, 30.245503398181, cLng, 500, true},
		{"just over: 501 m south", cLat, cLng, 30.245494404978, cLng, 501, false},
		{"just under: 499 m east", cLat, cLng, cLat, 120.155194980512, 499, true},
		{"exactly at: 500 m east", cLat, cLng, cLat, 120.155205391294, 500, true},
		{"just over: 501 m east", cLat, cLng, cLat, 120.155215802077, 501, false},
		{"just under: 499 m west", cLat, cLng, cLat, 120.144805019488, 499, true},
		{"exactly at: 500 m west", cLat, cLng, cLat, 120.144794608706, 500, true},
		{"just over: 501 m west", cLat, cLng, cLat, 120.144784197923, 501, false},
		// The fence must take the short arc across the antimeridian. Without wrap handling the naive
		// delta is ~359.9948 deg and the fence would reject a caregiver standing 499 m from the door.
		{"antimeridian 499 m", 0, 179.997756195693, 0, -179.997756195693, 499, true},
		{"antimeridian exactly 500 m", 0, 179.997751699091, 0, -179.997751699091, 500, true},
		{"antimeridian 501 m", 0, 179.997747202489, 0, -179.997747202489, 501, false},
		{"antimeridian 2224 m (naive wrap bug reads ~20 012 890 m)", 0, 179.99, 0, -179.99, 2224, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := domain.EvaluateFence(true, c.centreLat, c.centreLng, c.lat, c.lng, "市一院")
			if !got.Checked {
				t.Fatalf("Checked = false, want true (fence was not evaluated)")
			}
			if got.DistanceMeters != c.wantDist {
				t.Fatalf("DistanceMeters = %d, want %d", got.DistanceMeters, c.wantDist)
			}
			if got.Inside != c.wantIn {
				t.Fatalf("Inside = %v at %d m, want %v (limit %d m, production operator is <=)",
					got.Inside, got.DistanceMeters, c.wantIn, domain.CheckinRadiusMeters)
			}
			if got.CentreName != "市一院" {
				t.Fatalf("CentreName = %q, want the trimmed name", got.CentreName)
			}
		})
	}
}

// TestEvaluateFenceDegradedInputs pins what EvaluateFence reports when the fence cannot be measured.
// The refusal itself (43010 out-of-fence vs 43011 no centre coordinate) is asserted in
// internal/modules/order/application/caregiver_fulfillment_test.go; here we only pin that a
// not-computable verdict is never reported as "inside".
func TestEvaluateFenceDegradedInputs(t *testing.T) {
	cases := []struct {
		name         string
		centreFound  bool
		centreLat    float64
		centreLng    float64
		pointLat     float64
		pointLng     float64
		wantChecked  bool
		wantInside   bool
		wantDistance int
	}{
		{"no centre coordinate", false, 0, 0, 30.25, 120.15, false, false, 0},
		{"centre is the 0/0 sentinel", false, 0, 0, 30.25, 120.15, false, false, 0},
		{"centre coordinate invalid though found", true, 999, 120.15, 30.25, 120.15, false, false, 0},
		{"reported point is 0/0", true, 30.25, 120.15, 0, 0, false, false, 0},
		{"reported point out of range", true, 30.25, 120.15, 91, 120.15, false, false, 0},
		{"both valid", true, 30.25, 120.15, 30.254487608615, 120.15, true, true, 499},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := domain.EvaluateFence(c.centreFound, c.centreLat, c.centreLng, c.pointLat, c.pointLng, "  市一院  ")
			if got.Checked != c.wantChecked {
				t.Fatalf("Checked = %v, want %v", got.Checked, c.wantChecked)
			}
			if got.Inside != c.wantInside {
				t.Fatalf("Inside = %v, want %v", got.Inside, c.wantInside)
			}
			if got.DistanceMeters != c.wantDistance {
				t.Fatalf("DistanceMeters = %d, want %d", got.DistanceMeters, c.wantDistance)
			}
			if got.CentreName != "市一院" {
				t.Fatalf("CentreName = %q, want the whitespace-trimmed name", got.CentreName)
			}
		})
	}
}
