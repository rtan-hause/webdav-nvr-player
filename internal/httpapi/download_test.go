package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rtan-hause/webdav-nvr-player/internal/signedurl"
	"github.com/rtan-hause/webdav-nvr-player/internal/store"
	"github.com/rtan-hause/webdav-nvr-player/internal/thumbs"
)

func TestSection(t *testing.T) {
	c := store.Clip{StartMS: t0, EndMS: t0 + 20_000}
	s := time.Second
	for _, tc := range []struct {
		query      string
		start, end time.Duration
		whole      bool
		bad        bool
	}{
		{query: "", start: 0, end: 20 * s, whole: true},
		{query: "start=5&end=15", start: 5 * s, end: 15 * s},
		{query: "start=2.5", start: 2500 * time.Millisecond, end: 20 * s},
		{query: "end=4", start: 0, end: 4 * s},
		{query: "start=0&end=20", start: 0, end: 20 * s, whole: true},
		{query: "start=0&end=99", start: 0, end: 20 * s, whole: true}, // end clamped to the clip
		{query: "start=12&end=10", bad: true},
		{query: "start=20", bad: true},
		{query: "start=-1", bad: true},
		{query: "start=abc", bad: true},
		{query: "end=NaN", bad: true},
		{query: "end=Inf", bad: true},
	} {
		q, _ := url.ParseQuery(tc.query)
		got, err := section(q, c)
		if tc.bad {
			if err == nil {
				t.Errorf("%q: want an error, got %+v", tc.query, got)
			}
			continue
		}
		if err != nil || got != (clipSection{tc.start, tc.end, tc.whole}) {
			t.Errorf("%q = %+v, %v; want %v-%v whole=%v", tc.query, got, err, tc.start, tc.end, tc.whole)
		}
	}

	unprobed := store.Clip{StartMS: t0}
	if _, err := section(url.Values{"start": {"1"}}, unprobed); err == nil {
		t.Error("a clip of unknown length can't be cut")
	}
	if got, err := section(url.Values{}, unprobed); err != nil || !got.whole {
		t.Errorf("but it can be downloaded whole: %+v, %v", got, err)
	}
}

func TestDownloadWholeClip(t *testing.T) {
	f := newFixture(t)
	rec := do(f.h, "GET", "/api/clips/"+itoa(f.clip.ID)+"/download", nil, "")
	if rec.Code != 200 || rec.Body.String() != "0123456789" || rec.Header().Get("Content-Type") != "video/mp4" {
		t.Fatalf("download: %d %q %v", rec.Code, rec.Body.String(), rec.Header())
	}
	if got, want := rec.Header().Get("Content-Disposition"), `attachment; filename="Living Room_2026-11-06_21-58-52.mp4"`; got != want {
		t.Fatalf("Content-Disposition = %q, want %q", got, want)
	}
	if rec := do(f.h, "GET", "/api/clips/"+itoa(f.clip.ID)+"/download?start=9&end=3", nil, ""); rec.Code != 400 {
		t.Fatalf("bad section: %d", rec.Code)
	}
	// The fixture has no RawURL, so it can't run ffmpeg.
	if rec := do(f.h, "GET", "/api/clips/"+itoa(f.clip.ID)+"/download?start=2&end=8", nil, ""); rec.Code != 501 {
		t.Fatalf("cut without ffmpeg: %d %s", rec.Code, rec.Body.String())
	}
}

// TestDownloadCutsSection runs the real thing: ffmpeg reads the recording
// through the loopback raw endpoint and the response is just the section.
func TestDownloadCutsSection(t *testing.T) {
	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skip(bin + " not installed")
		}
	}
	src := filepath.Join(t.TempDir(), "frag.mp4")
	// 20 s with a keyframe every 4 s, fragmented like a Reolink upload.
	if b, err := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error",
		"-f", "lavfi", "-i", "testsrc=size=320x180:rate=25:duration=20", "-f", "lavfi", "-i", "sine=duration=20",
		"-pix_fmt", "yuv420p", "-g", "100", "-c:v", "libx264", "-c:a", "aac",
		"-movflags", "+frag_keyframe+empty_moov+default_base_moof", "-y", src).CombinedOutput(); err != nil {
		t.Skipf("ffmpeg: %v\n%s", err, b)
	}
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	dir := t.TempDir()
	st, err := store.Open(ctx, "", dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	cam, _ := st.EnsureCamera(ctx, "Front Door", "00")
	path := "2026/11/06/Front Door_00_20261106215852.mp4"
	st.AddClips(ctx, []store.NewFile{{CameraID: cam, Path: path, TimeMS: t0, Size: int64(len(data))}})
	q, _ := st.ClipsToProbe(ctx, t0, 10)
	st.SetClipProbed(ctx, q[0].ID, t0+20_000, "avc1", 320, 180)

	signer := signedurl.New()
	var srv *httptest.Server
	srv = httptest.NewServer(New(Options{UI: testUI(), Index: &Index{
		Store: st, Ingest: &fakeIngest{}, Thumbs: &thumbs.Maker{Dir: dir}, Signer: signer, Location: la,
		Source: fakeStream{files: map[string][]byte{path: data}},
		RawURL: func(p string) string { return srv.URL + "/internal/raw/" + signer.Sign(p, time.Now().Add(time.Minute)) },
	}}))
	t.Cleanup(srv.Close)

	resp, err := http.Get(srv.URL + "/api/clips/" + itoa(q[0].ID) + "/download?start=5&end=15")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "video/mp4" {
		t.Fatalf("cut: %s %v", resp.Status, resp.Header)
	}
	if got, want := resp.Header.Get("Content-Disposition"), `attachment; filename="Front Door_2026-11-06_21-58-57.mp4"`; got != want {
		t.Fatalf("Content-Disposition = %q, want %q (named for the section's start)", got, want)
	}
	out := filepath.Join(t.TempDir(), "cut.mp4")
	f, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.ReadFrom(resp.Body); err != nil {
		t.Fatal(err)
	}
	f.Close()

	probe, err := exec.Command("ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "default=nw=1:nk=1", out).Output()
	if err != nil {
		t.Fatalf("ffprobe: %v", err)
	}
	d, err := strconv.ParseFloat(strings.TrimSpace(string(probe)), 64)
	if err != nil || d < 9.8 || d > 10.5 {
		t.Fatalf("cut is %q s long, want about 10", probe)
	}
	if size := len(data); resp.ContentLength <= 0 || resp.ContentLength >= int64(size) {
		t.Fatalf("Content-Length %d, want a known size smaller than the %d-byte clip", resp.ContentLength, size)
	}
}
