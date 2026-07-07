{ pkgs ? import <nixpkgs> {} }:
pkgs.mkShell {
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
    echo "XTA dev shell ready. Run: go run ./cmd/xtaserver"
  '';
}
