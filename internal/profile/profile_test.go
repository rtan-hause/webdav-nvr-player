package profile_test

import (
	"testing"
	"time"

	"github.com/rtan-hause/webdav-nvr-player/internal/profile"
)

func TestInWhenClocksChange(t *testing.T) {
	for _, tc := range []struct {
		name, zone, local string
		uploaded          string // UTC; "" if unknown
		want              string // UTC
	}{
		// Los Angeles, 1 November 2026: 01:00-02:00 happens in PDT (UTC-7), then again in PST (UTC-8).
		{"first pass", "America/Los_Angeles", "2026-11-01 01:30:00", "2026-11-01T08:30:40Z", "2026-11-01T08:30:00Z"},
		{"first pass, slow upload", "America/Los_Angeles", "2026-11-01 01:30:00", "2026-11-01T09:15:00Z", "2026-11-01T08:30:00Z"},
		{"second pass", "America/Los_Angeles", "2026-11-01 01:30:00", "2026-11-01T09:30:40Z", "2026-11-01T09:30:00Z"},
		{"second pass, slow upload", "America/Los_Angeles", "2026-11-01 01:30:00", "2026-11-01T10:15:00Z", "2026-11-01T09:30:00Z"},
		{"second pass, server clock behind", "America/Los_Angeles", "2026-11-01 01:30:00", "2026-11-01T09:29:30Z", "2026-11-01T09:30:00Z"},
		{"second pass, first second", "America/Los_Angeles", "2026-11-01 01:00:00", "2026-11-01T09:00:30Z", "2026-11-01T09:00:00Z"},
		{"copied days later", "America/Los_Angeles", "2026-11-01 01:30:00", "2026-11-05T12:00:00Z", "2026-11-01T08:30:00Z"},
		{"upload time unknown", "America/Los_Angeles", "2026-11-01 01:30:00", "", "2026-11-01T08:30:00Z"},
		// Only that hour is in doubt.
		{"before the repeated hour", "America/Los_Angeles", "2026-11-01 00:59:59", "2026-11-01T09:00:30Z", "2026-11-01T07:59:59Z"},
		{"after the repeated hour", "America/Los_Angeles", "2026-11-01 02:00:00", "2026-11-01T10:00:30Z", "2026-11-01T10:00:00Z"},
		{"clocks go forward", "America/Los_Angeles", "2026-03-08 03:30:00", "2026-03-08T10:30:40Z", "2026-03-08T10:30:00Z"},
		{"ordinary day", "America/Los_Angeles", "2026-11-06 21:58:52", "2026-11-07T06:58:52Z", "2026-11-07T05:58:52Z"},
		// Zones east of UTC, and a change of half an hour.
		{"Berlin, first pass", "Europe/Berlin", "2026-10-25 02:30:00", "2026-10-25T00:30:40Z", "2026-10-25T00:30:00Z"},
		{"Berlin, second pass", "Europe/Berlin", "2026-10-25 02:30:00", "2026-10-25T01:30:40Z", "2026-10-25T01:30:00Z"},
		{"Lord Howe, second pass", "Australia/Lord_Howe", "2026-04-05 01:45:00", "2026-04-04T15:15:40Z", "2026-04-04T15:15:00Z"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			loc, err := time.LoadLocation(tc.zone)
			if err != nil {
				t.Fatal(err)
			}
			local, err := time.Parse(time.DateTime, tc.local)
			if err != nil {
				t.Fatal(err)
			}
			var uploaded time.Time
			if tc.uploaded != "" {
				if uploaded, err = time.Parse(time.RFC3339, tc.uploaded); err != nil {
					t.Fatal(err)
				}
			}
			got := profile.Media{Local: local}.In(loc, uploaded)
			if s := got.UTC().Format(time.RFC3339); s != tc.want {
				t.Errorf("got %s, want %s", s, tc.want)
			}
			if s := got.Format(time.DateTime); s != tc.local {
				t.Errorf("wall clock became %s", s)
			}
		})
	}

	// A name in UTC is never in doubt.
	la, _ := time.LoadLocation("America/Los_Angeles")
	at := time.Date(2026, 11, 1, 8, 30, 0, 0, time.UTC)
	if got := (profile.Media{Local: at, UTC: true}).In(la, at.Add(time.Hour)); !got.Equal(at) {
		t.Errorf("UTC name moved to %v", got.UTC())
	}
}
