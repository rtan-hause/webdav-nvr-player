// Package unifi is the profile for UniFi Protect event clips saved by
// unifi-protect-backup (github.com/ep1cman/unifi-protect-backup).
//
// That tool names files with a Python format string over each Protect event,
// and Protect reports event times in UTC. This profile expects
//
//	FILE_STRUCTURE_FORMAT={event.start:%Y/%m/%d}/{camera_name} {event.start:%Y-%m-%dT%H-%M-%S}Z {detection_type}.mp4
//
// for example "2026/11/28/Front Door 2026-11-28T01-30-15Z smartDetectZone (person).mp4":
// a UTC date folder, then the camera name, the event's UTC start and what
// triggered it. The tool's default layout ({camera_name}/{date}/{event.end}
// ...) doesn't work here: it names clips by when they end, and puts cameras
// above dates, so one day's files can't be listed without knowing the cameras.
//
// Each event is one regular (not fragmented) MP4. No snapshots are uploaded.
package unifi

import (
	"regexp"
	"strings"
	"time"

	"github.com/rtan-hause/webdav-nvr-player/internal/profile"
)

func init() { profile.Register(Profile{}) }

// Profile implements profile.Profile for unifi-protect-backup uploads.
type Profile struct{}

// The camera is matched lazily so the first "<space><timestamp>Z" ends it;
// the detection type after the timestamp is optional.
var name = regexp.MustCompile(`^(.+?) (\d{4}-\d{2}-\d{2}T\d{2}-\d{2}-\d{2})Z(?: .*)?\.([A-Za-z0-9]+)$`)

func (Profile) ID() string   { return "unifi" }
func (Profile) Name() string { return "UniFi Protect (unifi-protect-backup)" }

// Classify reads the camera and UTC start from the file name. Folders are not
// consulted.
func (Profile) Classify(relPath string) profile.Media {
	base := relPath[strings.LastIndex(relPath, "/")+1:]
	m := name.FindStringSubmatch(base)
	if m == nil || !strings.EqualFold(m[3], "mp4") {
		return profile.Media{}
	}
	start, err := time.Parse("2006-01-02T15-04-05", m[2])
	if err != nil {
		return profile.Media{} // e.g. month 13
	}
	camera := strings.TrimSpace(m[1])
	if camera == "" {
		return profile.Media{}
	}
	return profile.Media{Kind: profile.Clip, Camera: camera, Local: start, UTC: true}
}

// DateDirs: folders are UTC dates, and one camera-local day overlaps up to
// three of them (the day before or after, depending on the zone).
func (Profile) DateDirs(year int, month time.Month, day int) []string {
	d := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	return []string{
		d.AddDate(0, 0, -1).Format("2006/01/02"),
		d.Format("2006/01/02"),
		d.AddDate(0, 0, 1).Format("2006/01/02"),
	}
}

// Pairing: there are no snapshots, so take a thumbnail from the video at once.
func (Profile) Pairing() profile.Pairing { return profile.Pairing{} }
