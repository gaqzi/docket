{
  description = "docket development shell";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";
  inputs.bjornstack.url = "github:gaqzi/bjornstack";

  outputs = { self, nixpkgs, bjornstack }:
    let
      systems = [ "x86_64-linux" "aarch64-darwin" ];
      forEachSystem = nixpkgs.lib.genAttrs systems;
    in
    {
      devShells = forEachSystem (system:
        let
          pkgs = nixpkgs.legacyPackages.${system};
          # Update on purpose: the newest stable minor nixpkgs has.
          python = pkgs.python315;
          go = pkgs.go_1_27;
          nodejs = pkgs.nodejs_26;
          # The guards need exactly v2.16.0. flake.lock holds a nixpkgs that has
          # it; a lock update that changes it stops the shell from building.
          golangci-lint =
            assert nixpkgs.lib.assertMsg (pkgs.golangci-lint.version == "2.16.0")
              "golangci-lint is ${pkgs.golangci-lint.version}, the guards need 2.16.0: pin it in flake.nix";
            pkgs.golangci-lint;
          # The libraries the Chromium that Playwright downloads (npx
          # playwright install) links against. NixOS has none of them in
          # a system path; nix-ld, enabled on the host, loads them from
          # NIX_LD_LIBRARY_PATH. List the missing ones after a Playwright
          # bump with: ldd ~/.cache/ms-playwright/chromium_headless_shell-*/*/chrome-headless-shell | grep 'not found'
          # and the same for the full Chromium, ~/.cache/ms-playwright/chromium-*/*/chrome,
          # which the specs that need web push launch.
          chromiumLibraries = with pkgs; [
            glib nspr nss atk at-spi2-atk at-spi2-core dbus expat alsa-lib
            systemd libgbm libxkbcommon libx11 libxcb libxcomposite
            libxdamage libxext libxfixes libxrandr cups cairo pango
          ];
        in
        {
          # Every tool the scripts and tests call, named even when stdenv
          # already provides it, plus the GNU tools and util-linux it shares
          # with bjornstack's dev shell, so scripts and tests behave the same
          # on Linux and the Mac. The Elm tools and Playwright with its
          # Chromium come from npm (package-lock.json). Not here, installed
          # system-wide: git, bd, dolt, claude and rex (see README,
          # Development setup).
          default = pkgs.mkShell {
            packages = [
              go
              nodejs
              python
              golangci-lint
              # What Go code means: agents rename and find uses with it.
              pkgs.gopls
              pkgs.bash
              pkgs.coreutils
              pkgs.gnused
              pkgs.gawk
              pkgs.gnugrep
              pkgs.findutils
              pkgs.diffutils
              pkgs.gnutar
              pkgs.util-linux
              bjornstack.packages.${system}.default
            ];
            # script/bootstrap re-runs itself through nix develop until it sees
            # this; without it, bootstrap never stops.
            FLAKE_DEV_SHELL = "docket";
            # Prepended, so the host's own nix-ld libraries stay usable.
            shellHook = pkgs.lib.optionalString pkgs.stdenv.hostPlatform.isLinux ''
              export NIX_LD_LIBRARY_PATH=${pkgs.lib.makeLibraryPath chromiumLibraries}''${NIX_LD_LIBRARY_PATH:+:$NIX_LD_LIBRARY_PATH}
            '';
          };
        });
    };
}
