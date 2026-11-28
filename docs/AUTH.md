# Authentication status

Authentication is not part of the integrated SIMKL pivot runtime yet. The current router has only public health and readiness endpoints; it does not register sign-in, session, or protected product routes ([`api/cmd/api.go:25-43`](../api/cmd/api.go:25)). The retained `internal/crypto` package is a standalone AES-GCM utility and is not wired into `cmd`; it does not establish an authentication or token-storage contract ([`encryptor.go`](../api/internal/crypto/encryptor.go)).

The earlier Google OAuth, JWT, session, and provider-token design belongs to the archived pre-pivot application at [commit `a89d34b6dddeff5f11d468e054730e6ac9ecc113`](https://github.com/vasujain275/milo/tree/a89d34b6dddeff5f11d468e054730e6ac9ecc113). It is not supported by the current branch. Authentication decisions for SIMKL should be documented when implemented.
