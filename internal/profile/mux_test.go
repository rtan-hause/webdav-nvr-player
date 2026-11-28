package profile_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rtan-hause/webdav-nvr-player/internal/profile"
	_ "github.com/rtan-hause/webdav-nvr-player/internal/profile/reolink"
	_ "github.com/rtan-hause/webdav-nvr-player/internal/profile/unifi"
)

func TestParseSingle(t *testing.T) {
	p, err := profile.Parse(" Reolink ")
	if err != nil || p.ID() != "reolink" {
		t.Fatalf("Parse = %v, %v", p, err)
	}
	if _, err := profile.Parse("hikvision"); err == nil {
		t.Fatal("unknown profile should error")
	}
}

func TestMuxRoutesByFolder(t *testing.T) {
	p, err := profile.Parse("reolink, UniFi=/Protect Clips/")
	if err != nil {
		t.Fatal(err)
	}
	if p.ID() != "reolink,unifi=Protect Clips" {
		t.Fatalf("ID = %q", p.ID())
	}
	for _, tc := range []struct {
		path   string
		kind   profile.Kind
		camera string
		utc    bool
	}{
		{"2026/11/06/Living Room_00_20261106215852.mp4", profile.Clip, "Living Room", false},
		{"/2026/11/06/Living Room_00_20261106215851.jpg", profile.Snapshot, "Living Room", false},
		{"Protect Clips/2026/11/28/Front Door 2026-11-28T01-30-15-0800 motion.mp4", profile.Clip, "Front Door", true},
		// Each folder only uses its own profile.
		{"Protect Clips/2026/11/06/Living Room_00_20261106215852.mp4", profile.Ignore, "", false},
		{"2026/11/28/Front Door 2026-11-28T01-30-15-0800 motion.mp4", profile.Ignore, "", false},
		// A folder that merely starts with the same name isn't it.
		{"Protect Clips2/2026/11/28/Front Door 2026-11-28T01-30-15-0800 motion.mp4", profile.Ignore, "", false},
	} {
		t.Run(tc.path, func(t *testing.T) {
			m := p.Classify(tc.path)
			if m.Kind != tc.kind || m.Camera != tc.camera || m.UTC != tc.utc {
				t.Fatalf("got kind=%v camera=%q utc=%v", m.Kind, m.Camera, m.UTC)
			}
		})
	}

	want := []string{"2026/11/28", "Protect Clips/2026/11/27", "Protect Clips/2026/11/28", "Protect Clips/2026/11/29"}
	if got := p.DateDirs(2026, time.November, 28); !slices.Equal(got, want) {
		t.Fatalf("DateDirs = %v, want %v", got, want)
	}
	reolink, _ := profile.Lookup("reolink")
	if p.Pairing() != reolink.Pairing() {
		t.Fatalf("Pairing = %+v, want the first profile's", p.Pairing())
	}
}

func TestParseCleansFolders(t *testing.T) {
	p, err := profile.Parse("reolink,unifi=./unifi//")
	if err != nil {
		t.Fatal(err)
	}
	if p.ID() != "reolink,unifi=unifi" {
		t.Fatalf("ID = %q", p.ID())
	}
	if m := p.Classify("unifi/2026/11/28/Front Door 2026-11-28T01-30-15-0800 motion.mp4"); m.Kind != profile.Clip {
		t.Fatalf("kind = %v", m.Kind)
	}
}

func TestMuxWithoutRoot(t *testing.T) {
	p, err := profile.Parse("unifi=unifi")
	if err != nil {
		t.Fatal(err)
	}
	if m := p.Classify("2026/11/06/Living Room_00_20261106215852.mp4"); m.Kind != profile.Ignore {
		t.Fatalf("file outside every folder: kind = %v", m.Kind)
	}
	if m := p.Classify("unifi/2026/11/28/Front Door 2026-11-28T01-30-15-0800 motion.mp4"); m.Kind != profile.Clip {
		t.Fatalf("kind = %v", m.Kind)
	}
}

func TestParseErrors(t *testing.T) {
	for spec, want := range map[string]string{
		"reolink,unifi":           "both cover the root",
		"reolink=a,unifi=a/":      "both use folder",
		"reolink,unifi=":          "must be a path",
		"reolink,unifi=../x":      "must be a path",
		"reolink,unifi=.":         "must be a path",
		"reolink,unifi=a/../..":   "must be a path",
		"reolink=a,unifi=./a":     "both use folder",
		"reolink,hikvision=other": "unknown camera profile",
	} {
		_, err := profile.Parse(spec)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Parse(%q) = %v, want error containing %q", spec, err, want)
		}
	}
}
