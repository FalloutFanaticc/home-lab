# Secrets policy

Kubernetes Secret manifests committed to this repository must be encrypted with SOPS using the configured age recipient.

- Commit only encrypted SOPS files.
- Keep the age private identity outside Git and outside the Nix store.
- Maintain a separate secure recovery copy of the age private key.
- Never commit plaintext SSH private keys, K3s join tokens, kubeconfigs, Restic passwords, API tokens, passwords, or real `.env` files.
- Do not paste credential values into GitHub issues, chat, logs, or shell command arguments.
- Example manifests must contain unmistakable placeholders and must not be included in deployable Kustomizations.

Before merging a Secret change, verify that SOPS can decrypt it locally and that the rendered Kustomization references the intended encrypted resource. Do not print decrypted values during validation.
