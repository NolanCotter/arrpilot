package transaction

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type Journal struct {
	ID               string    `json:"id"`
	CreatedAt        time.Time `json:"createdAt"`
	ProjectDirectory string    `json:"projectDirectory"`
	ComposePath      string    `json:"composePath"`
	GeneratedFiles   []string  `json:"generatedFiles"`
	Status           string    `json:"status"`
	Failure          string    `json:"failure,omitempty"`
}

func New(projectDir, compose string, files []string) Journal {
	return Journal{ID: fmt.Sprintf("%d", time.Now().UTC().UnixNano()), CreatedAt: time.Now().UTC(), ProjectDirectory: projectDir, ComposePath: compose, GeneratedFiles: files, Status: "started"}
}
func Path(root string) string { return filepath.Join(root, "state", "transaction.json") }
func Save(root string, j Journal) error {
	b, e := json.MarshalIndent(j, "", "  ")
	if e != nil {
		return e
	}
	if e = os.MkdirAll(filepath.Dir(Path(root)), 0750); e != nil {
		return e
	}
	return os.WriteFile(Path(root), b, 0600)
}
func Load(root string) (Journal, error) {
	b, e := os.ReadFile(Path(root))
	if e != nil {
		return Journal{}, e
	}
	var j Journal
	e = json.Unmarshal(b, &j)
	return j, e
}
