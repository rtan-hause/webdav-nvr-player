// Package unifi is the profile for UniFi Protect event clips saved by
// unifi-protect-backup (github.com/ep1cman/unifi-protect-backup).
//
// That tool names files with a Python format string over each Protect event,
// after converting the event's times to the Protect console's time zone. This
// profile expects the UTC offset in the name, so it never depends on that zone:
//
//	FILE_STRUCTURE_FORMAT={event.start:%Y/%m/%d}/{camera_name} {event.start:%Y-%m-%dT%H-%M-%S%z} {detection_type}.mp4
//
// for example "2026/11/28/Front Door 2026-11-28T15-38-50-0800 smartDetectZone (vehicle).mp4":
// a date folder and start time in the console's zone, the offset from UTC,
// then what triggered the event. The tool strips "+" from names, so an offset
// east of UTC appears as bare digits ("T09-00-000100" is 09:00 at +01:00).
// The tool's default layout ({camera_name}/{date}/{event.end} ...) doesn't
// work here: it names clips by when they end, has no offset, and puts cameras
// above dates, so one day's files can't be listed without knowing the cameras.
//
// Each event is one regular (not fragmented) MP4. No snapshots are uploaded.
package unifi

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/rtan-hause/webdav-nvr-player/internal/profile"
)

func init() { profile.Register(Profile{}) }

// Profile implements profile.Profile for unifi-protect-backup uploads.
type Profile struct{}

// The camera is matched lazily so the first "<space><timestamp><offset>" ends
// it; the detection type after the timestamp is optional.
var name = regexp.MustCompile(`^(.+?) (\d{4}-\d{2}-\d{2}T\d{2}-\d{2}-\d{2})(-?)(\d{2})(\d{2})(?: .*)?\.([A-Za-z0-9]+)$`)

func (Profile) ID() string   { return "unifi" }
func (Profile) Name() string { return "UniFi Protect (unifi-protect-backup)" }

// Classify reads the camera and start instant from the file name. Folders are
// not consulted.
func (Profile) Classify(relPath string) profile.Media {
	base := relPath[strings.LastIndex(relPath, "/")+1:]
	m := name.FindStringSubmatch(base)
	if m == nil || !strings.EqualFold(m[6], "mp4") {
		return profile.Media{}
	}
	wall, err := time.Parse("2006-01-02T15-04-05", m[2])
	if err != nil {
		return profile.Media{} // e.g. month 13
	}
	oh, _ := strconv.Atoi(m[4])
	om, _ := strconv.Atoi(m[5])
	if oh > 14 || om > 59 {
		return profile.Media{}
	}
	offset := oh*3600 + om*60
	if m[3] == "-" {
		offset = -offset
	}
	camera := strings.TrimSpace(m[1])
	if camera == "" {
		return profile.Media{}
	}
	start := time.Date(wall.Year(), wall.Month(), wall.Day(), wall.Hour(), wall.Minute(), wall.Second(), 0, time.FixedZone("", offset))
	return profile.Media{Kind: profile.Clip, Camera: camera, Local: start.UTC(), UTC: true}
}

// DateDirs: folders are dates in the Protect console's zone, which may differ
// from CAMERA_TZ, so a camera-local day can overlap the day before or after.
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
