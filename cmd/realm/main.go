package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"go/token"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	gno "github.com/gnolang/gno/gnovm/pkg/gnolang"
	"github.com/greyw0rks/realm/internal/gnochain"
	"github.com/greyw0rks/realm/internal/guard"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return usage()
	}
	switch args[0] {
	case "init":
		flags := flag.NewFlagSet("init", flag.ContinueOnError)
		template := flags.String("template", "", "Kit template (see realm kit templates)")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if flags.NArg() != 2 {
			return errors.New("usage: realm init [-template NAME] <directory> <gno package path>")
		}
		return initProject(flags.Arg(0), flags.Arg(1), *template)
	case "guard":
		if len(args) < 2 || (args[1] != "scan" && args[1] != "test") {
			return usage()
		}
		return scan(args[1] == "test", args[2:])
	case "verify":
		if len(args) != 3 {
			return errors.New("usage: realm verify <report.json> <onchain SHA-256>")
		}
		b, err := os.ReadFile(args[1])
		if err != nil {
			return err
		}
		hash := guard.Digest(b)
		if hash != args[2] {
			return fmt.Errorf("digest mismatch: file has %s", hash)
		}
		fmt.Println(hash)
		return nil
	case "projects", "bounties":
		f := flag.NewFlagSet(args[0], flag.ContinueOnError)
		api := f.String("api", "http://localhost:3049", "Realm console origin")
		offset := f.Int("offset", 0, "results offset")
		if err := f.Parse(args[1:]); err != nil {
			return err
		}
		endpoint := strings.TrimSuffix(*api, "/") + "/api/" + args[0] + fmt.Sprintf("?offset=%d", *offset)
		return get(endpoint)
	case "kit":
		return kitCommand(args[1:])
	default:
		return usage()
	}
}

func usage() error {
	return errors.New("usage: realm init | realm guard scan | realm guard test | realm verify | realm projects | realm bounties | realm kit")
}

func initProject(dir, target, template string) error {
	if !gnochain.ValidPath(target) {
		return errors.New("provide a gno.land/p/ or gno.land/r/ package path")
	}
	name := gno.LastPathElement(target)
	if len(name) < 2 || name[0] < 'a' || name[0] > 'z' || !token.IsIdentifier(name) {
		return errors.New("the Gno package name must begin with a letter and contain at least two characters")
	}
	if err := gno.ValidatePkgNameMatchesPath(gno.Name(name), target); err != nil {
		return err
	}
	src := "package starter\n\nfunc Message() string { return \"Hello from Gno\" }\n"
	files := []scaffoldFile{
		{"starter.gno", src},
		{"starter_test.gno", "package starter\n\nimport \"testing\"\n\nfunc TestMessage(t *testing.T) {\n\tif Message() != \"Hello from Gno\" {\n\t\tt.Fatal(\"unexpected message\")\n\t}\n}\n"},
	}
	if template != "" {
		var err error
		files, err = templateFiles(template)
		if err != nil {
			return err
		}
	}
	if strings.HasPrefix(target, "gno.land/r/") {
		if template == "" {
			files[0].body += "\nfunc Render(_ string) string { return Message() }\n"
		} else {
			files[0].body += fmt.Sprintf("\nfunc Render(_ string) string { return %q }\n", "Kit template: "+template)
		}
	}
	for i := range files {
		files[i].body = strings.Replace(files[i].body, "package starter\n", "package "+name+"\n", 1)
	}
	files = append(files, scaffoldFile{"gnomod.toml", fmt.Sprintf("module = %q\ngno = \"0.9\"\n", target)})
	if err := os.Mkdir(dir, 0755); err != nil {
		return err
	}
	for _, file := range files {
		if err := os.WriteFile(filepath.Join(dir, file.name), []byte(file.body), 0644); err != nil {
			_ = os.RemoveAll(dir)
			return err
		}
	}
	return nil
}

func scan(tests bool, args []string) error {
	f := flag.NewFlagSet("guard", flag.ContinueOnError)
	target := f.String("target", "", "canonical Gno package path")
	dir := f.String("dir", ".", "local package directory")
	revision := f.String("revision", "", "source revision to record")
	out := f.String("out", "", "write raw JSON to this file")
	if err := f.Parse(args); err != nil {
		return err
	}
	files, err := loadSources(*dir)
	if err != nil {
		return err
	}
	report, err := guard.Analyze(guard.Input{Target: *target, Revision: *revision, Files: files})
	if err != nil {
		return err
	}
	if tests {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "gno", "test", "-auto-gnomod=false", "-timeout", "75s", "-v", ".")
		cmd.Dir = *dir
		log := &limitedLog{cap: 16 * 1024}
		cmd.Stdout = log
		cmd.Stderr = log
		status := "passed"
		if err := cmd.Run(); err != nil {
			status = "failed"
			if ctx.Err() != nil {
				status = "timed out"
			}
			fmt.Fprintln(log, err)
		} else if strings.Contains(log.String(), "[no test files]") {
			status = "not run"
		}
		after, err := loadSources(*dir)
		if err != nil || !sameFiles(after, files) {
			return errors.New("source files changed during tests; run against a stable workspace")
		}
		report.Test = &guard.TestRun{Status: status, Toolchain: "gno test -v (local CLI)", Output: log.String()}
		report.Scope = append(report.Scope, "Gno tests ran in the caller's local workspace")
	}
	hash, body, err := guard.Artifact(report)
	if err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "report SHA-256:", hash)
	if *out == "" {
		if _, err = os.Stdout.Write(body); err != nil {
			return err
		}
	} else if err := os.WriteFile(*out, body, 0600); err != nil {
		return err
	}
	if tests && report.Test.Status != "passed" {
		return errors.New("Gno tests: " + report.Test.Status)
	}
	return nil
}

func loadSources(dir string) (map[string]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	files := map[string]string{}
	size := int64(0)
	for _, entry := range entries {
		if !gnochain.ValidFile(entry.Name()) || !entry.Type().IsRegular() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return nil, err
		}
		size += info.Size()
		if size > guard.MaxSource || len(files) >= 40 {
			return nil, errors.New("package exceeds scan limits")
		}
		b, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, err
		}
		files[entry.Name()] = string(b)
	}
	return files, nil
}

func sameFiles(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for key, val := range a {
		if other, exists := b[key]; !exists || other != val {
			return false
		}
	}
	return true
}

type limitedLog struct {
	bytes.Buffer
	cap int
}

func (l *limitedLog) Write(p []byte) (int, error) {
	left := max(0, l.cap-l.Len())
	_, _ = l.Buffer.Write(p[:min(len(p), left)])
	return len(p), nil
}

func get(endpoint string) error {
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Host == "" || !slices.Contains([]string{"http", "https"}, parsed.Scheme) {
		return errors.New("provide a valid Realm HTTP(S) origin")
	}
	client := http.Client{Timeout: 10 * time.Second}
	response, err := client.Get(endpoint)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("Realm API returned HTTP %d", response.StatusCode)
	}
	var value json.RawMessage
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&value); err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(value)
}
