{ pkgs, ... }:
{
  services.openssh = {
    enable = true;
    settings.PermitRootLogin = "no";
  };

  services.qemuGuest.enable = true;

  environment.systemPackages = with pkgs; [
    curl
    git
    vim
    wget
  ];

  boot.supportedFilesystems = [ "nfs" ];

  nix.settings.experimental-features = [
    "nix-command"
    "flakes"
  ];
}
