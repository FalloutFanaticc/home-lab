{ ... }:

{
  imports = [
    ../../modules/common.nix
  ];

  networking.hostName = "worker";

  # Intel iGPU (VAAPI for Jellyfin/Tdarr) firmware must be present in the
  # guest or i915 wedges with GuC/HuC ENOENT (see docs/audits/storage-remediation.md).
  hardware.enableRedistributableFirmware = true;

  networking.firewall.allowedTCPPorts = [
    10250
    9100
  ];

  networking.firewall.allowedUDPPorts = [
    8472
  ];

  services.k3s = {
    enable = true;
    role = "agent";
    serverAddr = "https://192.168.0.66:6443";
    tokenFile = "/etc/rancher/k3s/token";
    nodeIP = "192.168.0.67";
  };
}
