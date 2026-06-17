package fog

import (
	"math"
	"sort"
)

type Wall struct {
	X1 float64
	Y1 float64
	X2 float64
	Y2 float64
}

type ObservableEntity interface {
	GetID() string
	GetPosition() (float64, float64)
	IsAlive() bool
}

type VisionSystem struct {
	walls     []Wall
	mapWidth  float64
	mapHeight float64
	resolution float64
}

func NewVisionSystem(mapWidth, mapHeight, resolution float64) *VisionSystem {
	return &VisionSystem{
		walls:     make([]Wall, 0),
		mapWidth:  mapWidth,
		mapHeight: mapHeight,
		resolution: resolution,
	}
}

func (vs *VisionSystem) AddWall(wall Wall) {
	vs.walls = append(vs.walls, wall)
}

func (vs *VisionSystem) ComputeVisibility(originX, originY, viewRadius float64) []VisionPoint {
	allWalls := make([]Wall, len(vs.walls))
	copy(allWalls, vs.walls)

	bounds := []Wall{
		{X1: 0, Y1: 0, X2: vs.mapWidth, Y2: 0},
		{X1: vs.mapWidth, Y1: 0, X2: vs.mapWidth, Y2: vs.mapHeight},
		{X1: vs.mapWidth, Y1: vs.mapHeight, X2: 0, Y2: vs.mapHeight},
		{X1: 0, Y1: vs.mapHeight, X2: 0, Y2: 0},
	}
	allWalls = append(allWalls, bounds...)

	angles := vs.collectAngles(originX, originY, allWalls)

	var points []VisionPoint
	for _, angle := range angles {
		dx := math.Cos(angle)
		dy := math.Sin(angle)

		r := ray{ox: originX, oy: originY, dx: dx, dy: dy}
		pt := castRay(r, allWalls, viewRadius)

		dist := math.Sqrt((pt.X-originX)*(pt.X-originX) + (pt.Y-originY)*(pt.Y-originY))
		if dist > viewRadius {
			pt.X = originX + dx*viewRadius
			pt.Y = originY + dy*viewRadius
		}
		pt.Angle = angle

		r2 := ray{ox: originX, oy: originY, dx: dx - 1e-6, dy: dy - 1e-6}
		pt2 := castRay(r2, allWalls, viewRadius)
		dist2 := math.Sqrt((pt2.X-originX)*(pt2.X-originX) + (pt2.Y-originY)*(pt2.Y-originY))
		if dist2 > viewRadius {
			pt2.X = originX + r2.dx*viewRadius
			pt2.Y = originY + r2.dy*viewRadius
		}
		pt2.Angle = angle - 1e-6

		r3 := ray{ox: originX, oy: originY, dx: dx + 1e-6, dy: dy + 1e-6}
		pt3 := castRay(r3, allWalls, viewRadius)
		dist3 := math.Sqrt((pt3.X-originX)*(pt3.X-originX) + (pt3.Y-originY)*(pt3.Y-originY))
		if dist3 > viewRadius {
			pt3.X = originX + r3.dx*viewRadius
			pt3.Y = originY + r3.dy*viewRadius
		}
		pt3.Angle = angle + 1e-6

		points = append(points, pt2, pt, pt3)
	}

	sort.Slice(points, func(i, j int) bool {
		return points[i].Angle < points[j].Angle
	})

	return points
}

func (vs *VisionSystem) collectAngles(originX, originY float64, walls []Wall) []float64 {
	angleSet := make(map[float64]struct{})

	angleSet[0] = struct{}{}
	angleSet[math.Pi / 2] = struct{}{}
	angleSet[math.Pi] = struct{}{}
	angleSet[3 * math.Pi / 2] = struct{}{}

	for _, w := range walls {
		for _, px := range []float64{w.X1, w.X2} {
			for _, py := range []float64{w.Y1, w.Y2} {
				angle := math.Atan2(py-originY, px-originX)
				angleSet[angle] = struct{}{}
			}
		}
	}

	step := vs.resolution / viewRadiusDefault
	for a := 0.0; a < 2*math.Pi; a += step {
		angleSet[a] = struct{}{}
	}

	angles := make([]float64, 0, len(angleSet))
	for a := range angleSet {
		angles = append(angles, a)
	}

	sort.Float64s(angles)
	return angles
}

const viewRadiusDefault = 100.0

func (vs *VisionSystem) IsVisible(fromX, fromY, toX, toY, viewRadius float64) bool {
	dx := toX - fromX
	dy := toY - fromY
	dist := math.Sqrt(dx*dx + dy*dy)

	if dist > viewRadius {
		return false
	}

	r := ray{ox: fromX, oy: fromY, dx: dx, dy: dy}
	closestT := 1.0

	for i := range vs.walls {
		hit, t, _ := raySegmentIntersect(r, vs.walls[i].X1, vs.walls[i].Y1, vs.walls[i].X2, vs.walls[i].Y2)
		if hit && t < closestT {
			closestT = t
		}
	}

	return closestT >= 1.0-1e-6
}

func (vs *VisionSystem) GetVisiblePlayers(observerX, observerY, viewRadius float64, players []ObservableEntity) []string {
	var visible []string

	polygon := VisibilityPolygon{Points: vs.ComputeVisibility(observerX, observerY, viewRadius)}

	for _, p := range players {
		if !p.IsAlive() {
			continue
		}
		px, py := p.GetPosition()
		if Contains(polygon, px, py) {
			visible = append(visible, p.GetID())
		}
	}

	return visible
}
