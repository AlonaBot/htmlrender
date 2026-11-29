// check 命令检查 htmlrender 的源码边界、文档注释和本地文档引用。
package main

import (
	"bytes"
	"errors"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const modulePath = "github.com/AlonaBot/htmlrender"

// 依赖边与 ARCHITECTURE.md 一起维护；测试通过公开入口和专用素材驱动行为。
var dependencies = map[string][]string{
	"sdk/client":           {"sdk/htmlrender"},
	"sdk/httpapi":          {"sdk/htmlrender"},
	"sdk/backend/chromium": {"sdk/htmlrender"},
	"sdk/backend/blitz":    {"sdk/htmlrender", "internal/blitznative"},
	"sdk/alonabot":         {"sdk/client"},
	"sdk/alonabot/plugin":  {"sdk/alonabot"},
	"internal/local":       {"sdk/htmlrender", "sdk/client"},
	"cmd/htmlrender":       {"sdk/htmlrender", "sdk/client", "sdk/httpapi", "sdk/backend/blitz", "sdk/backend/chromium", "internal/local"},
}

var localLink = regexp.MustCompile(`\[[^\]]*\]\(([^)]+)\)`)

func main() {
	if err := check("."); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("repository checks passed")
}

func check(root string) error {
	var problems []error
	packages := make(map[string]int)
	documents := make(map[string]int)
	positions := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		relative = filepath.ToSlash(relative)
		if entry.IsDir() {
			switch relative {
			case ".git", ".repo", "tmp", "bin", "native/blitz-c/target":
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(path, ".md") {
			content, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for _, link := range localLink.FindAllStringSubmatch(string(content), -1) {
				target, _, _ := strings.Cut(link[1], "#")
				if target == "" || strings.Contains(target, "://") || strings.HasPrefix(target, "mailto:") {
					continue
				}
				if filepath.IsAbs(target) {
					problems = append(problems, fmt.Errorf("%s: use a relative document target: %s", relative, target))
					continue
				}
				targetPath := filepath.Join(filepath.Dir(path), target)
				relativeTarget, err := filepath.Rel(root, targetPath)
				if err != nil {
					return err
				}
				if relativeTarget == ".." || strings.HasPrefix(filepath.ToSlash(relativeTarget), "../") {
					problems = append(problems, fmt.Errorf("%s: document target is outside the repository: %s", relative, target))
					continue
				}
				if _, err := os.Stat(targetPath); err != nil {
					problems = append(problems, fmt.Errorf("%s: document target %s: %w", relative, target, err))
				}
			}
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_local_test.go") {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		formatted, err := format.Source(content)
		if err != nil {
			return fmt.Errorf("%s: %w", relative, err)
		}
		if !bytes.Equal(content, formatted) {
			problems = append(problems, fmt.Errorf("%s: run gofmt", relative))
		}
		directory := filepath.ToSlash(filepath.Dir(relative))
		if directory == "." {
			problems = append(problems, fmt.Errorf("%s: move Go source into its owning package", relative))
		}
		file, err := parser.ParseFile(positions, path, content, parser.ParseComments)
		if err != nil {
			return err
		}
		for _, spec := range file.Imports {
			importPath, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return err
			}
			if importPath == modulePath {
				problems = append(problems, fmt.Errorf("%s: use %s/sdk/htmlrender for the rendering API", relative, modulePath))
			}
			if target, own := strings.CutPrefix(importPath, modulePath+"/"); own && !allowed(directory, target) {
				problems = append(problems, fmt.Errorf("%s: forbidden import %s -> %s; update ownership or ARCHITECTURE.md", relative, directory, target))
			}
		}
		if strings.HasSuffix(path, "_test.go") {
			return nil
		}
		packages[directory]++
		if file.Doc != nil {
			documents[directory]++
			prefix := "Package " + file.Name.Name + " "
			if file.Name.Name == "main" {
				prefix = filepath.Base(directory) + " "
			}
			if !strings.HasPrefix(file.Doc.Text(), prefix) {
				problems = append(problems, fmt.Errorf("%s: package documentation must begin with %q", relative, prefix))
			}
		}
		for _, declaration := range file.Decls {
			switch declaration := declaration.(type) {
			case *ast.FuncDecl:
				problems = append(problems, declarationComment(relative, declaration.Name, declaration.Doc)...)
			case *ast.GenDecl:
				for _, spec := range declaration.Specs {
					comment := declaration.Doc
					switch spec := spec.(type) {
					case *ast.TypeSpec:
						if spec.Doc != nil {
							comment = spec.Doc
						}
						problems = append(problems, declarationComment(relative, spec.Name, comment)...)
						if methods, ok := spec.Type.(*ast.InterfaceType); ok {
							for _, method := range methods.Methods.List {
								for _, name := range method.Names {
									problems = append(problems, declarationComment(relative, name, method.Doc)...)
								}
							}
						}
					case *ast.ValueSpec:
						if spec.Doc != nil {
							comment = spec.Doc
						}
						for _, name := range spec.Names {
							problems = append(problems, declarationComment(relative, name, comment)...)
						}
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for name := range packages {
		if documents[name] != 1 {
			problems = append(problems, fmt.Errorf("%s: expected one package documentation block, found %d", name, documents[name]))
		}
	}
	return errors.Join(problems...)
}

func allowed(source, target string) bool {
	if strings.HasPrefix(source, "tests/") {
		return strings.HasPrefix(target, "sdk/") || strings.HasPrefix(target, "tests/")
	}
	for _, permitted := range dependencies[source] {
		if target == permitted {
			return true
		}
	}
	return false
}

func declarationComment(path string, name *ast.Ident, comment *ast.CommentGroup) []error {
	if !name.IsExported() {
		return nil
	}
	if comment == nil || !strings.HasPrefix(comment.Text(), name.Name+" ") {
		return []error{fmt.Errorf("%s: exported declaration %s needs a comment beginning with its identifier", path, name.Name)}
	}
	return nil
}
