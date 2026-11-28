package profile

import (
	"fmt"
	"path"
	"strings"
	"time"
)

// Parse turns a CAMERA_PROFILE value into a Profile.
//
// A single id ("reolink") returns that profile. A comma-separated list gives
// each top-level folder its own profile: "reolink,unifi=unifi" reads files
// under unifi/ with the unifi profile and everything else with reolink. An
// entry without "=folder" covers the root, and at most one may. Ids are
// case-insensitive; folder names are not.
func Parse(spec string) (Profile, error) {
	entries := strings.Split(spec, ",")
	if len(entries) == 1 && !strings.Contains(spec, "=") {
		return Lookup(strings.ToLower(strings.TrimSpace(spec)))
	}
	m := &Mux{}
	var ids []string
	for _, e := range entries {
		id, dir, hasDir := strings.Cut(e, "=")
		id = strings.ToLower(strings.TrimSpace(id))
		p, err := Lookup(id)
		if err != nil {
			return nil, err
		}
		dir = strings.Trim(strings.TrimSpace(dir), "/")
		if hasDir {
			// Clean so "./unifi" or "unifi//" match the canonical paths WebDAV
			// lists, and so duplicates are caught however they're spelled.
			raw := dir
			dir = path.Clean(dir)
			if dir == "." || dir == ".." || strings.HasPrefix(dir, "../") {
				return nil, fmt.Errorf("camera profile %q: folder %q must be a path inside the WebDAV root", id, raw)
			}
			dir += "/"
			ids = append(ids, id+"="+strings.TrimSuffix(dir, "/"))
		} else {
			ids = append(ids, id)
		}
		for _, r := range m.routes {
			if r.dir == dir {
				if dir == "" {
					return nil, fmt.Errorf("camera profiles %q and %q both cover the root; give one a folder (id=folder)", r.p.ID(), id)
				}
				return nil, fmt.Errorf("camera profiles %q and %q both use folder %q", r.p.ID(), id, dir)
			}
		}
		m.routes = append(m.routes, route{dir: dir, p: p})
	}
	m.id = strings.Join(ids, ",")
	return m, nil
}

// Mux routes each top-level folder to its own profile. Build it with Parse.
type Mux struct {
	id     string
	routes []route // in CAMERA_PROFILE order; the first supplies Pairing
}

type route struct {
	dir string // "" for the root, else "folder/"
	p   Profile
}

func (m *Mux) ID() string { return m.id }

func (m *Mux) Name() string {
	names := make([]string, len(m.routes))
	for i, r := range m.routes {
		names[i] = r.p.Name()
		if r.dir != "" {
			names[i] += " in " + r.dir
		}
	}
	return strings.Join(names, ", ")
}

// Classify hands the path, minus its folder, to the profile whose folder is
// the longest match. Paths outside every folder are ignored unless a profile
// covers the root.
func (m *Mux) Classify(relPath string) Media {
	rel := strings.TrimPrefix(relPath, "/")
	var best *route
	for i, r := range m.routes {
		if strings.HasPrefix(rel, r.dir) && (best == nil || len(r.dir) > len(best.dir)) {
			best = &m.routes[i]
		}
	}
	if best == nil {
		return Media{}
	}
	return best.p.Classify(strings.TrimPrefix(rel, best.dir))
}

func (m *Mux) DateDirs(year int, month time.Month, day int) []string {
	var dirs []string
	for _, r := range m.routes {
		for _, d := range r.p.DateDirs(year, month, day) {
			dirs = append(dirs, r.dir+d)
		}
	}
	return dirs
}

// Pairing is the first profile's: pairing runs per deployment, not per folder.
func (m *Mux) Pairing() Pairing { return m.routes[0].p.Pairing() }
