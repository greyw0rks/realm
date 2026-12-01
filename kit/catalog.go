// Package kit exposes Realm's built-in Gno package catalog.
package kit

import (
	_ "embed"
	"encoding/json"
)

//go:embed catalog.json
var catalog []byte

type Module struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Category     string   `json:"category"`
	Description  string   `json:"description"`
	Usage        string   `json:"usage"`
	Dependencies []string `json:"dependencies"`
	Version      string   `json:"version"`
}

func (m Module) Path(namespace string) string {
	return "gno.land/p/" + namespace + "/" + m.ID + "/" + m.Version
}

func Modules() []Module {
	var result []Module
	if err := json.Unmarshal(catalog, &result); err != nil {
		panic(err)
	}
	return result
}

func Find(id string) (Module, bool) {
	for _, module := range Modules() {
		if module.ID == id {
			return module, true
		}
	}
	return Module{}, false
}
