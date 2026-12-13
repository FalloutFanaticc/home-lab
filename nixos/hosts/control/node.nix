{
  imports = [
    ../../modules/common.nix
  ];

  networking.hostName = "control";

  # Kubernetes Secrets encryption at rest (K3s secrets-encrypt).
  # Enabled via: k3s secrets-encrypt enable -> this flag + rebuild ->
  # rotate-keys -> restart. The generated key material lives in
  # /var/lib/rancher/k3s/server/cred/encryption-config.json on this
  # VM's disk (covered by PBS backups of VM 121). SOPS in Git is a
  # separate layer (secrets at rest in the repo), this encrypts the
  # cluster's stored Secrets in the datastore.
  environment.etc."rancher/k3s/config.yaml.d/50-secrets-encryption.yaml".text = ''
    secrets-encryption: true
  '';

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
