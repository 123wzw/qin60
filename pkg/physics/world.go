package physics

import "math"

type RigidBody struct {
	ID        string
	Shape     Shape
	Velocity  Vec2
	Mass      float64
	IsStatic  bool
	IsTrigger bool
	Layer     uint8
	UserData  interface{}
}

type World struct {
	bodies        map[string]*RigidBody
	staticBodies  []*RigidBody
	dynamicBodies []*RigidBody
	gravity       Vec2
}

func NewWorld() *World {
	return &World{
		bodies:        make(map[string]*RigidBody),
		staticBodies:  make([]*RigidBody, 0),
		dynamicBodies: make([]*RigidBody, 0),
		gravity:       ZeroVec,
	}
}

func (w *World) AddBody(body *RigidBody) {
	if _, exists := w.bodies[body.ID]; exists {
		return
	}
	w.bodies[body.ID] = body
	if body.IsStatic {
		w.staticBodies = append(w.staticBodies, body)
	} else {
		w.dynamicBodies = append(w.dynamicBodies, body)
	}
}

func (w *World) RemoveBody(body *RigidBody) {
	w.RemoveBodyByID(body.ID)
}

func (w *World) RemoveBodyByID(id string) {
	body, exists := w.bodies[id]
	if !exists {
		return
	}
	delete(w.bodies, id)
	if body.IsStatic {
		for i, b := range w.staticBodies {
			if b.ID == id {
				w.staticBodies = append(w.staticBodies[:i], w.staticBodies[i+1:]...)
				break
			}
		}
	} else {
		for i, b := range w.dynamicBodies {
			if b.ID == id {
				w.dynamicBodies = append(w.dynamicBodies[:i], w.dynamicBodies[i+1:]...)
				break
			}
		}
	}
}

func (w *World) GetBody(id string) *RigidBody {
	return w.bodies[id]
}

func (w *World) Step(dt float64) {
	for _, body := range w.dynamicBodies {
		body.Velocity = body.Velocity.Add(w.gravity.Mul(dt))
		body.Shape.SetPosition(body.Shape.Position().Add(body.Velocity.Mul(dt)))
	}
	collisions := make([]struct {
		info  CollisionInfo
		body1 *RigidBody
		body2 *RigidBody
	}, 0)
	allBodies := make([]*RigidBody, 0, len(w.dynamicBodies)+len(w.staticBodies))
	allBodies = append(allBodies, w.dynamicBodies...)
	allBodies = append(allBodies, w.staticBodies...)
	for i := 0; i < len(allBodies); i++ {
		for j := i + 1; j < len(allBodies); j++ {
			a := allBodies[i]
			b := allBodies[j]
			if a.IsStatic && b.IsStatic {
				continue
			}
			if a.Layer&b.Layer == 0 {
				continue
			}
			if ok, info := w.detectPair(a, b); ok {
				collisions = append(collisions, struct {
					info  CollisionInfo
					body1 *RigidBody
					body2 *RigidBody
				}{info: info, body1: a, body2: b})
			}
		}
	}
	for _, c := range collisions {
		if c.body1.IsTrigger || c.body2.IsTrigger {
			continue
		}
		ResolveCollision(c.info, c.body1, c.body2)
	}
}

func (w *World) detectPair(a, b *RigidBody) (bool, CollisionInfo) {
	switch sA := a.Shape.(type) {
	case *Circle:
		switch sB := b.Shape.(type) {
		case *Circle:
			return CircleVsCircle(sA, sB)
		case *AABB:
			return CircleVsAABB(sA, sB)
		}
	case *AABB:
		switch sB := b.Shape.(type) {
		case *Circle:
			ok, info := CircleVsAABB(sB, sA)
			if ok {
				info.Normal = info.Normal.Mul(-1)
			}
			return ok, info
		case *AABB:
			return AABBVsAABB(sA, sB)
		}
	}
	return false, CollisionInfo{}
}

