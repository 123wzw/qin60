package physics

type Shape interface {
	Position() Vec2
	SetPosition(Vec2)
	Bounds() AABB
	Intersects(Shape) bool
}

type Circle struct {
	Center Vec2
	Radius float64
}

func (c *Circle) Position() Vec2 {
	return c.Center
}

func (c *Circle) SetPosition(pos Vec2) {
	c.Center = pos
}

func (c *Circle) Bounds() AABB {
	return AABB{
		Min: Vec2{c.Center.X - c.Radius, c.Center.Y - c.Radius},
		Max: Vec2{c.Center.X + c.Radius, c.Center.Y + c.Radius},
	}
}

func (c *Circle) Intersects(other Shape) bool {
	switch o := other.(type) {
	case *Circle:
		ok, _ := CircleVsCircle(c, o)
		return ok
	case *AABB:
		ok, _ := CircleVsAABB(c, o)
		return ok
	}
	return false
}

type AABB struct {
	Min Vec2
	Max Vec2
}

func NewAABB(minX, minY, maxX, maxY float64) AABB {
	return AABB{
		Min: Vec2{minX, minY},
		Max: Vec2{maxX, maxY},
	}
}

func (a *AABB) Position() Vec2 {
	return Vec2{
		X: (a.Min.X + a.Max.X) / 2,
		Y: (a.Min.Y + a.Max.Y) / 2,
	}
}

func (a *AABB) SetPosition(pos Vec2) {
	halfW := (a.Max.X - a.Min.X) / 2
	halfH := (a.Max.Y - a.Min.Y) / 2
	a.Min = Vec2{pos.X - halfW, pos.Y - halfH}
	a.Max = Vec2{pos.X + halfW, pos.Y + halfH}
}

func (a *AABB) Bounds() AABB {
	return *a
}

func (a *AABB) Intersects(other Shape) bool {
	switch o := other.(type) {
	case *Circle:
		ok, _ := CircleVsAABB(o, a)
		return ok
	case *AABB:
		ok, _ := AABBVsAABB(a, o)
		return ok
	}
	return false
}
