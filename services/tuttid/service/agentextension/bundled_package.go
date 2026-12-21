package agentextension

import (
	"embed"
	"io/fs"
)

// Bundled extensions ship as data in the daemon binary. Their snapshots use
// the same package and profile validation as development overrides.
//
//go:embed bundled
var bundledAgentPackages embed.FS

var bundledAgentPackagePaths = map[string]string{
	"antigravity": "bundled/antigravity",
	"dsh":         "bundled/dsh",
	"qoder":       "bundled/qoder",
}

func hasBundledAgentPackage(key string) bool {
	return bundledAgentPackagePaths[key] != ""
}

func (m *Manager) installBundledAgentPackage(key string) (Installation, error) {
	source, err := fs.Sub(bundledAgentPackages, bundledAgentPackagePaths[key])
	if err != nil {
		return Installation{}, err
	}
	return m.installPackageSnapshot(key, source)
}
