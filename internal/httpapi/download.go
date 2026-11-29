package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"mime"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/rtan-hause/webdav-nvr-player/internal/clipcut"
	"github.com/rtan-hause/webdav-nvr-player/internal/httpx"
	"github.com/rtan-hause/webdav-nvr-player/internal/store"
)

// Downloads: GET /api/clips/{id}/download saves a clip as a file named after
// the camera and the local time it starts. With start and/or end (seconds
// into the clip) only that section is saved, cut by ffmpeg into a temporary
// file; without them it's the whole clip, exactly as the player streams it.

const cutTimeout = 2 * time.Minute

func (a *api) download(w http.ResponseWriter, r *http.Request) {
	c, ok := a.loadClip(w, r)
	if !ok {
		return
	}
	sec, err := section(r.URL.Query(), c)
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": a.downloadName(r.Context(), c, sec.start)})
	if sec.whole {
		a.serveClip(w, r, c, disposition)
		return
	}
	if a.RawURL == nil {
		httpx.Error(w, http.StatusNotImplemented, "this server can't cut clips; download the whole clip instead")
		return
	}

	tmp, err := os.CreateTemp("", "nvr-cut-*.mp4")
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	tmp.Close()
	defer os.Remove(tmp.Name())

	ctx, cancel := context.WithTimeout(r.Context(), cutTimeout)
	defer cancel()
	started := time.Now()
	err = clipcut.Cut(ctx, a.FFmpeg, a.RawURL(c.Path), tmp.Name(), sec.start, sec.end-sec.start)
	switch {
	case err != nil && r.Context().Err() != nil:
		return // client went away
	case errors.Is(err, exec.ErrNotFound):
		httpx.Error(w, http.StatusNotImplemented, "ffmpeg isn't installed on the server, so only whole clips can be downloaded")
		return
	case err != nil:
		slog.Warn("cutting clip failed", "path", c.Path, "start", sec.start, "end", sec.end, "err", err)
		httpx.Error(w, http.StatusBadGateway, "couldn't cut this clip")
		return
	}
	slog.Debug("cut clip", "path", c.Path, "start", sec.start, "end", sec.end, "took", time.Since(started))

	f, err := os.Open(tmp.Name())
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "video/mp4")
	w.Header().Set("Content-Disposition", disposition)
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, "", time.Now(), f)
}

// clipSection is the part of a clip to download, as offsets from its start.
type clipSection struct {
	start, end time.Duration
	whole      bool // the entire clip: serve it as is, no cutting
}

// section reads start and end (seconds into clip c, both optional) from q.
// The end is clamped to the clip's length; a section covering the whole clip
// is reported as whole.
func section(q url.Values, c store.Clip) (clipSection, error) {
	length := time.Duration(c.EndMS-c.StartMS) * time.Millisecond
	if q.Get("start") == "" && q.Get("end") == "" {
		return clipSection{0, length, true}, nil
	}
	if c.EndMS <= c.StartMS {
		return clipSection{}, errors.New("this clip's length isn't known yet, so only the whole clip can be downloaded")
	}
	param := func(name string, def time.Duration) (time.Duration, error) {
		v := q.Get(name)
		if v == "" {
			return def, nil
		}
		f, err := strconv.ParseFloat(v, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f < 0 {
			return 0, errors.New(name + " must be a number of seconds into the clip")
		}
		return time.Duration(f * float64(time.Second)).Round(time.Millisecond), nil
	}
	start, err := param("start", 0)
	if err != nil {
		return clipSection{}, err
	}
	end, err := param("end", length)
	if err != nil {
		return clipSection{}, err
	}
	end = min(end, length)
	if end-start < 100*time.Millisecond {
		return clipSection{}, errors.New("end must be after start, within the clip")
	}
	return clipSection{start, end, start == 0 && end == length}, nil
}

// downloadName is "<camera>_<YYYY-MM-DD_HH-MM-SS>.mp4", the camera-local time
// the downloaded section starts.
func (a *api) downloadName(ctx context.Context, c store.Clip, offset time.Duration) string {
	cam := ""
	if cams, err := a.Store.Cameras(ctx); err == nil {
		for _, x := range cams {
			if x.ID == c.CameraID {
				cam = x.Name
			}
		}
	}
	cam = strings.Trim(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '_'
		}
		return r
	}, cam), " .")
	if cam == "" {
		cam = "clip"
	}
	t := time.UnixMilli(c.StartMS).Add(offset).In(a.Location)
	return cam + "_" + t.Format("2006-01-02_15-04-05") + ".mp4"
}
