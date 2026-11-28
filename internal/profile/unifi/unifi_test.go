package unifi

import (
	"slices"
	"testing"
	"time"

	"github.com/rtan-hause/webdav-nvr-player/internal/profile"
)

func TestClassify(t *testing.T) {
	p := Profile{}
	for _, tc := range []struct {
		path   string
		kind   profile.Kind
		camera string
		start  string // UTC
	}{
		// unifi-protect-backup strips characters outside [\w\-_.()/ ], so
		// detection types keep their parentheses and spaces.
		{"2026/11/28/Front Door 2026-11-28T01-30-15Z smartDetectZone (person vehicle).mp4", profile.Clip, "Front Door", "2026-11-28 01:30:15"},
		{"2026/11/28/Driveway 2026-11-28T23-59-59Z motion.mp4", profile.Clip, "Driveway", "2026-11-28 23:59:59"},
		{"Garage 2026-01-01T00-00-00Z ring.MP4", profile.Clip, "Garage", "2026-01-01 00:00:00"},
		// No detection type, and camera names with spaces, dashes and underscores.
		{"2026/11/28/G4 Doorbell Pro_2 - Side 2026-11-28T12-00-00Z.mp4", profile.Clip, "G4 Doorbell Pro_2 - Side", "2026-11-28 12:00:00"},

		// Ignored.
		{"2026/11/28/Front Door 2026-11-28T01-30-15 motion.mp4", profile.Ignore, "", ""},  // no Z
		{"2026/11/28/Front Door 2026-13-28T01-30-15Z motion.mp4", profile.Ignore, "", ""}, // month 13
		{"2026/11/28/Front Door 2026-11-28T01-30-15Z motion.jpg", profile.Ignore, "", ""}, // not a clip
		{"2026/11/28/ 2026-11-28T01-30-15Z motion.mp4", profile.Ignore, "", ""},           // no camera
		{"2026/11/28/2026-11-28T01-30-15Z motion.mp4", profile.Ignore, "", ""},            // no camera
		{"2026/11/28/Living Room_00_20261128013015.mp4", profile.Ignore, "", ""},          // Reolink name
		{"Front Door/2026-11-28/2026-11-28T01-31-07 motion.mp4", profile.Ignore, "", ""},  // tool's default layout
		{"2026/11/28/Front Door 2026-11-28T01-30-15Z motion.mp4.partial", profile.Ignore, "", ""},
	} {
		t.Run(tc.path, func(t *testing.T) {
			m := p.Classify(tc.path)
			if m.Kind != tc.kind {
				t.Fatalf("kind = %v, want %v", m.Kind, tc.kind)
			}
			if tc.kind == profile.Ignore {
				return
			}
			if m.Camera != tc.camera || m.Channel != "" || !m.UTC || m.Local.Format("2006-01-02 15:04:05") != tc.start {
				t.Fatalf("got camera=%q channel=%q utc=%v local=%s", m.Camera, m.Channel, m.UTC, m.Local)
			}
		})
	}
}

// The name is UTC, so the camera time zone must not shift it.
func TestMediaInIgnoresCameraZone(t *testing.T) {
	la, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		t.Fatal(err)
	}
	m := Profile{}.Classify("2026/11/28/Front Door 2026-11-28T01-30-15Z motion.mp4")
	if got := m.In(la).UTC().Format(time.RFC3339); got != "2026-11-28T01:30:15Z" {
		t.Fatalf("UTC = %s", got)
	}
	if got := m.In(la).Format("2006-01-02 15:04"); got != "2026-11-27 17:30" {
		t.Fatalf("local = %s", got)
	}
}

func TestDateDirsAndRegistry(t *testing.T) {
	want := []string{"2026/12/31", "2027/01/01", "2027/01/02"}
	if got := (Profile{}).DateDirs(2027, time.January, 1); !slices.Equal(got, want) {
		t.Fatalf("DateDirs = %v, want %v", got, want)
	}
	p, err := profile.Lookup("unifi")
	if err != nil || p.ID() != "unifi" {
		t.Fatalf("registry lookup: %v %v", p, err)
	}
}
