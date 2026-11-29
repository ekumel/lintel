{
  description = "lintel — an MD3-expressive Wayland desktop shell for niri, built with MyGo";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

  outputs = { self, nixpkgs }:
    let
      systems = [ "x86_64-linux" "aarch64-linux" ];
      forAllSystems = f: nixpkgs.lib.genAttrs systems (system: f nixpkgs.legacyPackages.${system});
      runtimeLibraries = pkgs: with pkgs; [
        gtk3 glib gdk-pixbuf pango cairo atk harfbuzz graphene
        libepoxy mesa libGL wayland libxkbcommon fontconfig
        gtk-layer-shell
      ];
      # The optional media tools. ffmpeg plays the video wallpapers and is
      # only in the lintel-with-ffmpeg package: a shell without it still shows
      # the pictures and the animations.
      mediaTools = pkgs: [ pkgs.ffmpeg ];
      mkLintel = pkgs: extraTools: pkgs.buildGoModule {
        pname = "lintel";
        version = "0.4.5-wallpaper-playback";
        src = ./.;
        subPackages = [ "src" ];
        vendorHash = "sha256-glY3w5odWpNu2msjBiKOmbeluvayV5/02+kcpWmcE8I=";
        env.CGO_ENABLED = "0";
        nativeBuildInputs = [ pkgs.makeWrapper ];
        buildInputs = runtimeLibraries pkgs;
        ldflags = [ "-s" "-w" "-X" "main.appVersion=0.4.5-wallpaper-playback" ];
        toolPath = pkgs.lib.makeSearchPath "/bin" (extraTools ++ [ pkgs.matugen ]);
        postInstall = ''
          if [ -e $out/bin/src ]; then
            mv $out/bin/src $out/bin/lintel
          fi
          wrapProgram $out/bin/lintel \
            --prefix PATH : "$toolPath" \
            --prefix LD_LIBRARY_PATH : "${pkgs.lib.makeLibraryPath (runtimeLibraries pkgs)}" \
            --set GDK_BACKEND wayland \
            --set GTK_USE_PORTAL 1 \
            --set GSETTINGS_SCHEMA_DIR "${pkgs.gsettings-desktop-schemas}/share/gsettings-schemas/${pkgs.gsettings-desktop-schemas.name}/glib-2.0/schemas:${pkgs.gtk3}/share/gsettings-schemas/${pkgs.gtk3.name}/glib-2.0/schemas"
        '';
        meta = {
          description = "An MD3-expressive Wayland desktop shell for niri";
          platforms = pkgs.lib.platforms.linux;
          mainProgram = "lintel";
        };
      };
    in {
      packages = forAllSystems (pkgs: {
        default = mkLintel pkgs [];
        lintel = mkLintel pkgs [];
        lintel-with-ffmpeg = mkLintel pkgs (mediaTools pkgs);
      });

      apps = forAllSystems (pkgs: {
        default = {
          type = "app";
          program = "${mkLintel pkgs []}/bin/lintel";
        };
      });

      devShells = forAllSystems (pkgs: {
        default = pkgs.mkShell {
          packages = with pkgs; [
            go_1_27
            gcc
            just
            gopls
            pkg-config
            gtk3
            glib
            gdk-pixbuf
            pango
            cairo
            atk
            harfbuzz
            graphene
            libepoxy
            mesa
            libGL
            wayland
            libxkbcommon
            fontconfig
            gtk-layer-shell
            grim
            matugen
            ffmpeg
          ];
          LD_LIBRARY_PATH = pkgs.lib.makeLibraryPath (runtimeLibraries pkgs);
          GDK_BACKEND = "wayland";
          GSETTINGS_SCHEMA_DIR = "${pkgs.gsettings-desktop-schemas}/share/gsettings-schemas/${pkgs.gsettings-desktop-schemas.name}/glib-2.0/schemas:${pkgs.gtk3}/share/gsettings-schemas/${pkgs.gtk3.name}/glib-2.0/schemas";
          shellHook = ''
            echo "lintel dev shell — Linux Wayland only"
            echo "  just run       build debug and start the shell"
            echo "  just check     format, vet, tests and docs"
          '';
        };
      });

      formatter = forAllSystems (pkgs: pkgs.nixfmt-rfc-style);
    };
}
