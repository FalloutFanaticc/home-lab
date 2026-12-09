{
  imports = [
    ../../modules/common.nix
  ];

  networking.hostName = "control";

  networking.firewall.allowedTCPPorts = [
    6443
    10250
  ];

  networking.firewall.allowedUDPPorts = [
    8472
  ];
}
