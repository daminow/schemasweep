package migrate

import (
	"os"
	"path/filepath"
	"regexp"
)

func init() { register(golangMigrate{}) }

// golangMigrate reads the golang-migrate layout:
// {version}_{title}.up.sql and {version}_{title}.down.sql in one directory.
type golangMigrate struct{}

var golangMigrateFile = regexp.MustCompile(`^([0-9]+)_(.*)\.(up|down)\.sql$`)

func (golangMigrate) Format() string { return "golang-migrate" }

func (golangMigrate) Detect(dir string) (bool, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false, err
	}
	for _, e := range entries {
		if !e.IsDir() && golangMigrateFile.MatchString(e.Name()) {
			return true, nil
		}
	}
	return false, nil
}

func (g golangMigrate) Discover(root, dir string) ([]Migration, []pendingScript, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil, err
	}
	type key struct{ version, name string }
	type paths struct{ up, down string }
	byKey := map[key]*paths{}
	var order []key
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		m := golangMigrateFile.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		k := key{m[1], m[2]}
		p, ok := byKey[k]
		if !ok {
			p = &paths{}
			byKey[k] = p
			order = append(order, k)
		}
		full := filepath.Join(dir, e.Name())
		if m[3] == "up" {
			p.up = full
		} else {
			p.down = full
		}
	}

	migs := make([]Migration, 0, len(order))
	for _, k := range order {
		migs = append(migs, Migration{Version: k.version, Name: k.name, Format: g.Format()})
	}
	sortMigrations(migs)

	var pending []pendingScript
	for i := range migs {
		p := byKey[key{migs[i].Version, migs[i].Name}]
		if p.up != "" {
			pending = append(pending, pendingScript{abs: p.up, rel: relPath(root, p.up), target: &migs[i].Up})
		}
		if p.down != "" {
			pending = append(pending, pendingScript{abs: p.down, rel: relPath(root, p.down), target: &migs[i].Down})
		}
	}
	return migs, pending, nil
}
