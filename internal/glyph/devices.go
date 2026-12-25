package glyph

import "fmt"

// Group is a run of consecutive zones that follow one band of the music (a "strip").
type Group struct {
	Name     string `json:"name"`
	Label    string `json:"label"` // letter used by Nothing's SDK (C, A, B ...)
	Start    int    `json:"start"` // first zone index in the ringtone CSV
	Count    int    `json:"count"`
	Band     string `json:"band"`     // bass | mid | high
	CustomID int    `json:"customId"` // dot id shown in Composer's timeline (CUSTOM1 tag)
}

// Device describes one phone's Glyph layout and how its ringtone must be tagged.
// Sources: Nothing's Glyph-Developer-Kit (zone indices) and SebiAi/custom-nothing-glyph-tools
// docs (COMPOSER / CUSTOM2 strings, CUSTOM1 ids).
type Device struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Zones    int     `json:"zones"`
	Cols     string  `json:"cols"` // CUSTOM2 tag
	Composer string  `json:"-"`    // COMPOSER tag
	Status   string  `json:"status"`
	Groups   []Group `json:"groups"`
}

func (d Device) ColsN() int { return d.Zones }

var (
	Phone1 = Device{"phone1", "Phone (1)", 5, "5cols", "v1-Spacewar Glyph Composer", "documented", []Group{
		{"Camera", "A", 0, 1, "mid", 0}, {"Diagonal", "B", 1, 1, "high", 1}, {"Battery", "C", 2, 1, "bass", 2},
		{"USB line", "D", 3, 1, "mid", 3}, {"USB dot", "E", 4, 1, "high", 4}}}

	Phone2 = Device{"phone2", "Phone (2)", 33, "33cols", "v1-Pong Glyph Composer", "documented", []Group{
		{"Camera top", "A1", 0, 1, "mid", 0}, {"Camera bottom", "A2", 1, 1, "mid", 0}, {"Diagonal", "B", 2, 1, "high", 1},
		{"Battery ring", "C", 3, 21, "bass", 2}, {"USB dot", "E", 24, 1, "high", 3}, {"USB line", "D", 25, 8, "mid", 4}}}

	Phone2a = Device{"phone2a", "Phone (2a)", 26, "26cols", "v1-Pacman Glyph Composer", "documented", []Group{
		{"Top left", "C", 0, 24, "bass", 0}, {"Middle right", "B", 24, 1, "mid", 1}, {"Bottom left", "A", 25, 1, "high", 2}}}

	Phone2aPlus = Device{"phone2aplus", "Phone (2a) Plus", 26, "26cols", "v1-PacmanPro Glyph Composer", "documented", Phone2a.Groups}

	// Phone3a covers the (3a) and (3a) Pro: same layout. Tested by a community tool on Nothing OS (Nov 2026).
	Phone3a = Device{"phone3a", "Phone (3a) / (3a) Pro", 36, "36cols", "v1-Asteroids Glyph Composer", "documented", []Group{
		{"Top left", "C", 0, 20, "bass", 0}, {"Middle right", "A", 20, 11, "mid", 1}, {"Bottom left", "B", 31, 5, "high", 2}}}

	Devices = []Device{Phone3a, Phone2a, Phone2aPlus, Phone2, Phone1}
)

// DeviceByID returns nil for unknown ids.
func DeviceByID(id string) *Device {
	for i := range Devices {
		if Devices[i].ID == id {
			return &Devices[i]
		}
	}
	return nil
}

func (d Device) String() string { return fmt.Sprintf("%s (%d zones)", d.Name, d.Zones) }
