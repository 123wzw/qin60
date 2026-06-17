package physics

import "math"

type CollisionInfo struct {
	Normal Vec2
	Depth  float64
	Point  Vec2
}

func CircleVsCircle(a, b *Circle) (bool, CollisionInfo) {
	diff := b.Center.Sub(a.Center)
	dist := diff.Length()
	sumR := a.Radius + b.Radius
	if dist >= sumR {
		return false, CollisionInfo{}
	}
	if dist == 0 {
		return true, CollisionInfo{
			Normal: Vec2{1, 0},
			Depth:  sumR,
			Point:  a.Center,
		}
	}
	normal := diff.Normalize()
	return true, CollisionInfo{
		Normal: normal,
		Depth:  sumR - dist,
		Point:  a.Center.Add(normal.Mul(a.Radius)),
	}
}

func CircleVsAABB(c *Circle, a *AABB) (bool, CollisionInfo) {
	closestX := math.Max(a.Min.X, math.Min(c.Center.X, a.Max.X))
	closestY := math.Max(a.Min.Y, math.Min(c.Center.Y, a.Max.Y))
	closest := Vec2{closestX, closestY}
	diff := c.Center.Sub(closest)
	dist := diff.Length()
	if dist >= c.Radius {
		return false, CollisionInfo{}
	}
	if dist == 0 {
		halfW := (a.Max.X - a.Min.X) / 2
		halfH := (a.Max.Y - a.Min.Y) / 2
		dx := c.Center.X - (a.Min.X + halfW)
		dy := c.Center.Y - (a.Min.Y + halfH)
		overlapX := halfW - math.Abs(dx)
		overlapY := halfH - math.Abs(dy)
		if overlapX < overlapY {
			if dx >= 0 {
				return true, CollisionInfo{
					Normal: Vec2{1, 0},
					Depth:  overlapX + c.Radius,
					Point:  Vec2{a.Max.X, c.Center.Y},
				}
			}
			return true, CollisionInfo{
				Normal: Vec2{-1, 0},
				Depth:  overlapX + c.Radius,
				Point:  Vec2{a.Min.X, c.Center.Y},
			}
		}
		if dy >= 0 {
			return true, CollisionInfo{
				Normal: Vec2{0, 1},
				Depth:  overlapY + c.Radius,
				Point:  Vec2{c.Center.X, a.Max.Y},
			}
		}
		return true, CollisionInfo{
			Normal: Vec2{0, -1},
			Depth:  overlapY + c.Radius,
			Point:  Vec2{c.Center.X, a.Min.Y},
		}
	}
	normal := diff.Normalize()
	return true, CollisionInfo{
		Normal: normal,
		Depth:  c.Radius - dist,
		Point:  closest,
	}
}

func AABBVsAABB(a, b *AABB) (bool, CollisionInfo) {
	overlapX := math.Min(a.Max.X, b.Max.X) - math.Max(a.Min.X, b.Min.X)
	overlapY := math.Min(a.Max.Y, b.Max.Y) - math.Max(a.Min.Y, b.Min.Y)
	if overlapX <= 0 || overlapY <= 0 {
		return false, CollisionInfo{}
	}
	centerA := a.Position()
	centerB := b.Position()
	dx := centerB.X - centerA.X
	dy := centerB.Y - centerA.Y
	if overlapX < overlapY {
		normalX := -1.0
		if dx >= 0 {
			normalX = 1
		}
		point := Vec2{
			X: math.Max(a.Min.X, b.Min.X),
			Y: math.Max(a.Min.Y, b.Min.Y) + overlapY/2,
		}
		return true, CollisionInfo{
			Normal: Vec2{normalX, 0},
			Depth:  overlapX,
			Point:  point,
		}
	}
	normalY := -1.0
	if dy >= 0 {
		normalY = 1
	}
	point := Vec2{
		X: math.Max(a.Min.X, b.Min.X) + overlapX/2,
		Y: math.Max(a.Min.Y, b.Min.Y),
	}
	return true, CollisionInfo{
		Normal: Vec2{0, normalY},
		Depth:  overlapY,
		Point:  point,
	}
}

func ResolveCollision(info CollisionInfo, body1, body2 *RigidBody) {
	if body1.IsStatic && body2.IsStatic {
		return
	}
	totalInvMass := 0.0
	if !body1.IsStatic {
		totalInvMass += 1.0 / body1.Mass
	}
	if !body2.IsStatic {
		totalInvMass += 1.0 / body2.Mass
	}
	if totalInvMass == 0 {
		return
	}
	correction := info.Normal.Mul(info.Depth / totalInvMass)
	if !body1.IsStatic {
		body1.Shape.SetPosition(body1.Shape.Position().Sub(correction.Mul(1.0 / body1.Mass)))
	}
	if !body2.IsStatic {
		body2.Shape.SetPosition(body2.Shape.Position().Add(correction.Mul(1.0 / body2.Mass)))
	}
	relVel := body2.Velocity.Sub(body1.Velocity)
	velAlongNormal := relVel.Dot(info.Normal)
	if velAlongNormal > 0 {
		return
	}
	e := 0.8
	j := -(1 + e) * velAlongNormal / totalInvMass
	impulse := info.Normal.Mul(j)
	if !body1.IsStatic {
		body1.Velocity = body1.Velocity.Sub(impulse.Mul(1.0 / body1.Mass))
	}
	if !body2.IsStatic {
		body2.Velocity = body2.Velocity.Add(impulse.Mul(1.0 / body2.Mass))
	}
}
