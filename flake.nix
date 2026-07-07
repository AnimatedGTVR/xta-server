{
  description = "XTA Server — self-hosted identity backend for Abora LTS";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-26.05";

  outputs = { self, nixpkgs }:
    let
      system = "x86_64-linux";
      pkgs   = nixpkgs.legacyPackages.${system};
    in {
      packages.${system}.default = pkgs.buildGoModule {
        pname   = "xta-server";
        version = "1.0.0";
        src     = ./.;
        vendorHash = null;  # update after go mod vendor
      };

      devShells.${system}.default = pkgs.mkShell {
        buildInputs = with pkgs; [
          go
          gopls
          gotools
          sqlite
          curl
          jq
        ];
        shellHook = ''
          export XTA_DB_PATH="$(pwd)/dev.db"
          export XTA_LISTEN=":8743"
          export XTA_JWT_SECRET="dev-secret-do-not-use-in-production"
          export XTA_ADMIN_TOKEN="dev-admin-token"
          echo "XTA dev environment ready."
          echo "  Run:   go run ./cmd/xtaserver"
          echo "  Admin: X-Admin-Token: dev-admin-token"
        '';
      };

      nixosModules.xta-server = { config, lib, pkgs, ... }:
        let cfg = config.services.xta-server;
        in {
          options.services.xta-server = {
            enable       = lib.mkEnableOption "XTA identity server";
            listenAddr   = lib.mkOption { type = lib.types.str; default = ":8743"; };
            dbPath       = lib.mkOption { type = lib.types.str; default = "/var/lib/xta-server/xta.db"; };
            jwtSecretFile = lib.mkOption {
              type        = lib.types.nullOr lib.types.path;
              default     = null;
              description = "Path to a file containing the JWT secret (one line).";
            };
            adminTokenFile = lib.mkOption {
              type        = lib.types.nullOr lib.types.path;
              default     = null;
              description = "Path to a file containing the admin API token (one line).";
            };
          };

          config = lib.mkIf cfg.enable {
            systemd.services.xta-server = {
              description = "XTA identity server";
              wantedBy    = [ "multi-user.target" ];
              after       = [ "network.target" ];

              serviceConfig = {
                ExecStart      = "${self.packages.${system}.default}/bin/xtaserver";
                Restart        = "on-failure";
                DynamicUser    = true;
                StateDirectory = "xta-server";
                Environment    = [
                  "XTA_LISTEN=${cfg.listenAddr}"
                  "XTA_DB_PATH=${cfg.dbPath}"
                ];
                EnvironmentFile = lib.mkMerge [
                  (lib.optional (cfg.jwtSecretFile  != null) cfg.jwtSecretFile)
                  (lib.optional (cfg.adminTokenFile != null) cfg.adminTokenFile)
                ];
                NoNewPrivileges = true;
                ProtectSystem   = "strict";
                ProtectHome     = true;
                ReadWritePaths  = [ (builtins.dirOf cfg.dbPath) ];
              };
            };
          };
        };
    };
}
