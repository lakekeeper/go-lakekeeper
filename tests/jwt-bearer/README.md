# JWT bearer grant test key

A test-only RSA key pair for the integration tests of the JWT bearer grant.
The realm import (`../keycloak-realm.json`) trusts `public-key.pem` for the
issuer `https://jwt-issuer.example.test`; the tests sign their assertions with
`private-key.pem`. Never use this key for anything else.
