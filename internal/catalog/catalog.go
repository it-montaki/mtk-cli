// Package catalog is the list of Montaki repositories a new machine clones.
// Branches match the Git workflow: product repos integrate on develop;
// skills and docs integrate on master.
package catalog

type Install string

const (
	InstallNone       Install = ""
	InstallNpmCI      Install = "npm-ci"
	InstallNpm        Install = "npm"
	InstallYarnFrozen Install = "yarn-frozen"
)

type Repo struct {
	Name       string
	Branch     string
	Install    Install
	EnvExample bool
	// Postgres is true only for the repo whose Compose file starts the local database.
	Postgres bool
}

const Org = "it-montaki"

func Repos() []Repo {
	return []Repo{
		{Name: "montaki-api", Branch: "develop", Install: InstallNpmCI, EnvExample: true, Postgres: true},
		{Name: "montaki-app", Branch: "develop", Install: InstallYarnFrozen, EnvExample: true},
		{Name: "montaki-web", Branch: "develop", Install: InstallYarnFrozen, EnvExample: true},
		{Name: "montaki-backoffice", Branch: "develop", Install: InstallYarnFrozen, EnvExample: true},
		{Name: "montaki-skills", Branch: "master"},
		{Name: "montaki-docs", Branch: "master", Install: InstallNpm},
	}
}
