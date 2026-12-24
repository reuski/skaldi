# Skaldi

- Keep Go stdlib-only and the UI in `web/index.html` (embedded, no build step).
- Mirror mpv’s playlist over IPC. Never predict queue changes. Serialize mutations through channels and protect shared reads.
- Stream useful results first. Send an SSE snapshot on connect, then deltas.
- Both mpv and the resolver must use the generated `bin/yt-dlp` shim with absolute tool paths. Nix supplies store paths at build time; never download tools in packaged builds.
- Verify managed tools before replacement. Reuse working installs during outages, but fail startup on integrity or probe errors. At runtime, reconnect with backoff.
- Preserve macOS 11 on Intel and Apple Silicon. Keep `go.legacy.mod`, the rolling Node 22.x channel and the `-macos11` self-update suffix in sync with release builds.
- Bound long-running work with contexts. Handle errors or explicitly ignore them.
- Run `just all` for Go changes, `just release-build` for compatibility changes, and `nix flake check --no-write-lock-file` for Nix changes.
