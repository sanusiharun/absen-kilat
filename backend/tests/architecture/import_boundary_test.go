// Package architecture implements AF-01's import-boundary CI check
// (docs/reengineering/design/architecture-foundation-af-01-baseline.md §3/§4).
//
// backend/internal/{service,repo,transport} are each one flat Go package, so
// the compiler enforces no boundary between the logical modules listed in
// AF-01 §2 (e.g. nothing stops a leave-prefixed service file from writing to
// the identity module's user repository). This test classifies each
// non-test .go file into a module by filename-prefix heuristic (AF-01 §2/§4)
// and fails if it finds:
//
//   - rule 1 violation: a service file calling a write-verb method (Create,
//     Update, Set, ...) on a struct field whose type is a *repo.XRepository
//     owned by a different module. Cross-module reads are allowed per AF-01
//     §3 rule 3 (e.g. reporting reading attendance/leave/overtime); only
//     writes are flagged.
//   - rule 2 violation: a transport handler file referencing a
//     service.<Identifier> owned by a different module (AF-01 §3 rule 2).
//
// Files that match no known prefix (admin_*, app_service.go, middleware/
// paginate/clientip/decodejson helpers, ...) are intentionally unclassified
// and excluded from both sides of the check: they are documented
// cross-cutting aggregators or infrastructure, not business modules (AF-01
// §7 "named, documented exception").
//
// This is a file-prefix heuristic, not a compiler-enforced boundary — it can
// be gamed by inconsistent naming (AF-01 §7) and does not (yet) check rule 4
// or rule 5. Physical package extraction is explicitly out of AF-01's scope.
package architecture

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// modulePrefixes maps each backend/internal subdirectory to the logical
// modules from AF-01 §2, each with the filename prefixes (sans ".go") that
// identify a file as belonging to that module. Longest-prefix-wins; files
// matching no prefix are unclassified (excluded from the check).
var modulePrefixes = map[string]map[string][]string{
	"service": {
		"identity":     {"auth_", "access_service"},
		"employee":     {"profile_service"},
		"shift":        {"shift_", "roster_"},
		"attendance":   {"attendance_", "geocode_service", "geofence", "checkpoint_", "qr_service"},
		"leave":        {"leave_"},
		"overtime":     {"overtime_"},
		"project":      {"project_"},
		"reporting":    {"report_", "reports_", "employee_report"},
		"notification": {"notification_"},
		"platform":     {"settings_service"},
	},
	"repo": {
		"identity":     {"user_repo", "refresh_token_repo", "auth_rate_limit_repo", "email_verification_repo", "access_repo"},
		"shift":        {"shift_repo"},
		"attendance":   {"attendance_repo", "checkpoint_repo", "qr_token_repo"},
		"leave":        {"leave_repo"},
		"overtime":     {"overtime_repo"},
		"project":      {"project_repo"},
		"reporting":    {"report_repo"},
		"notification": {"notification_repo", "notification_preference_repo"},
		"banner":       {"banner_repo"},
		"platform":     {"settings_repo", "location_repo"},
	},
	"transport": {
		"identity":     {"auth_handler", "access_handler", "middleware_auth", "middleware_permission"},
		"employee":     {"profile_handler"},
		"shift":        {"shift_handler", "shift_today", "roster_handler"},
		"attendance":   {"attendance_handler", "checkpoint_handler", "qr_handler", "geocode_handler", "team_attendance_handler"},
		"leave":        {"leave_handler"},
		"overtime":     {"overtime_handler"},
		"project":      {"project_handler"},
		"reporting":    {"report_handler"},
		"notification": {"notification_handler"},
		"banner":       {"banner_handler"},
		"platform":     {"appinfo_handler"},
	},
}

// writeVerbs classifies a repo method as mutating by its exported-name
// prefix. Anything else (Find*, List*, Get*, Count*, Sum*, ...) is a read.
var writeVerbs = []string{
	"Create", "Update", "Delete", "Set", "Mark", "Reject", "Approve",
	"Cancel", "Insert", "Remove", "Revoke", "Save", "Reset", "Assign", "Seed",
}

