{
  description = "Two-node NixOS and K3s homelab";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-26.05";

  outputs = { self, nixpkgs, ... }: {
    nixosConfigurations = {
      control = nixpkgs.lib.nixosSystem {
        system = "x86_64-linux";
        modules = [
          ./nixos/hosts/control/configuration.nix
          ./nixos/hosts/control/node.nix
        ];
      };

      worker = nixpkgs.lib.nixosSystem {
        system = "x86_64-linux";
        modules = [
          ./nixos/hosts/worker/configuration.nix
        ];
      };
    };

    formatter.x86_64-linux =
      nixpkgs.legacyPackages.x86_64-linux.nixfmt;
  };
}
