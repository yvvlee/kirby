// Command stylecheck enforces the local rules that are not available in the
// public golangci-lint distribution. It deliberately skips generated and test
// files, matching the production-code scope of the reference lint policy.
package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

type diagnostic struct {
	position token.Position
	rule     string
	message  string
}

type checker struct {
	files       *token.FileSet
	diagnostics []diagnostic
}

func main() {
	check := &checker{files: token.NewFileSet()}
	if err := check.directory("."); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	for _, item := range check.diagnostics {
		fmt.Fprintf(os.Stderr, "%s: %s: %s\n", item.position, item.rule, item.message)
	}
	if len(check.diagnostics) > 0 {
		os.Exit(1)
	}
}

func (c *checker) directory(root string) error {
	return filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() && path != root && (strings.HasPrefix(entry.Name(), ".") || entry.Name() == "vendor" || entry.Name() == "testdata") {
			return filepath.SkipDir
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		return c.file(path, nil)
	})
}

func (c *checker) file(path string, source any) error {
	file, err := parser.ParseFile(c.files, path, source, parser.ParseComments)
	if err != nil {
		return err
	}
	if ast.IsGenerated(file) {
		return nil
	}
	ast.Inspect(file, c.node)
	return nil
}

func (c *checker) add(node ast.Node, rule, message string) {
	c.diagnostics = append(c.diagnostics, diagnostic{
		position: c.files.Position(node.Pos()),
		rule:     rule,
		message:  message,
	})
}

func (c *checker) node(node ast.Node) bool {
	switch value := node.(type) {
	case *ast.CompositeLit:
		c.fields(value)
	case *ast.StructType:
		c.structFields(value)
	case *ast.GenDecl:
		if value.Tok == token.CONST {
			c.constDecl(value)
		}
	}
	return true
}

func (c *checker) constDecl(decl *ast.GenDecl) {
	for _, spec := range decl.Specs {
		valueSpec, ok := spec.(*ast.ValueSpec)
		if !ok {
			continue
		}
		for _, expr := range valueSpec.Values {
			ast.Inspect(expr, func(n ast.Node) bool {
				if ident, ok := n.(*ast.Ident); ok && ident.Name == "iota" {
					c.add(ident, "noiota", "use explicit constant values")
				}
				return true
			})
		}
	}
}

func (c *checker) fields(value *ast.CompositeLit) {
	if len(value.Elts) < 2 {
		return
	}
	previous := -1
	for _, element := range value.Elts {
		if _, ok := element.(*ast.KeyValueExpr); !ok {
			continue
		}
		line := c.files.Position(element.Pos()).Line
		if line == previous {
			c.add(element, "fieldlines", "put each keyed field on its own line")
		}
		previous = line
	}
}

func (c *checker) structFields(value *ast.StructType) {
	for _, field := range value.Fields.List {
		if len(field.Names) > 1 {
			c.add(field, "fieldlines", "declare each struct field separately")
		}
	}
}
