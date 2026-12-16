{
  description = "atlas の開発環境";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";

  outputs =
    { nixpkgs, ... }:
    let
      forAllSystems = nixpkgs.lib.genAttrs [
        "aarch64-darwin"
        "x86_64-linux"
      ];
    in
    {
      devShells = forAllSystems (
        system:
        let
          pkgs = import nixpkgs { inherit system; };
        in
        {
          # go test -race は Linux では cgo と C のコンパイラが要る（macOS では要らない）
          # mkShell にすると macOS で xcrun が入れ替わり git が動かなくなるので、Linux にだけ C のコンパイラを足す
          default = pkgs.mkShellNoCC {
            packages = [
              pkgs.go_1_27
              pkgs.go-task
              pkgs.golangci-lint
              pkgs.lefthook
              pkgs.nixfmt
              pkgs.nodejs_26
              pkgs.pnpm_12
            ]
            ++ pkgs.lib.optional pkgs.stdenv.hostPlatform.isLinux pkgs.stdenv.cc;
            GOTOOLCHAIN = "local";
            # 画面のテスト（task web:e2e）のブラウザは Nix から使い、ネットから落とさない
            # web/package.json の @playwright/test は、playwright-driver と同じ版にする
            PLAYWRIGHT_BROWSERS_PATH = pkgs.playwright-driver.browsers.override {
              withChromium = false;
              withFirefox = false;
              withWebkit = false;
              withFfmpeg = false;
            };
            # 要るライブラリは Nix のブラウザに付いているので、OS に入っているかは調べさせない
            PLAYWRIGHT_SKIP_VALIDATE_HOST_REQUIREMENTS = "true";
          };
        }
      );
    };
}
