# SAML Federation Setup (FORGE-407)

Forge uses Keycloak as an OIDC provider for Coder. SAML identity providers
(Okta, Azure AD, ADFS, etc.) can be federated through Keycloak, so developers
log in via their enterprise SSO without Coder needing direct SAML support.

## Architecture

```
Developer browser → Coder (OIDC) → Keycloak (OIDC provider)
                                          ↕ SAML
                                 Enterprise IdP (Okta / Azure AD / ADFS)
```

## Steps

### 1. Configure SAML IdP in Keycloak

In Keycloak Admin Console, navigate to your realm, then Identity Providers → Add provider:

1. Select **SAML v2.0**.
2. Set **Service Provider Entity ID** to `https://keycloak.forge.internal/realms/forge`.
3. Set **Single Sign-On Service URL** to your IdP SSO endpoint.
4. Import the IdP signing certificate.
5. Under **Mappers**, add:
   - `email` → claim `email`
   - `username` → claim `preferred_username`
   - `groups` → claim `groups` (if your IdP provides group membership)

### 2. Register Keycloak in your IdP

Fetch Keycloak SP metadata and register it in Okta, Azure AD, or ADFS:

```
https://keycloak.forge.internal/realms/forge/protocol/saml/descriptor
```

### 3. Verify Coder → Keycloak OIDC

Coder is already configured to use Keycloak as its OIDC provider via
`values-identity.yaml`. No Coder changes are needed for SAML federation.

### 4. Test the flow

1. Go to your Coder deployment login page.
2. Click "Sign In with SSO".
3. You are redirected to Keycloak, which redirects to your IdP SAML login.
4. After authentication, Keycloak issues an OIDC token to Coder.

## Troubleshooting

- **Invalid signature**: Check the IdP signing certificate in Keycloak matches
  your IdP actual certificate.
- **NameID mismatch**: Ensure `nameIDFormat` matches what your IdP sends.
- **Groups not synced**: Verify the groups mapper is configured in the Keycloak
  IdP settings and `CODER_OIDC_SCOPES` includes `groups`.
- **Session not created**: Check Keycloak logs for token issuance errors.
