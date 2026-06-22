package audit

import (
	"os"

	"cdr.dev/slog/v3"
	cdaudit "github.com/coder/coder/v2/coderd/audit"
	"github.com/coder/coder/v2/coderd/database"
	"github.com/coder/coder/v2/forge/audit/backends"
)

// MaybeForgeAuditor returns a ForgeAuditor when FORGE_AUDIT=1, otherwise
// returns a no-op Auditor. This is the single upstream call site.
//
// Optional fan-out backends are enabled by their respective env vars:
//
//	FORGE_AUDIT_OTLP_ENDPOINT  - posts to {endpoint}/v1/logs
//	FORGE_AUDIT_WAZUH_ENDPOINT - posts to {endpoint}/api/events
//	FORGE_AUDIT_WORM_BUCKET    - PUTs to {bucket_url}/audit/{y}/{m}/{d}/{id}.json
func MaybeForgeAuditor(store database.Store, logger slog.Logger) cdaudit.Auditor {
	if os.Getenv("FORGE_AUDIT") != "1" {
		return cdaudit.NewNop()
	}

	db := backends.NewPostgres(store)

	var fanout []backends.Backend
	if ep := os.Getenv("FORGE_AUDIT_OTLP_ENDPOINT"); ep != "" {
		fanout = append(fanout, backends.NewOTLP(ep, logger))
	}
	if ep := os.Getenv("FORGE_AUDIT_WAZUH_ENDPOINT"); ep != "" {
		fanout = append(fanout, backends.NewWazuh(ep, logger))
	}
	if bucket := os.Getenv("FORGE_AUDIT_WORM_BUCKET"); bucket != "" {
		fanout = append(fanout, backends.NewWORM(bucket, logger))
	}

	return NewForgeAuditor(db, logger, fanout...)
}
