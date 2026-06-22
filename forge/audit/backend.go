package audit

import "github.com/coder/coder/v2/forge/audit/backends"

// Backend is the Forge audit persistence interface. It is an alias for
// backends.Backend so that callers only need to import forge/audit.
type Backend = backends.Backend
