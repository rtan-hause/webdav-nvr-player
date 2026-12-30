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
		utc    string
	}{
		// Real names from the SFTPGo share (console in America/Los_Angeles).
		// The tool strips characters outside [\w\-_.()/ ], so detection types
		// keep their parentheses and spaces, and "+" offsets lose their sign.
		{"2026/11/28/Front Door G4 2026-11-28T15-38-50-0800 smartDetectZone (vehicle).mp4", profile.Clip, "Front Door G4", "2026-11-28 23:38:50"},
		{"2026/11/24/Front Door G4 2026-11-24T10-04-32-0800 smartDetectZone (person vehicle).mp4", profile.Clip, "Front Door G4", "2026-11-24 18:04:32"},
		{"2026/07/04/Driveway 2026-07-04T21-00-00-0700 motion.mp4", profile.Clip, "Driveway", "2026-07-05 04:00:00"},
		{"Garage 2026-01-01T09-00-000100 ring.MP4", profile.Clip, "Garage", "2026-01-01 08:00:00"},
		{"Porch 2026-01-01T09-00-00-0000 motion.mp4", profile.Clip, "Porch", "2026-01-01 09:00:00"},
		{"Shed 2026-01-01T09-00-00-0930 motion.mp4", profile.Clip, "Shed", "2026-01-01 18:30:00"},
		// No detection type, and camera names with spaces, dashes and underscores.
		{"2026/11/28/G4 Doorbell Pro_2 - Side 2026-11-28T12-00-00-0800.mp4", profile.Clip, "G4 Doorbell Pro_2 - Side", "2026-11-28 20:00:00"},

		// Ignored.
		{"2026/11/28/Front Door 2026-11-28T15-38-50 motion.mp4", profile.Ignore, "", ""},      // no offset
		{"2026/11/28/Front Door 2026-11-28T15-38-50Z motion.mp4", profile.Ignore, "", ""},     // old "Z" names were not UTC
		{"2026/11/28/Front Door 2026-13-28T15-38-50-0800 motion.mp4", profile.Ignore, "", ""}, // month 13
		{"2026/11/28/Front Door 2026-11-28T15-38-50-1500 motion.mp4", profile.Ignore, "", ""}, // offset hours
		{"2026/11/28/Front Door 2026-11-28T15-38-50-0860 motion.mp4", profile.Ignore, "", ""}, // offset minutes
		{"2026/11/28/Front Door 2026-11-28T15-38-50-0800 motion.jpg", profile.Ignore, "", ""}, // not a clip
		{"2026/11/28/ 2026-11-28T15-38-50-0800 motion.mp4", profile.Ignore, "", ""},           // no camera
		{"2026/11/28/2026-11-28T15-38-50-0800 motion.mp4", profile.Ignore, "", ""},            // no camera
		{"2026/11/28/Living Room_00_20261128153850.mp4", profile.Ignore, "", ""},              // Reolink name
		{"Front Door/2026-11-28/2026-11-28T15-38-59 motion.mp4", profile.Ignore, "", ""},      // tool's default layout
		{"2026/11/28/Front Door 2026-11-28T15-38-50-0800 motion.mp4.partial", profile.Ignore, "", ""},
	} {
		t.Run(tc.path, func(t *testing.T) {
			m := p.Classify(tc.path)
			if m.Kind != tc.kind {
				t.Fatalf("kind = %v, want %v", m.Kind, tc.kind)
			}
			if tc.kind == profile.Ignore {
				return
			}
			if m.Camera != tc.camera || m.Channel != "" || !m.UTC || m.Local.Format("2006-01-02 15:04:05") != tc.utc {
				t.Fatalf("got camera=%q channel=%q utc=%v local=%s", m.Camera, m.Channel, m.UTC, m.Local)
			}
		})
	}
}

// The name carries its own offset, so the camera time zone must not shift it.
func TestMediaInIgnoresCameraZone(t *testing.T) {
	la, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		t.Fatal(err)
	}
	m := Profile{}.Classify("2026/11/28/Front Door G4 2026-11-28T15-38-50-0800 smartDetectZone (vehicle).mp4")
	if got := m.In(la, time.Time{}).UTC().Format(time.RFC3339); got != "2026-11-28T23:38:50Z" {
		t.Fatalf("UTC = %s", got)
	}
	if got := m.In(la, time.Time{}).Format("2006-01-02 15:04:05"); got != "2026-11-28 15:38:50" {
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
