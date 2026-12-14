{ ... }:

{
  imports = [
    ../../modules/common.nix
  ];

  networking.hostName = "server3";

  # Static addressing (unlike control/worker, which use DHCP
  # reservations): this VM was installed fresh on the steamdeck host,
  # so pin the IP declaratively instead of depending on a reservation.
  networking.useDHCP = false;
  networking.interfaces.ens18 = {
    useDHCP = false;
    ipv4.addresses = [
      {
        address = "192.168.0.68";
        prefixLength = 24;
      }
    ];
  };
  networking.defaultGateway = "192.168.0.1";
  # Mirror prod guests' DNS (router 192.168.0.1 does not answer DNS
  # queries from this host; DHCP guests get .42 + 1.1.1.1).
  networking.nameservers = [ "192.168.0.42" "1.1.1.1" ];

  # Third HA server (2026-12-13): VM 124 on the steamdeck Proxmox host
  # (192.168.0.74), joining control's embedded-etcd cluster. The join
  # token is provisioned out-of-band at /etc/rancher/k3s/token
  # (root-only, never in Git or the Nix store) before first boot.
  services.k3s = {
    enable = true;
    role = "server";
    serverAddr = "https://192.168.0.66:6443";
    tokenFile = "/etc/rancher/k3s/token";
    nodeIP = "192.168.0.68";
    nodeName = "server3";
  };

  networking.firewall.allowedTCPPorts = [
    6443
    10250
    9100
  ];

  networking.firewall.allowedUDPPorts = [
    8472
  ];

  # cAdvisor (hostNetwork :8080) scraped by Prometheus from any server
  # node (peer IPs only, mirroring worker/control). 2379/2380: embedded
  # etcd, peer servers only.
  networking.firewall.extraCommands = ''
    iptables -I INPUT 1 -p tcp -s 192.168.0.66/32 --dport 8080 -j ACCEPT
    iptables -I INPUT 1 -p tcp -s 192.168.0.67/32 --dport 8080 -j ACCEPT
    iptables -I INPUT 1 -p tcp -s 192.168.0.66/32 --dport 2379 -j ACCEPT
    iptables -I INPUT 1 -p tcp -s 192.168.0.67/32 --dport 2379 -j ACCEPT
    iptables -I INPUT 1 -p tcp -s 192.168.0.66/32 --dport 2380 -j ACCEPT
    iptables -I INPUT 1 -p tcp -s 192.168.0.67/32 --dport 2380 -j ACCEPT
  '';
}
