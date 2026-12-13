{
  imports = [
    ../../modules/common.nix
  ];

  networking.hostName = "control";

  networking.firewall.allowedTCPPorts = [
    6443
    10250
  ];

  # NOTE: the backup watchdog pushes to Pushgateway via Traefik
  # (pushgateway.home.lab → svc 9091), not via a NodePort — a NodePort
  # experiment (30909 + FORWARD accepts for 192.168.0.35) was removed
  # 2026-12-12 because the path was firewall-filtered anyway and an
  # unauthenticated NodePort is unnecessary LAN exposure.

  networking.firewall.allowedUDPPorts = [
    8472
  ];
}
