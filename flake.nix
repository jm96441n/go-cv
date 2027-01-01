{
  description = "A better coverage viewer for Go";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

  outputs =
    { self, nixpkgs }:
    let
      forAllSystems = nixpkgs.lib.genAttrs [
        "x86_64-linux"
        "aarch64-linux"
        "aarch64-darwin"
      ];
    in
    {
      packages = forAllSystems (system: {
        default = nixpkgs.legacyPackages.${system}.buildGoModule {
          pname = "go-cv";
          version = self.shortRev or "dev";
          src = self;
          vendorHash = "sha256-4UOgIopjwivyr/9POEGWfgFz24EcokQK1QSvSfCROo4="; # update when go.sum changes
          meta.mainProgram = "go-cv";
        };
      });
    };
}
