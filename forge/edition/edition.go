// Package edition reports the active Forge distro edition at runtime.
//
// Set FORGE_EDITION=enterprise to enable enforcement-mode features.
// The default is Community (observe-only mode for governance features).
package edition

import "os"

// Edition identifies the Forge distro build tier.
type Edition string

const (
	// Community is the default, observe-only edition. Governance features
	// record events but do not enforce hard limits.
	Community Edition = "community"
	// Enterprise enables enforcement: budget blocks, autostop-requirement
	// enforcement, command logging, and WORM cold store.
	Enterprise Edition = "enterprise"
)

// Load reads the active edition from FORGE_EDITION. Any value other than
// "enterprise" (case-sensitive) returns Community.
func Load() Edition {
	if Edition(os.Getenv("FORGE_EDITION")) == Enterprise {
		return Enterprise
	}
	return Community
}

// IsEnterprise reports whether the active edition is Enterprise.
func IsEnterprise() bool {
	return Load() == Enterprise
}
