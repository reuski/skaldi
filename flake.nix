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
    in
    {
      packages = forAllSystems (pkgs: rec {
        skaldi = pkgs.callPackage ./nix/package.nix { inherit version; };
        default = skaldi;
      });

      overlays.default = final: _prev: {
        skaldi = final.callPackage ./nix/package.nix { inherit version; };
      };

      nixosModules.default = import ./nix/module.nix self;
      nixosModules.skaldi = self.nixosModules.default;

      devShells = forAllSystems (pkgs: {
        default = pkgs.mkShell {
          packages =
            with pkgs;
            [
              deno
              ffmpeg
              go_latest
              gopls
              just
              nixd
              nixfmt
              yt-dlp
            ]
            ++ lib.optionals stdenv.hostPlatform.isLinux [
              avahi
              mpv
            ];
        };
      });

      checks = forSystems linuxSystems (pkgs: {
        module = pkgs.testers.runNixOSTest (import ./nix/test.nix self);
      });

      formatter = forAllSystems (pkgs: pkgs.nixfmt);
    };
}