func isWriteMethod(name string) bool {
	for _, v := range writeVerbs {
		if strings.HasPrefix(name, v) {
			return true
		}
	}
	return false
}

func moduleOf(dir, filename string) string {
	best, bestLen := "", 0
	for module, prefixes := range modulePrefixes[dir] {
		for _, p := range prefixes {
			if strings.HasPrefix(filename, p) && len(p) > bestLen {
				best, bestLen = module, len(p)
			}
		}
	}
	return best
}

type violation struct {
	File   string
	Line   int
	Rule   string
	Detail string
}

func parseGoDir(dir string) (map[string]*ast.File, *token.FileSet, error) {
	fset := token.NewFileSet()
	files := map[string]*ast.File{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil, err
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, 0)
		if err != nil {
			return nil, nil, fmt.Errorf("parse %s: %w", name, err)
		}
		files[name] = f
	}
	return files, fset, nil
}

// repoSelectorType returns the type name T if expr is "*repo.T" or "repo.T".
func repoSelectorType(expr ast.Expr) (string, bool) {
	if star, ok := expr.(*ast.StarExpr); ok {
		expr = star.X
	}
	sel, ok := expr.(*ast.SelectorExpr)
	if !ok {
		return "", false
	}
	ident, ok := sel.X.(*ast.Ident)
	if !ok || ident.Name != "repo" {
		return "", false
	}
	return sel.Sel.Name, true
}

// collectRepoTypeModules maps each exported struct type declared in the
// repo package to the module that owns its declaring file.
func collectRepoTypeModules(repoFiles map[string]*ast.File) map[string]string {
	out := map[string]string{}
	for filename, file := range repoFiles {
		mod := moduleOf("repo", filename)
		if mod == "" {
			continue
		}
		for _, decl := range file.Decls {
			gd, ok := decl.(*ast.GenDecl)
			if !ok || gd.Tok != token.TYPE {
				continue
			}
			for _, spec := range gd.Specs {
				ts, ok := spec.(*ast.TypeSpec)
				if !ok {
					continue
				}
				if _, ok := ts.Type.(*ast.StructType); !ok {
					continue
				}
				out[ts.Name.Name] = mod
			}
		}
	}
	return out
}

type structInfo struct {
	module string
	fields map[string]string // field name -> repo type name
}

// collectServiceStructs maps each struct type declared in the service
// package to its owning module and its *repo.X-typed fields.
func collectServiceStructs(serviceFiles map[string]*ast.File) map[string]structInfo {
	out := map[string]structInfo{}
	for filename, file := range serviceFiles {
		mod := moduleOf("service", filename)
		if mod == "" {
			continue
		}
		for _, decl := range file.Decls {
			gd, ok := decl.(*ast.GenDecl)
			if !ok || gd.Tok != token.TYPE {
				continue
			}
			for _, spec := range gd.Specs {
				ts, ok := spec.(*ast.TypeSpec)
				if !ok {
					continue
				}
				st, ok := ts.Type.(*ast.StructType)
				if !ok {
					continue
				}
				fields := map[string]string{}
				for _, field := range st.Fields.List {
					repoType, ok := repoSelectorType(field.Type)
					if !ok {
						continue
					}
					for _, n := range field.Names {
						fields[n.Name] = repoType
					}
				}
				out[ts.Name.Name] = structInfo{module: mod, fields: fields}
			}
		}
	}
	return out
}

