package departure

import "math"

const GuardExit uint16 = 1200

type Guard struct {
	Enabled   bool
	Radius    int
	Lat, Lon  float64
	LastAlert int64 // Unix seconds, shared by both delivery channels
}

func (g Guard) Outside(lat, lon float64) bool {
	const rad = math.Pi / 180
	x := math.Sin((lat - g.Lat) * rad / 2)
	y := math.Sin((lon - g.Lon) * rad / 2)
	return x*x+math.Cos(lat*rad)*math.Cos(g.Lat*rad)*y*y > math.Pow(math.Sin(float64(g.Radius)/(2*6371000)), 2)
}
func (g Guard) AlertDue(lat, lon float64, now int64) bool {
	return g.Enabled && (g.LastAlert == 0 || now-g.LastAlert >= 3600) && g.Outside(lat, lon)
}
