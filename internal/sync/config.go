package sync

import "github.com/Rizz404/shipwatch/internal/release"

const (
	Account = "Rizz404"
	// PlatformRepo holds the shared workflows whose versions are compared.
	PlatformRepo = "platform-workflows"
)

type Target struct {
	Name    string
	Kind    release.Kind
	Webhook bool
}

// Targets lists the monitored repositories. It is code, because each one needs a kind and a source.
var Targets = []Target{
	{"lrc-translate", release.Server, true},
	{"portfolio-api", release.Server, true},
	{"inventory-api", release.Server, true},
	{"inventory-web", release.Server, true},
	{"my-own-portfolio", release.Vercel, true},
	{"shipwatch", release.Server, false},
	{PlatformRepo, release.Platform, false},
	{"centralized-monitoring", release.Platform, false},
	{"platform-infra", release.Platform, false},
	{"centralized-monitoring-deployment", release.Platform, false},
	{"platform-serverless-lab", release.Platform, false},
}
