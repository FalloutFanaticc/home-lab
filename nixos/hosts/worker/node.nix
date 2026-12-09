{ ... }:

{
  imports = [
    ../../modules/common.nix
  ];

  networking.hostName = "worker";

  networking.firewall.allowedTCPPorts = [
    10250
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
