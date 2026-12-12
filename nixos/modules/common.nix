{ pkgs, ... }:
{
  services.openssh = {
    enable = true;
    settings.PermitRootLogin = "no";
  };

  services.qemuGuest.enable = true;

  services.journald.extraConfig = ''
    SystemMaxUse=500M
    MaxRetentionSec=2week
  '';

  services.fail2ban.enable = true;

  # K3s kubelet storage garbage collection + eviction thresholds.
  # Applies to both server (control) and agent (worker) nodes.
  environment.etc."rancher/k3s/config.yaml.d/99-storage-gc.yaml".text = ''
    kubelet-arg:
      - image-gc-high-threshold=80
      - image-gc-low-threshold=70
      - eviction-hard=memory.available<8%,nodefs.available<8%
  '';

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
