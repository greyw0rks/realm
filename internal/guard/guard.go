package guard

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strconv"
	"strings"

	"github.com/greyw0rks/realm/internal/gnochain"
)

const Version = "realm-guard/0.1.0"
const MaxSource = 256 * 1024

type Finding struct {
	Rule        string `json:"rule"`
	Severity    string `json:"severity"`
	File        string `json:"file"`
	Line        int    `json:"line"`
	Message     string `json:"message"`
	Remediation string `json:"remediation"`
}

type TestRun struct {
	Status    string `json:"status"`
	Toolchain string `json:"toolchain"`
	Output    string `json:"output"`
}

type Deployment struct {
	gnochain.Snapshot
	SourceHash   string            `json:"sourceHash"`
	Matches      bool              `json:"matches"`
	Dependencies map[string]string `json:"dependencies"`
}

type Report struct {
	Version    string            `json:"version"`
	Target     string            `json:"target"`
	Revision   string            `json:"revision"`
	SourceHash string            `json:"sourceHash"`
	Files      map[string]string `json:"files"`
	Scope      []string          `json:"scope"`
	Findings   []Finding         `json:"findings"`
	Imports    []string          `json:"imports"`
	Test       *TestRun          `json:"test,omitempty"`
	Deployment *Deployment       `json:"deployment,omitempty"`
}

type Input struct {
	Target     string            `json:"target"`
	Revision   string            `json:"revision"`
	Files      map[string]string `json:"files"`
	Compare    bool              `json:"compare"`
	Repository string            `json:"repository"`
	Directory  string            `json:"directory"`
}

func Digest(data []byte) string {
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:])
}

func SourceHash(files map[string]string) string {
	sources := make(map[string]string, len(files))
	for name, content := range files {
		if !gnochain.TestFile(name) {
			sources[name] = Digest([]byte(content))
		}
	}
	body, _ := json.Marshal(sources)
	return Digest(body)
}

func Artifact(report Report) (string, []byte, error) {
	body, err := json.Marshal(report)
	if err != nil {
		return "", nil, err
	}
	return Digest(body), body, nil
}

func Analyze(in Input) (Report, error) {
	if !gnochain.ValidPath(in.Target) {
		return Report{}, errors.New("provide a valid gno.land/r/ or gno.land/p/ package path")
	}
	if len(in.Revision) > 120 || len(in.Files) == 0 || len(in.Files) > 40 {
		return Report{}, errors.New("provide 1–40 Gno source files and a revision of up to 120 bytes")
	}
	report := Report{Version: Version, Target: in.Target, Revision: in.Revision,
		SourceHash: SourceHash(in.Files), Files: map[string]string{}, Findings: []Finding{}, Imports: []string{},
		Scope: []string{"Syntax and six source-level review checks", "Patterns require human review", "Test files are excluded from the deployable source fingerprint"}}
	fset := token.NewFileSet()
	names := make([]string, 0, len(in.Files))
	var bytes int
	for name, source := range in.Files {
		if !gnochain.ValidFile(name) {
			return Report{}, fmt.Errorf("invalid Gno filename %q", name)
		}
		bytes += len(source)
		if bytes > MaxSource {
			return Report{}, errors.New("Gno sources exceed 256 KiB")
		}
		names = append(names, name)
	}
	slices.Sort(names)
	imports := map[string]bool{}
	hasTests := false
	hasSource := false
	for _, name := range names {
		source := in.Files[name]
		report.Files[name] = Digest([]byte(source))
		file, err := parser.ParseFile(fset, name, source, parser.SkipObjectResolution)
		isTest := gnochain.TestFile(name)
		hasSource = hasSource || !isTest
		hasTests = hasTests || isTest
		if err != nil {
			report.add("RG001", "high", name, 1, "Source could not be parsed: "+err.Error(), "Correct syntax before running Gno tests or deploying.")
			continue
		}
		if isTest {
			continue
		}
		aliases := map[string]string{}
		for _, spec := range file.Imports {
			path, _ := strconv.Unquote(spec.Path.Value)
			imports[path] = true
			prefix := path[strings.LastIndex(path, "/")+1:]
			if spec.Name != nil {
				prefix = spec.Name.Name
			}
			aliases[prefix] = path
		}
		report.inspect(file, fset, name, aliases)
	}
	if !hasSource {
		return Report{}, errors.New("include at least one production .gno source file")
	}
	if !hasTests {
		report.add("RG006", "info", "", 0, "No Gno test file was included in this scan.", "Add Gno tests for caller permissions, expected state, and error cases.")
	}
	for path := range imports {
		report.Imports = append(report.Imports, path)
	}
	slices.Sort(report.Imports)
	report.Findings = report.Findings[:min(len(report.Findings), 300)]
	return report, nil
}

