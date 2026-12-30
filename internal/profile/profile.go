// Package profile describes how a camera vendor names and lays out its uploads.
//
// Each vendor is a Go package that implements Profile and calls Register from
// init. cmd/nvr imports every vendor package for its side effect.
package profile

import (
	"fmt"
	"sort"
	"sync"
	"time"
)

// Kind says what a file is.
type Kind int

const (
	Ignore   Kind = iota // not a recording (upload tests, sidecars, unknown files)
	Clip                 // a video recording
	Snapshot             // a still image the camera uploads alongside clips
)

func (k Kind) String() string {
	switch k {
	case Clip:
		return "clip"
	case Snapshot:
		return "snapshot"
	default:
		return "ignore"
	}
}

// Media is what a profile learns from a file's path alone.
type Media struct {
	Kind    Kind
	Camera  string // display name, e.g. "Front of House"
	Channel string // vendor channel id, "" if the vendor has none
	// Local is the camera's wall-clock time encoded in the name. Only the
	// date and clock fields are meaningful; the caller applies the camera's
	// time zone with In.
	Local time.Time
	// UTC says the name's clock is UTC, not the camera's local time, so In
	// ignores the camera time zone.
	UTC bool
}

// In converts the wall-clock time to an instant in loc.
//
// When clocks go back, an hour of wall-clock times happens twice. uploaded
// (when the file was last modified on the server; zero if unknown) picks which
// one: a file can't be uploaded before it was recorded, so the second is meant
// when the upload came after it. An upload long after both says nothing (the
// file may have been copied since), and then the first is used.
func (m Media) In(loc *time.Location, uploaded time.Time) time.Time {
	l := m.Local
	zone := loc
	if m.UTC {
		zone = time.UTC
	}
	t := time.Date(l.Year(), l.Month(), l.Day(), l.Hour(), l.Minute(), l.Second(), l.Nanosecond(), zone).In(loc)
	if m.UTC {
		return t
	}
	first, second, twice := repeated(t)
	if !twice {
		return t
	}
	if !uploaded.Before(second.Add(-clockSkew)) && uploaded.Before(second.Add(uploadWithin)) {
		return second
	}
	return first
}

const (
	clockSkew    = time.Minute // how far the server's clock may be behind the camera's
	uploadWithin = time.Hour   // later than this after the recording, the upload time isn't evidence
)

// repeated returns both instants that share t's wall-clock time in its zone,
// when there are two (clocks went back around then).
func repeated(t time.Time) (first, second time.Time, twice bool) {
	// The zone offsets well before and after t; they differ around a change.
	_, before := t.Add(-12 * time.Hour).Zone()
	_, after := t.Add(12 * time.Hour).Zone()
	if before <= after {
		return t, t, false // no change, or clocks went forward
	}
	_, now := t.Zone()
	first = t.Add(time.Duration(now-before) * time.Second)
	second = t.Add(time.Duration(now-after) * time.Second)
	_, o1 := first.Zone()
	_, o2 := second.Zone()
	return first, second, o1 == before && o2 == after
}

// Pairing says which uploaded snapshot belongs to which clip.
type Pairing struct {
	// A snapshot pairs with a clip of the same camera when it was taken between
	// Before ahead of the clip's start and the clip's end. The closest to the
	// start wins, and each snapshot pairs with at most one clip.
	Before time.Duration
	// Wait is how long a clip waits for its snapshot to arrive before a frame
	// is extracted from the video instead.
	Wait time.Duration
}

// Profile is one camera vendor's naming and layout conventions.
type Profile interface {
	ID() string   // stable id used in config, e.g. "reolink"
	Name() string // human name, e.g. "Reolink (FTP upload)"
	// Classify inspects a path relative to the recordings root ("/"-separated).
	Classify(relPath string) Media
	// DateDirs lists the folders (relative to the root) that hold files for a
	// camera-local calendar day, so routine rescans only list what they need.
	DateDirs(year int, month time.Month, day int) []string
	Pairing() Pairing
}

var (
	mu       sync.RWMutex
	registry = map[string]Profile{}
)

// Register adds a profile. It panics on a duplicate id, which is a programming error.
func Register(p Profile) {
	mu.Lock()
	defer mu.Unlock()
	if _, dup := registry[p.ID()]; dup {
		panic("profile: duplicate id " + p.ID())
	}
	registry[p.ID()] = p
}

// Lookup returns the profile with the given id.
func Lookup(id string) (Profile, error) {
	mu.RLock()
	defer mu.RUnlock()
	if p, ok := registry[id]; ok {
		return p, nil
	}
	return nil, fmt.Errorf("unknown camera profile %q (supported: %v)", id, idsLocked())
}

// IDs lists registered profile ids in order.
func IDs() []string {
	mu.RLock()
	defer mu.RUnlock()
	return idsLocked()
}

func idsLocked() []string {
	ids := make([]string, 0, len(registry))
	for id := range registry {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}
