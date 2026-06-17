package fog

import "math"

type ray struct {
	ox float64
	oy float64
	dx float64
	dy float64
}

type VisionPoint struct {
	X     float64
	Y     float64
	Angle float64
}

func raySegmentIntersect(r ray, x1, y1, x2, y2 float64) (bool, float64, float64) {
	sx := x2 - x1
	sy := y2 - y1

	denom := r.dx*sy - r.dy*sx
	if math.Abs(denom) < 1e-10 {
		return false, 0, 0
	}

	t := ((x1-r.ox)*sy - (y1-r.oy)*sx) / denom
	u := ((x1-r.ox)*r.dy - (y1-r.oy)*r.dx) / denom

	if t < 1e-10 || u < 0 || u > 1 {
		return false, 0, 0
	}

	ix := r.ox + r.dx*t
	iy := r.oy + r.dy*t
	dist := math.Sqrt((ix-r.ox)*(ix-r.ox) + (iy-r.oy)*(iy-r.oy))

	return true, t, dist
}

func castRay(r ray, walls []Wall, maxDist float64) VisionPoint {
	closestT := maxDist / math.Sqrt(r.dx*r.dx+r.dy*r.dy)
	if closestT < 1 {
		closestT = 1
	}
	for i := range walls {
		found, t, _ := raySegmentIntersect(r, walls[i].X1, walls[i].Y1, walls[i].X2, walls[i].Y2)
		if found && t < closestT {
			closestT = t
		}
	}

	ptX := r.ox + r.dx*closestT
	ptY := r.oy + r.dy*closestT
	angle := math.Atan2(r.dy, r.dx)

	return VisionPoint{
		X:     ptX,
		Y:     ptY,
		Angle: angle,
	}
}