func (w *World) Raycast(origin, direction Vec2, maxDist float64, layers uint8) (bool, *RigidBody, Vec2) {
	d := direction.Normalize()
	if d.Length() == 0 {
		return false, nil, ZeroVec
	}
	closestT := maxDist
	var hitBody *RigidBody
	var hitPoint Vec2
	for _, body := range w.bodies {
		if body.Layer&layers == 0 {
			continue
		}
		switch s := body.Shape.(type) {
		case *Circle:
			if t, ok := rayCircle(origin, d, s); ok && t < closestT && t >= 0 {
				closestT = t
				hitBody = body
				hitPoint = origin.Add(d.Mul(t))
			}
		case *AABB:
			if t, ok := rayAABB(origin, d, s); ok && t < closestT && t >= 0 {
				closestT = t
				hitBody = body
				hitPoint = origin.Add(d.Mul(t))
			}
		}
	}
	if hitBody != nil {
		return true, hitBody, hitPoint
	}
	return false, nil, ZeroVec
}

func rayCircle(origin, dir Vec2, c *Circle) (float64, bool) {
	oc := origin.Sub(c.Center)
	a := dir.Dot(dir)
	b := 2.0 * oc.Dot(dir)
	cc := oc.Dot(oc) - c.Radius*c.Radius
	disc := b*b - 4*a*cc
	if disc < 0 {
		return 0, false
	}
	sqrtDisc := math.Sqrt(disc)
	t1 := (-b - sqrtDisc) / (2 * a)
	t2 := (-b + sqrtDisc) / (2 * a)
	if t1 >= 0 {
		return t1, true
	}
	if t2 >= 0 {
		return t2, true
	}
	return 0, false
}

func rayAABB(origin, dir Vec2, a *AABB) (float64, bool) {
	tmin := -math.MaxFloat64
	tmax := math.MaxFloat64
	axes := []struct {
		origin, dir, min, max float64
	}{
		{origin.X, dir.X, a.Min.X, a.Max.X},
		{origin.Y, dir.Y, a.Min.Y, a.Max.Y},
	}
	for _, ax := range axes {
		if math.Abs(ax.dir) < 1e-12 {
			if ax.origin < ax.min || ax.origin > ax.max {
				return 0, false
			}
		} else {
			t1 := (ax.min - ax.origin) / ax.dir
			t2 := (ax.max - ax.origin) / ax.dir
			if t1 > t2 {
				t1, t2 = t2, t1
			}
			if t1 > tmin {
				tmin = t1
			}
			if t2 < tmax {
				tmax = t2
			}
			if tmin > tmax {
				return 0, false
			}
		}
	}
	if tmin >= 0 {
		return tmin, true
	}
	if tmax >= 0 {
		return tmax, true
	}
	return 0, false
}

func (w *World) QueryCircle(center Vec2, radius float64, layers uint8) []*RigidBody {
	result := make([]*RigidBody, 0)
	for _, body := range w.bodies {
		if body.Layer&layers == 0 {
			continue
		}
		switch s := body.Shape.(type) {
		case *Circle:
			if center.Distance(s.Center) <= radius+s.Radius {
				result = append(result, body)
			}
		case *AABB:
			closestX := math.Max(s.Min.X, math.Min(center.X, s.Max.X))
			closestY := math.Max(s.Min.Y, math.Min(center.Y, s.Max.Y))
			if center.Distance(Vec2{closestX, closestY}) <= radius {
				result = append(result, body)
			}
		}
	}
	return result
}

func (w *World) QueryAABB(aabb AABB, layers uint8) []*RigidBody {
	result := make([]*RigidBody, 0)
	for _, body := range w.bodies {
		if body.Layer&layers == 0 {
			continue
		}
		bounds := body.Shape.Bounds()
		if bounds.Min.X <= aabb.Max.X && bounds.Max.X >= aabb.Min.X &&
			bounds.Min.Y <= aabb.Max.Y && bounds.Max.Y >= aabb.Min.Y {
			result = append(result, body)
		}
	}
	return result
}
