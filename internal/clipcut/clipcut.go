// Package clipcut cuts a section out of a recording with ffmpeg for download.
//
// The streams are copied, not re-encoded, so a cut costs no more CPU than
// copying the bytes. A copy can only start on a keyframe, so ffmpeg starts at
// the keyframe before the requested start and writes an edit list that hides
// the frames in between: players that honour edit lists (browsers, QuickTime,
// VLC, phones) start exactly at the requested time.
package clipcut

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Cut writes [start, start+length) of the video at srcURL to dst as an MP4
// with its index at the front. The URL should carry no credentials (it shows
// up in the process list). bin is the ffmpeg binary; empty means "ffmpeg".
func Cut(ctx context.Context, bin, srcURL, dst string, start, length time.Duration) error {
	if bin == "" {
		bin = "ffmpeg"
	}
	if start < 0 || length <= 0 {
		return fmt.Errorf("bad section: start %v, length %v", start, length)
	}
	cmd := exec.CommandContext(ctx, bin,
		"-nostdin", "-hide_banner", "-loglevel", "error",
		"-ss", secs(start),
		"-i", srcURL,
		"-t", secs(length),
		// The first video track and any audio; no data or subtitle tracks, which MP4 players trip on.
		"-map", "0:v:0", "-map", "0:a?", "-dn", "-sn",
		"-c", "copy",
		"-movflags", "+faststart",
		"-f", "mp4", "-y", dst)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return fmt.Errorf("ffmpeg isn't installed (needed to download part of a clip): %w", err)
		}
		return fmt.Errorf("ffmpeg: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

func secs(d time.Duration) string { return strconv.FormatFloat(d.Seconds(), 'f', 3, 64) }
