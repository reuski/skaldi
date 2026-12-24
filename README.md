# Skaldi

Skaldi is a self-hosted jukebox for your local network. Everyone shares one queue in the browser. Music plays through mpv on the computer connected to your speakers.

Search YouTube, YouTube Music or an OpenSubsonic library, paste a YouTube link, or upload a file. The web UI is built into a single Go binary.

## Quick start

1. Install `mpv` and `ffmpeg`. On Linux, install Avahi for `skaldi.local` discovery.
2. Save the [release binary](https://github.com/reuski/skaldi/releases/latest) as `skaldi` and run `chmod +x skaldi`, or build with Go 1.27.1+: `go build -o skaldi ./cmd/skaldi`.
3. Run `./skaldi` and open the LAN address printed at startup, or visit [localhost:8080](http://localhost:8080) on the host.

**Use a trusted network.** Skaldi listens on all interfaces without authentication. Do not expose it directly to the internet.

The first run and upgrades from Bun need internet access to install nightly yt-dlp and stable Deno. For macOS 11 on Intel, choose `skaldi-darwin-amd64-macos11`, which pins Deno to 2.8.3.

The Nix package includes the runtime tools: `nix run github:reuski/skaldi`. On NixOS, import `skaldi.nixosModules.default` and set `services.skaldi.enable = true`.

## Configuration

Use `$XDG_CONFIG_HOME/skaldi/config.json` (default `~/.config/skaldi/config.json`) or set `SKALDI_CONFIG` to another path. Environment variables override the file.

- `SKALDI_PORT` or `server.port` sets the HTTP port (default `8080`).
- `SKALDI_PROVISION=0` or `"provision": false` skips downloads. Provide `yt-dlp` with `yt-dlp-ejs` and Deno 2.3.0+ on `PATH`.

To search a library such as Navidrome, add this to `config.json`. Store the password in a file readable only by the Skaldi user.

```json
{
  "opensubsonic": {
    "enabled": true,
    "library_id": "personal",
    "base_url": "https://navidrome.example.com",
    "username": "alice",
    "token_file": "/run/secrets/navidrome-password"
  }
}
```

[AGPL-3.0](LICENSE)
