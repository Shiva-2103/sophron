# Security policy

Sophron runs inside your cluster and can change workloads after an approval, so security reports matter a lot to us.

## Reporting a vulnerability

Please **don't open a public issue**. Report it privately on GitHub instead:

1. Go to the [Security tab](https://github.com/Shiva-2103/sophron/security) of this repository.
2. Click **Report a vulnerability**.
3. Describe the problem, the version, and how to reproduce it.

We aim to answer within 3 working days and to ship a fix within 30 days, sooner for anything that lets someone approve fixes, change workloads, or read secrets without permission. We'll credit you in the release notes unless you'd rather we didn't.

## Supported versions

Only the latest release gets security fixes while Sophron is at 0.x.

## What Sophron does to stay safe

- **Fixes need a person.** The policy decides per action: `never`, `approve` (the default) or `auto`. Nothing is changed in a namespace that isn't listed in `policy.namespaces`, and RBAC write access exists only there, only for Deployments and StatefulSets.
- **Sign-in.** Passwords live in Kubernetes Secrets, are 12 to 512 characters, and are compared in constant time (the time does not depend on the length either). Sessions are random 256-bit tokens in `HttpOnly`, `Secure`, `SameSite=Strict` cookies. Five wrong passwords a minute from one address, through the form or basic auth, blocks that address for a minute.
- **Browser protections.** A strict Content-Security-Policy, no framing, and a custom header on every change so another site can't submit a form for you (CSRF).
- **Audit log.** Every request, decision, change and sign-in is written to a SHA-256 hash-chained log, so an edited or deleted line breaks the chain (`make doctor` checks it).
- **Container.** Distroless, non-root (65532), read-only root filesystem, no Linux capabilities, `RuntimeDefault` seccomp.
- **Supply chain.** Every release image is scanned with Trivy (fixable high or critical fails the release) and ships an SBOM and provenance. From v0.1.4 the image and the chart are also signed with cosign. Check a release image with:

  ```bash
  cosign verify ghcr.io/shiva-2103/sophron-collector:<version> \
    --certificate-identity-regexp 'https://github.com/Shiva-2103/sophron/' \
    --certificate-oidc-issuer https://token.actions.githubusercontent.com
  ```

- **CI.** govulncheck, CodeQL, golangci-lint with gosec, the race detector, and a browser test of the dashboard run on every pull request.
