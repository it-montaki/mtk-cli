package catalog

import "testing"

func TestReposMatchGitWorkflow(t *testing.T) {
	got := map[string]Repo{}
	for _, repo := range Repos() {
		got[repo.Name] = repo
	}
	if got["montaki-api"].Branch != "develop" || !got["montaki-api"].Postgres || got["montaki-api"].Install != InstallNpmCI {
		t.Fatalf("api: %+v", got["montaki-api"])
	}
	for _, name := range []string{"montaki-app", "montaki-web", "montaki-backoffice"} {
		if got[name].Branch != "develop" || got[name].Install != InstallYarnFrozen || !got[name].EnvExample {
			t.Fatalf("%s: %+v", name, got[name])
		}
	}
	if got["montaki-skills"].Branch != "master" || got["montaki-skills"].Install != InstallNone {
		t.Fatalf("skills: %+v", got["montaki-skills"])
	}
	if got["montaki-docs"].Branch != "master" || got["montaki-docs"].Install != InstallNpm {
		t.Fatalf("docs: %+v", got["montaki-docs"])
	}
}
