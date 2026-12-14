{
  imports = [
    ../../modules/common.nix
  ];

  networking.hostName = "control";

  # Kubernetes Secrets encryption at rest: the drop-in now lives in
  # nixos/modules/common.nix (all three HA servers must match). Key
  # material lives in /var/lib/rancher/k3s/server/cred/ on this VM's
  # disk (PBS-backed) and syncs to joining servers — never in Git.
  #
  # HA conversion (2026-12-13): clusterInit=true migrates this node's
  # embedded SQLite datastore to embedded etcd on the next k3s restart
  # (supported K3s procedure; worker + server3 then join as servers).
  # Once an etcd datastore exists on disk the flag is a no-op.
  services.k3s.clusterInit = true;

  # Embedded etcd peer/client traffic from the other two servers only
  # (2379 client, 2380 peer). LAN-wide openings are avoided.
  # cAdvisor (:8080 hostNetwork) scraped by Prometheus from any node —
  # peer node IPs only (Prometheus may run on any of the three servers).
  networking.firewall.extraCommands = ''
    iptables -I INPUT 1 -p tcp -s 192.168.0.67/32 --dport 2379 -j ACCEPT
    iptables -I INPUT 1 -p tcp -s 192.168.0.68/32 --dport 2379 -j ACCEPT
    iptables -I INPUT 1 -p tcp -s 192.168.0.67/32 --dport 2380 -j ACCEPT
    iptables -I INPUT 1 -p tcp -s 192.168.0.68/32 --dport 2380 -j ACCEPT
    iptables -I INPUT 1 -p tcp -s 192.168.0.67/32 --dport 8080 -j ACCEPT
    iptables -I INPUT 1 -p tcp -s 192.168.0.68/32 --dport 8080 -j ACCEPT
  '';

  # 9100 (node-exporter): in the single-server era Prometheus ran on
  # this same host and scrapes never crossed the guest firewall; with
  # HA placement they do. LAN-wide like worker/server3.
  networking.firewall.allowedTCPPorts = [
    6443
    10250
    9100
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
