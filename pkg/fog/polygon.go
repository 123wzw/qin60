package fog

import (
	"math"
	"sort"
)

type VisibilityPolygon struct {
	Points []VisionPoint
}

func Contains(polygon VisibilityPolygon, x, y float64) bool {
	n := len(polygon.Points)
	if n < 3 {
		return false
	}

	inside := false
	j := n - 1
	for i := 0; i < n; i++ {
		xi := polygon.Points[i].X
		yi := polygon.Points[i].Y
		xj := polygon.Points[j].X
		yj := polygon.Points[j].Y

		if ((yi > y) != (yj > y)) && (x < (xj-xi)*(y-yi)/(yj-yi)+xi) {
			inside = !inside
		}
		j = i
	}

	return inside
}

func Merge(polygons []VisibilityPolygon) VisibilityPolygon {
	if len(polygons) == 0 {
		return VisibilityPolygon{}
	}
	if len(polygons) == 1 {
		return polygons[0]
	}

	var allPoints []VisionPoint
	for _, p := range polygons {
		allPoints = append(allPoints, p.Points...)
	}

	if len(allPoints) == 0 {
		return VisibilityPolygon{}
	}

	type polarPoint struct {
		vp    VisionPoint
		angle float64
		dist  float64
	}

	cx := 0.0
	cy := 0.0
	for _, p := range allPoints {
		cx += p.X
		cy += p.Y
	}
	cx /= float64(len(allPoints))
	cy /= float64(len(allPoints))

	polars := make([]polarPoint, len(allPoints))
	for i, p := range allPoints {
		angle := math.Atan2(p.Y-cy, p.X-cx)
		dist := math.Sqrt((p.X-cx)*(p.X-cx) + (p.Y-cy)*(p.Y-cy))
		polars[i] = polarPoint{vp: p, angle: angle, dist: dist}
	}

	sort.Slice(polars, func(i, j int) bool {
		if math.Abs(polars[i].angle-polars[j].angle) < 1e-10 {
			return polars[i].dist < polars[j].dist
		}
		return polars[i].angle < polars[j].angle
	})

	result := make([]VisionPoint, len(polars))
	for i, p := range polars {
		result[i] = p.vp
	}

	return VisibilityPolygon{Points: result}
}

func ToMask(polygon VisibilityPolygon, width, height int) [][]bool {
	mask := make([][]bool, height)
	for y := range mask {
		mask[y] = make([]bool, width)
	}

	if len(polygon.Points) < 3 {
		return mask
	}

	minX := polygon.Points[0].X
	maxX := polygon.Points[0].X
	minY := polygon.Points[0].Y
	maxY := polygon.Points[0].Y
	for _, p := range polygon.Points {
		if p.X < minX {
			minX = p.X
		}
		if p.X > maxX {
			maxX = p.X
		}
		if p.Y < minY {
			minY = p.Y
		}
		if p.Y > maxY {
			maxY = p.Y
		}
	}

	startY := int(math.Max(0, math.Floor(minY)))
	endY := int(math.Min(float64(height-1), math.Ceil(maxY)))
	startX := int(math.Max(0, math.Floor(minX)))
	endX := int(math.Min(float64(width-1), math.Ceil(maxX)))

	for y := startY; y <= endY; y++ {
		for x := startX; x <= endX; x++ {
			if Contains(polygon, float64(x), float64(y)) {
				mask[y][x] = true
			}
		}
	}

	return mask
}
