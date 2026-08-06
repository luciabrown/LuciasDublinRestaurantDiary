package models

// Status values for a restaurant marker.
const (
	StatusUnvisited = "red"    // default: Haven't Been
	StatusWantToGo  = "yellow" // Want to Go
	StatusVisited   = "green"  // Been There
)

// NextStatus cycles red -> yellow -> green -> red.
func NextStatus(current string) string {
	switch current {
	case StatusUnvisited:
		return StatusWantToGo
	case StatusWantToGo:
		return StatusVisited
	case StatusVisited:
		return StatusUnvisited
	default:
		return StatusUnvisited
	}
}

// Restaurant is a single OSM restaurant point plus your personal diary status.
type Restaurant struct {
	ID      int64   `json:"id"`
	OSMID   string  `json:"osm_id"`
	OSMType string  `json:"osm_type"`
	Name    string  `json:"name"`
	Lat     float64 `json:"lat"`
	Lon     float64 `json:"lon"`
	Cuisine string  `json:"cuisine,omitempty"`
	Address string  `json:"address,omitempty"`
	Status  string  `json:"status"`
}
