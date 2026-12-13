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

  # cAdvisor (hostNetwork, port 8080) is scraped by Prometheus on control.
  # Verified 2026-12-13 before adding this rule: the separate cAdvisor
  # DaemonSet (kubernetes/apps/monitoring/cadvisor.yaml) listens on BOTH
  # nodes (127.0.0.1:8080/metrics -> 200, container_* series) and the
  # kubelet endpoint (10250/metrics/cadvisor -> 401 unauth) also exists.
  # The worker scrape failure is the inter-node firewall path (8080 not
  # in allowedTCPPorts; control scrape works same-host), not the process.
  # Accept 8080 only from the control node IP, not the whole LAN.
  # Switching the scrape to the kubelet 10250 endpoint (and dropping the
  # privileged DaemonSet) is recorded as a future hardening option.
  # NOTE: takes effect at the next worker NixOS rebuild (VM 123 window).
  networking.firewall.extraCommands = ''
    iptables -I INPUT 1 -p tcp -s 192.168.0.66/32 --dport 8080 -j ACCEPT
  '';

  services.k3s = {
    enable = true;
    role = "agent";
    serverAddr = "https://192.168.0.66:6443";
    tokenFile = "/etc/rancher/k3s/token";
    nodeIP = "192.168.0.67";
  };
}