func (r *Report) add(rule, severity, file string, line int, message, fix string) {
	r.Findings = append(r.Findings, Finding{rule, severity, file, line, message, fix})
}

func (r *Report) inspect(file *ast.File, fset *token.FileSet, name string, aliases map[string]string) {
	add := func(pos token.Pos, rule, severity, message, fix string) {
		r.add(rule, severity, name, fset.Position(pos).Line, message, fix)
	}
	ast.Inspect(file, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.ForStmt:
			if n.Cond == nil {
				add(n.For, "RG004", "low", "Loop has no explicit condition.", "Keep iteration bounded and cover the largest supported input in tests.")
			}
		case *ast.CallExpr:
			sel, ok := n.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			prefix, ok := sel.X.(*ast.Ident)
			if !ok {
				return true
			}
			switch {
			case aliases[prefix.Name] == "chain/runtime/unsafe" && sel.Sel.Name == "OriginCaller":
				add(n.Pos(), "RG002", "medium", "Origin caller requires a cross-realm authorization review.", "Use the immediate caller where appropriate and document which callers are trusted.")
			case aliases[prefix.Name] == "chain/runtime/unsafe" && sel.Sel.Name == "OriginSend":
				add(n.Pos(), "RG003", "medium", "Origin send describes the transaction envelope.", "Confirm the receiving realm validates the direct caller and accounts for received funds.")
			}
		case *ast.FuncDecl:
			if n.Body != nil && n.Name.IsExported() && strings.HasPrefix(r.Target, "gno.land/r/") &&
				n.Type.Params != nil && len(n.Type.Params.List) > 0 {
				if first, ok := n.Type.Params.List[0].Type.(*ast.Ident); ok && first.Name == "realm" {
					add(n.Pos(), "RG005", "info", "Review this public crossing function's caller policy.", "Document who can call this function and add role and state-transition tests.")
				}
			}
		}
		return true
	})
}

func Compare(ctx context.Context, chain gnochain.Chain, report *Report) error {
	point, err := chain.Snapshot(ctx)
	if err != nil {
		return err
	}
	files, err := chain.Sources(ctx, report.Target, point.Height)
	if err != nil {
		return err
	}
	actual := SourceHash(files)
	current, err := Analyze(Input{Target: report.Target, Files: files})
	if err != nil {
		return err
	}
	deps := make(map[string]string)
	pending := append([]string{}, current.Imports...)
	for len(pending) > 0 {
		path := pending[0]
		pending = pending[1:]
		if path == report.Target || !gnochain.ValidPath(path) || deps[path] != "" {
			continue
		}
		if len(deps) >= 32 {
			return errors.New("deployment has more than 32 onchain dependency packages")
		}
		source, err := chain.Sources(ctx, path, point.Height)
		if err != nil {
			return fmt.Errorf("resolve %s: %w", path, err)
		}
		deps[path] = SourceHash(source)
		dependency, err := Analyze(Input{Target: path, Files: source})
		if err != nil {
			return err
		}
		pending = append(pending, dependency.Imports...)
	}
	report.Deployment = &Deployment{Snapshot: point, SourceHash: actual, Matches: report.SourceHash == actual, Dependencies: deps}
	return nil
}