// checkServiceRepoWrites implements AF-01 §3 rule 1: a module may read
// another module's repo through a documented cross-module field, but must
// not call a write-verb method on it.
func checkServiceRepoWrites(serviceFiles map[string]*ast.File, fset *token.FileSet, structs map[string]structInfo, repoTypeModule map[string]string) []violation {
	var out []violation
	for filename, file := range serviceFiles {
		for _, decl := range file.Decls {
			fd, ok := decl.(*ast.FuncDecl)
			if !ok || fd.Recv == nil || len(fd.Recv.List) == 0 || fd.Body == nil {
				continue
			}
			recvType := fd.Recv.List[0].Type
			if star, ok := recvType.(*ast.StarExpr); ok {
				recvType = star.X
			}
			recvIdentType, ok := recvType.(*ast.Ident)
			if !ok {
				continue
			}
			info, ok := structs[recvIdentType.Name]
			if !ok || len(info.fields) == 0 {
				continue
			}
			if len(fd.Recv.List[0].Names) == 0 {
				continue
			}
			recvVar := fd.Recv.List[0].Names[0].Name
			if recvVar == "" || recvVar == "_" {
				continue
			}
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				fieldSel, ok := sel.X.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				recvIdent, ok := fieldSel.X.(*ast.Ident)
				if !ok || recvIdent.Name != recvVar {
					return true
				}
				repoType, ok := info.fields[fieldSel.Sel.Name]
				if !ok {
					return true
				}
				otherModule := repoTypeModule[repoType]
				if otherModule == "" || otherModule == info.module {
					return true
				}
				if !isWriteMethod(sel.Sel.Name) {
					return true
				}
				out = append(out, violation{
					File: filename,
					Line: fset.Position(call.Pos()).Line,
					Rule: "rule1-cross-module-write",
					Detail: fmt.Sprintf("%s.%s calls %s.%s.%s (repo %s owned by %s module, not %s)",
						info.module, recvIdentType.Name, recvVar, fieldSel.Sel.Name, sel.Sel.Name, repoType, otherModule, info.module),
				})
				return true
			})
		}
	}
	return out
}

// collectServiceIdentModules maps each top-level exported type/const/var
// name and free function name in the service package to its owning module.
func collectServiceIdentModules(serviceFiles map[string]*ast.File) map[string]string {
	out := map[string]string{}
	for filename, file := range serviceFiles {
		mod := moduleOf("service", filename)
		if mod == "" {
			continue
		}
		for _, decl := range file.Decls {
			switch d := decl.(type) {
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					switch s := spec.(type) {
					case *ast.TypeSpec:
						out[s.Name.Name] = mod
					case *ast.ValueSpec:
						for _, n := range s.Names {
							out[n.Name] = mod
						}
					}
				}
			case *ast.FuncDecl:
				if d.Recv == nil {
					out[d.Name.Name] = mod
				}
			}
		}
	}
	return out
}

// knownCrossModuleReads lists pre-existing transport -> service references
// that cross a module boundary (per AF-01 §2's table) but are documented,
// read-only dependencies already shipped on main, not something introduced
// here. AF-01 §7 requires flagging such straddles as a named, documented
// exception rather than silently passing or false-flagging them. Keyed by
// "file.go:Identifier".
var knownCrossModuleReads = map[string]bool{
	// leave_handler.go reads the employee/profile module's documented read
	// contract (employee profile lookup) to render requester names.
	"leave_handler.go:ProfileService": true,
	// ShiftTodayState is declared in attendance_service.go even though it
	// reports shift status — the same file-prefix straddle AF-01 §7 calls
	// out for the attendance_shift_*/attendance_workwindow_* test files
	// also applies here; shift_today.go legitimately reads it.
	"shift_today.go:ShiftTodayState": true,
}

// checkTransportServiceCalls implements AF-01 §3 rule 2: a transport
// handler file may only reference service.<Identifier> values owned by its
// own module (or a documented exception above).
func checkTransportServiceCalls(transportFiles map[string]*ast.File, fset *token.FileSet, identModule map[string]string) []violation {
	var out []violation
	for filename, file := range transportFiles {
		mod := moduleOf("transport", filename)
		if mod == "" {
			continue
		}
		ast.Inspect(file, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			ident, ok := sel.X.(*ast.Ident)
			if !ok || ident.Name != "service" {
				return true
			}
			other := identModule[sel.Sel.Name]
			if other == "" || other == mod || knownCrossModuleReads[filename+":"+sel.Sel.Name] {
				return true
			}
			out = append(out, violation{
				File:   filename,
				Line:   fset.Position(sel.Pos()).Line,
				Rule:   "rule2-transport-service-boundary",
				Detail: fmt.Sprintf("%s handler references service.%s (owned by %s module)", mod, sel.Sel.Name, other),
			})
			return true
		})
	}
	return out
}

