package main

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/greyw0rks/realm/internal/gnochain"
	"github.com/greyw0rks/realm/kit"
)

//go:embed templates/*/*.gno
var templates embed.FS

var templateNames = []string{"delegated-action", "payment-plan", "release-vote"}

type scaffoldFile struct{ name, body string }

func kitNamespace() (string, error) {
	namespace := os.Getenv("REALM_NAMESPACE")
	if namespace == "" {
		namespace = "realm"
	}
	if !gnochain.ValidPath("gno.land/p/" + namespace + "/access/v1") {
		return "", errors.New("invalid REALM_NAMESPACE")
	}
	return namespace, nil
}

func templateFiles(name string) ([]scaffoldFile, error) {
	if !slices.Contains(templateNames, name) {
		return nil, errors.New("unknown Kit template; run realm kit templates")
	}
	namespace, err := kitNamespace()
	if err != nil {
		return nil, err
	}
	files := make([]scaffoldFile, 0, 2)
	for _, filename := range []string{"starter.gno", "starter_test.gno"} {
		raw, err := templates.ReadFile("templates/" + name + "/" + filename)
		if err != nil {
			return nil, err
		}
		body := strings.ReplaceAll(string(raw), "gno.land/p/realm/", "gno.land/p/"+namespace+"/")
		files = append(files, scaffoldFile{filename, body})
	}
	return files, nil
}

func kitCommand(args []string) error {
	if len(args) == 1 && args[0] == "templates" {
		for _, name := range templateNames {
			fmt.Println(name)
		}
		return nil
	}
	namespace, err := kitNamespace()
	if err != nil {
		return err
	}
	if len(args) == 0 || (len(args) == 1 && args[0] == "list") {
		for _, module := range kit.Modules() {
			fmt.Println(module.Path(namespace))
		}
		return nil
	}
	if len(args) == 2 && args[0] == "inspect" {
		module, ok := kit.Find(args[1])
		if !ok {
			return errors.New("unknown Kit module")
		}
		return json.NewEncoder(os.Stdout).Encode(struct {
			kit.Module
			Path string `json:"path"`
		}{module, module.Path(namespace)})
	}
	return errors.New("usage: realm kit [list | inspect MODULE | templates]")
}
