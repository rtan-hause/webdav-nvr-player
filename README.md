# webdav-nvr-player

A web player for security-camera recordings stored on a WebDAV server. Cameras upload clips over FTP/SFTP (for example to [SFTPGo](https://github.com/drakkan/sftpgo)), and this app indexes them and plays them back on a scrubbable multi-camera timeline. The WebDAV account it uses only needs read access.

This is currently my answer for a reolink camera setup. As they can only upload via ftp (or setting up something heavy like frigate). So going with sftpgo and webdav was one of the more simpler ways of viewing the footage.

Also this app is entirely vibecoded, use at your own risk.

**Status:** early development, in daily use with Reolink cameras.

- Continuous day timeline with one lane per camera, zoom, drag-to-pan, and a playhead that scrubs across clips
- HEVC and H.264 passthrough (no transcoding); fragmented MP4 uploads are served as regular MP4 on the fly so browsers can seek
- Thumbnails from the camera's own snapshots, with an ffmpeg fallback
- Download a clip, or just part of it (start and end typed or marked at the playhead); ffmpeg cuts the section without re-encoding
- New clips indexed as soon as the upload finishes (webhook), with periodic rescans as a safety net
- SQLite by default, Postgres optional
- Theater mode and a phone layout
- Sign-in with a local admin password or OpenID Connect
- Camera support through per-vendor profiles: Reolink FTP uploads, and UniFi Protect event clips saved by [unifi-protect-backup](https://github.com/ep1cman/unifi-protect-backup) (see [internal/profile/unifi](internal/profile/unifi) for the file name format it needs). Several vendors can share one WebDAV root, one top-level folder each (`CAMERA_PROFILE=reolink,unifi=unifi`).

## Quick start (Docker Compose)

```sh
cp .env.example .env    # fill in WEBDAV_URL, WEBDAV_USERNAME, WEBDAV_PASSWORD
docker compose up -d
docker compose logs nvr # the first start prints the admin password
```

Then open http://localhost:8080. [.env.example](.env.example) documents every setting.

To index uploads the moment they finish instead of waiting for the next rescan, set `INGEST_SECRET` and point your upload server's webhook at the player: see [Upload Webhook (SFTPGo)](openwiki/integrations/upload-webhook.md).

### Kubernetes

A Helm chart is in [charts/webdav-nvr-player](charts/webdav-nvr-player), published to `oci://ghcr.io/rtan-hause/charts/webdav-nvr-player`. It's versioned and released separately from the app.

## Signing in

`AUTH` in `.env` picks how people sign in:

- `password` (default): one user, `admin`. On first start the server makes a random password and prints it in its log (`make run` shows it in the terminal). Change it under Settings. If it's lost, `make reset-password` (or `nvr reset-password` inside the container) prints a new one.
- `oidc`: sign in through an OpenID Connect provider such as Zitadel, Authentik or Keycloak. Set `PUBLIC_URL`, `OIDC_ISSUER`, `OIDC_CLIENT_ID` and `OIDC_CLIENT_SECRET`, and register `PUBLIC_URL/auth/oidc/callback` as the redirect URL.
- `none`: no sign-in, for running behind a proxy that already signs people in.

Everyone who signs in can do everything. How long an unused device stays signed in (30 days by default) is set under Settings.

`PUBLIC_URL` is the address people open, like `https://nvr.example.com`. It's required for `oidc`, and also needed for the app lock (unlocking with a fingerprint or face through a passkey). Passkeys only work on an `https://` address with a host name, or `http://localhost` while developing, so the lock is off without it.

### App lock

On a phone, add the player to the home screen (Chrome: "Install app"; Safari: Share → Add to Home Screen) and it opens full screen like an app. With sign-in on and `PUBLIC_URL` set to an `https://` address, Settings → App lock can add a passkey, after which the app asks for a fingerprint or face whenever it's opened after time away, like a banking app:

- The lock is per account: once someone adds a passkey, every device they're signed in on locks after time away. Another device unlocks with its own passkey, the phone's (via the browser's QR code prompt), or by signing in again. The lock time is set per device (5 minutes by default); a device set to "Only when signing in" doesn't lock after time away. "Lock now" locks that device at once, not the others.
- While locked, the server refuses everything but unlocking and signing out, video included.
- "Sign in again" on the Unlock screen signs that device out. With `oidc`, the provider has to ask for its password or passkey again, even if it's already signed in.
- Lost phone: on another device, sign in again, use "Sign out other devices", then remove that phone's passkey under Settings → App lock. In that order: removing an account's last passkey turns the lock off, so the phone has to be signed out first.
- The phone's app switcher may still show the last frame on screen. A web app can't block that.

## Development

Requires Go 1.27+, Node 26+, and ffmpeg.

Settings come from `.env`. The first `make run` creates it from [.env.example](.env.example) and stops so you can fill in your WebDAV URL, username and password.

```sh
make run        # build the UI and server, start on :8080 with .env
make test       # Go tests + frontend typecheck
make lint       # go vet, gofmt, eslint
make docker     # build the container image
make e2e        # build the image and run the Playwright tests against it (needs Docker)
```

The end-to-end tests ([e2e/](e2e)) start the image next to a WebDAV server of generated Reolink-style clips, then check indexing, thumbnails, streaming and the UI in Chromium. CI runs them on every PR, and Renovate automerges a dependency PR only after it's rebased on `main` and every check, including `ci-ok`, is green.

For frontend work, run `make dev` (Go server) and `npm run dev` in `web/` (Vite with hot reload; it proxies `/api` to :8080).

### Adding a camera vendor

Each vendor is a Go package under [internal/profile](internal/profile) that implements `profile.Profile` ([internal/profile/profile.go](internal/profile/profile.go)):

- `ID` / `Name`: the value people put in `CAMERA_PROFILE`, and a display name.
- `Classify`: turn a path relative to `WEBDAV_ROOT` into a clip, a snapshot or an ignored file, with the camera name, channel and the local time from the file name.
- `DateDirs`: the folders that hold one calendar day, so routine rescans only list those.
- `Pairing`: how far before a clip's start its snapshot may be stamped, and how long to wait for it before grabbing a frame with ffmpeg.

Register it from the package's `init` with `profile.Register`, add a blank import to [cmd/nvr/main.go](cmd/nvr/main.go), and add table tests built from real file names. [internal/profile/reolink](internal/profile/reolink) is the reference.

## Documentation

- [openwiki/](openwiki/): the generated code wiki, covering architecture, ingest, streaming, the player and operations. Start at its [Quickstart](openwiki/quickstart.md).
- [Upload Webhook (SFTPGo)](openwiki/integrations/upload-webhook.md): wiring SFTPGo's upload webhook to the player.

The wiki is written and kept current by [OpenWiki](https://github.com/langchain-ai/openwiki), with every fact backed by source evidence under `openwiki/.claims/`. Don't hand-edit generated pages; change the code and let OpenWiki regenerate:

- **Via your coding agent:** ask it to *"Update this repository's OpenWiki for changes since its last successful run."*
- **Via CLI:** `openwiki code --update`

## License

[MIT](LICENSE)