// checkImportBoundaries runs AF-01's rule 1 and rule 2 checks against
// root/{service,repo,transport}.
func checkImportBoundaries(root string) ([]violation, error) {
	serviceFiles, sfset, err := parseGoDir(filepath.Join(root, "service"))
	if err != nil {
		return nil, err
	}
	repoFiles, _, err := parseGoDir(filepath.Join(root, "repo"))
	if err != nil {
		return nil, err
	}
	transportFiles, tfset, err := parseGoDir(filepath.Join(root, "transport"))
	if err != nil {
		return nil, err
	}

	repoTypeModule := collectRepoTypeModules(repoFiles)
	structs := collectServiceStructs(serviceFiles)
	identModule := collectServiceIdentModules(serviceFiles)

	var out []violation
	out = append(out, checkServiceRepoWrites(serviceFiles, sfset, structs, repoTypeModule)...)
	out = append(out, checkTransportServiceCalls(transportFiles, tfset, identModule)...)
	sort.Slice(out, func(i, j int) bool {
		if out[i].File != out[j].File {
			return out[i].File < out[j].File
		}
		return out[i].Line < out[j].Line
	})
	return out, nil
}

// TestImportBoundaries_Main is the "green" proof required by AF-01's
// acceptance criteria: current main has zero violations under the
// file-prefix heuristic.
func TestImportBoundaries_Main(t *testing.T) {
	violations, err := checkImportBoundaries(filepath.Join("..", "..", "internal"))
	if err != nil {
		t.Fatalf("checkImportBoundaries: %v", err)
	}
	if len(violations) != 0 {
		var b strings.Builder
		for _, v := range violations {
			fmt.Fprintf(&b, "\n  %s:%d [%s] %s", v.File, v.Line, v.Rule, v.Detail)
		}
		t.Fatalf("AF-01 import-boundary violation(s) found (see docs/reengineering/design/architecture-foundation-af-01-baseline.md §3):%s", b.String())
	}
}

// TestImportBoundaries_FixtureCatchesViolations is the "red" proof: a
// synthetic tree with one deliberate rule-1 and one deliberate rule-2
// violation must be caught by the same checker used above.
func TestImportBoundaries_FixtureCatchesViolations(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root)

	violations, err := checkImportBoundaries(root)
	if err != nil {
		t.Fatalf("checkImportBoundaries: %v", err)
	}
	if len(violations) != 2 {
		t.Fatalf("expected exactly 2 fixture violations (rule1 + rule2), got %d: %+v", len(violations), violations)
	}
	seen := map[string]bool{}
	for _, v := range violations {
		seen[v.Rule] = true
	}
	if !seen["rule1-cross-module-write"] {
		t.Errorf("fixture did not catch the rule1 cross-module write violation")
	}
	if !seen["rule2-transport-service-boundary"] {
		t.Errorf("fixture did not catch the rule2 transport/service boundary violation")
	}
}

func writeFixture(t *testing.T, root string) {
	t.Helper()
	files := map[string]string{
		// identity-owned repo.
		"repo/user_repo.go": `package repo

type User struct{}

type UserRepository struct{}

func (r *UserRepository) FindByID(id string) (*User, error) { return nil, nil }
func (r *UserRepository) Create(u *User) error               { return nil }
`,
		// attendance-owned service identifier, referenced below by leave's handler.
		"service/attendance_service.go": `package service

type AttendanceInput struct{}
`,
		// VIOLATION (rule 1): leave module writing to identity's user repo.
		"service/leave_service.go": `package service

import "fixture/repo"

type LeaveService struct {
	users *repo.UserRepository
}

func (s *LeaveService) BadWrite() error {
	return s.users.Create(nil)
}
`,
		// VIOLATION (rule 2): leave handler referencing attendance's service type.
		"transport/leave_handler.go": `package transport

import "fixture/service"

type leaveService interface {
	Approve(in service.AttendanceInput) error
}
`,
	}
	for rel, content := range files {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
