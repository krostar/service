{
  lib,
  pkgs,
  ...
}: {
  dev.go.package = pkgs.go_1_27;

  ci = {
    testers.go.enable = true;
    linters = {
      commitlint.enable = true;
      golangci-lint = {
        enable = true;
        linters = {
          exclusions.rules = [
            {
              linters = ["revive"];
              text = "package-directory-mismatch: package name";
            }
          ];
          settings.iface.enable = lib.mkForce ["identical"];
        };
      };
    };
  };
}
