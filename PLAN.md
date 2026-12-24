# Node.js migration

Standalone builds verify and install only `bin/node` from the latest official Node.js archive. The `skaldi-darwin-{amd64,arm64}-macos11` builds use Go 1.24 and the latest compatible Node 22.x patch. Retain the `-macos11` updater suffix. Review Node 22 support before its scheduled end of life on 2027-04-30.

## Release checks

- Run `just all` and `just release-build`. Test fresh, warm and offline starts. Standalone upgrades need one online start. Verify both macOS 11 builds on Big Sur. Only upstream outages allow reuse of verified installations; checksum, archive or probe failures must stop startup.
- Run `nix flake check --no-write-lock-file` on Linux. Check `nix path-info -r .#default` for `nodejs-slim` and no Deno runtime. The package embeds the store paths for yt-dlp and `nodejs-slim_latest` at build time. Confirm startup needs no downloads. mpv uses the generated shim, not a second yt-dlp package.
- Check actual challenge execution with authorized test content. An offline metadata simulation only proves runtime detection and EJS availability.

## ukko rollout

The host imports Skaldi's module and supplies its own nixpkgs. No host PATH, audio, firewall or credential changes are needed. From `~/projects/personal/nix`, validate the checkout without updating the lock:

```sh
local_skaldi="git+file://$HOME/projects/personal/skaldi"
nix flake check --no-build --all-systems --no-write-lock-file --override-input skaldi "$local_skaldi"
nix build --no-link -L --no-write-lock-file --override-input skaldi "$local_skaldi" '.#checks.x86_64-linux.nixos-ukko'
```

After publication and approval, update only the downstream Skaldi input, review the lock diff and repeat checks without overrides. Verify the service, LAN UI on port 8083, library search and audio after deployment. Roll back via the previous NixOS generation if needed.
