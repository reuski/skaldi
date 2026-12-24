# SPDX-License-Identifier: AGPL-3.0-or-later
{
  description = "Skaldi: self-hosted network jukebox (single Go binary, embedded web UI)";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

  outputs =
    { self, nixpkgs }:
    let
      lib = nixpkgs.lib;
      allSystems = [
        "x86_64-linux"
        "aarch64-linux"
        "aarch64-darwin"
      ];
      linuxSystems = [
        "x86_64-linux"
        "aarch64-linux"
      ];
      forSystems = systems: f: lib.genAttrs systems (system: f nixpkgs.legacyPackages.${system});
      forAllSystems = forSystems allSystems;
      version = self.shortRev or self.dirtyShortRev or "dev";
      runtimeFor = pkgs: rec {
        node = pkgs.nodejs-slim_latest;
        ytdlp = pkgs.yt-dlp.override { jsRuntime = node; };
        player = pkgs.mpv.override { youtubeSupport = false; };
      };
      packageFor = pkgs: pkgs.callPackage ./nix/package.nix (runtimeFor pkgs // { inherit version; });
    in
    {
      packages = forAllSystems (pkgs: rec {
        skaldi = packageFor pkgs;
        default = skaldi;
      });

      overlays.default = final: _prev: {
        skaldi = packageFor final;
      };

      nixosModules.default = import ./nix/module.nix self;
      nixosModules.skaldi = self.nixosModules.default;

      devShells = forAllSystems (pkgs: {
        default = pkgs.mkShell {
          packages =
            let
              runtime = runtimeFor pkgs;
            in
            with pkgs;
            [
              runtime.node
              ffmpeg
              go_latest
              gopls
              just
              nixd
              nixfmt
              runtime.ytdlp
            ]
            ++ lib.optionals stdenv.hostPlatform.isLinux [
              avahi
              runtime.player
            ];
        };
      });

      checks = forSystems linuxSystems (pkgs: {
        module = pkgs.testers.runNixOSTest (import ./nix/test.nix self);
      });

      formatter = forAllSystems (pkgs: pkgs.nixfmt);
    };
}
