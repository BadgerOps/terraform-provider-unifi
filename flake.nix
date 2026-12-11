{
  description = "Development shell for terraform-provider-unifi";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";
    flake-utils.url = "github:numtide/flake-utils";
  };

  outputs = { self, nixpkgs, flake-utils }:
    flake-utils.lib.eachDefaultSystem (system:
      let
        pkgs = import nixpkgs {
          inherit system;
        };
        terraformVersion = "1.5.7";
        terraformSources = {
          x86_64-linux = {
            platform = "linux_amd64";
            sha256 = "c0ed7bc32ee52ae255af9982c8c88a7a4c610485cf1d55feeb037eab75fa082c";
          };
          aarch64-linux = {
            platform = "linux_arm64";
            sha256 = "f4b4ad7c6b6088960a667e34495cae490fb072947a9ff266bf5929f5333565e4";
          };
          x86_64-darwin = {
            platform = "darwin_amd64";
            sha256 = "b310ec0e626e9799000cfc8e30247cd827cf7f8030c8e0400257c7f111e93537";
          };
          aarch64-darwin = {
            platform = "darwin_arm64";
            sha256 = "db7c33eb1a446b73a443e2c55b532845f7b70cd56100bec4c96f15cfab5f50cb";
          };
        };
        terraformSource =
          terraformSources.${system}
            or (throw "Unsupported system for Terraform ${terraformVersion}: ${system}");
        terraform_1_5_7 = pkgs.stdenvNoCC.mkDerivation {
          pname = "terraform";
          version = terraformVersion;
          src = pkgs.fetchurl {
            url = "https://releases.hashicorp.com/terraform/${terraformVersion}/terraform_${terraformVersion}_${terraformSource.platform}.zip";
            inherit (terraformSource) sha256;
          };
          nativeBuildInputs = [ pkgs.unzip ];
          dontUnpack = true;
          installPhase = ''
            mkdir -p "$out/bin"
            unzip -j "$src" terraform -d "$out/bin"
            chmod +x "$out/bin/terraform"
          '';
          meta = {
            description = "HashiCorp Terraform ${terraformVersion} (MPL 2.0)";
            homepage = "https://www.terraform.io/";
            license = pkgs.lib.licenses.mpl20;
            mainProgram = "terraform";
            platforms = builtins.attrNames terraformSources;
          };
        };
      in
      {
        devShells.default = pkgs.mkShell {
          packages = with pkgs; [
            actionlint
            curl
            direnv
            git
            go_1_26
            golangci-lint
            gopls
            gnumake
            jq
            opentofu
            pre-commit
            python3
            shellcheck
            terraform-ls
            terraform_1_5_7
            tfsec
            tflint
            unzip
            zip
          ];
        };

        formatter = pkgs.nixpkgs-fmt;
      });
}
