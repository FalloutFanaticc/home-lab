# draw.io (diagrams.net)

**Definition:** [draw.io](https://www.drawio.com) is an open-source diagram editor, self-hosted here from the `jgraph/drawio` image.
**Use:** view and edit the architecture diagrams in [`docs/diagrams/`](../../../docs/diagrams/) and any other drawio files, at [`drawio.home.lab`](http://drawio.home.lab).

## Deployment

- Stateless Deployment in the `drawio` namespace (no PVC): diagrams are files, stored in Git and opened/saved through the browser.
- Image pinned to `jgraph/drawio:33.0.3@sha256:f9ef8906…`.
- `ClusterIP` service; Traefik publishes it on the LAN `web` entrypoint behind Authentik forward auth plus security headers.
- Default-deny NetworkPolicy: only Traefik ingress and DNS egress.
