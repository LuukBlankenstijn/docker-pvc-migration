{
  pkgs ? import <nixpkgs> { },
}:

pkgs.mkShell {
  buildInputs = with pkgs; [
    go
    gopls
    gotools
    go-tools
    golangci-lint
  ];

  shellHook = ''
    export GOPATH=$PWD/.gopath
    export PATH=$GOPATH/bin:$PATH
  '';
}
