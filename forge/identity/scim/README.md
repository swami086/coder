# forge/identity/scim

OSS SCIM 2.0 server for the Forge identity pipeline. Provisions and
deprovisions Coder users in response to IdP push events.

This package replaces the `enterprise/coderd/scim/` license-gated path with a
standalone sidecar approach: identity providers push user lifecycle events to
this HTTP server, which translates them to Coder REST API calls.

## Architecture

```
IdP (Okta / Azure AD / Keycloak)
       |  SCIM 2.0 over HTTPS
       v
forge/identity/scim (HTTP server)
       |  Coder REST API
       v
Coder deployment
```

## Supported operations

| SCIM method | Endpoint               | Effect                          |
|-------------|------------------------|---------------------------------|
| POST        | /scim/v2/Users         | Create user in Coder            |
| GET         | /scim/v2/Users         | Return empty list (stateless)   |
| GET         | /scim/v2/Users/{id}    | Return stub (stateless)         |
| PUT         | /scim/v2/Users/{id}    | Activate or suspend user        |
| PATCH       | /scim/v2/Users/{id}    | Activate or suspend via op      |
| DELETE      | /scim/v2/Users/{id}    | Suspend user (soft-delete)      |

## Authentication

The server expects a shared Bearer token in the `Authorization` header. Set
`FORGE_SCIM_TOKEN` to enforce it. Omit the variable to disable auth (for local
testing only).

## Usage

```go
coderClient := scim.NewHTTPCoderClient(coderURL, coderToken)
server := scim.NewServer(coderClient, scimToken, logger)
http.ListenAndServe(":8443", server)
```

See `cmd/forge-scim/` for the standalone binary.

## Environment variables (binary)

| Variable          | Required | Description                          |
|-------------------|----------|--------------------------------------|
| `CODER_URL`       | yes      | Coder deployment base URL            |
| `CODER_TOKEN`     | yes      | Admin session token                  |
| `FORGE_SCIM_TOKEN`| no       | Bearer token for SCIM auth           |
| `FORGE_SCIM_ADDR` | no       | Listen address (default `:8443`)     |
