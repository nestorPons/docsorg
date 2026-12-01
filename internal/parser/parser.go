// Package parser extracts structure from source code by language.
package parser

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
)

// Symbol is a structural element detected in a source file.
type Symbol struct {
	Name   string
	Kind   string // func, method, type, struct, interface, const, var
	Parent string // enclosing type for methods
	Line   int
	Detail string // signature or other detail
}

var byExt = map[string]string{
	".md":       "Markdown",
	".markdown": "Markdown",
	".go":       "Go",
	".js":       "JavaScript",
	".mjs":      "JavaScript",
	".cjs":      "JavaScript",
	".jsx":      "JavaScript",
	".ts":       "TypeScript",
	".tsx":      "TypeScript",
	".py":       "Python",
	".rb":       "Ruby",
	".rs":       "Rust",
	".java":     "Java",
	".c":        "C",
	".h":        "C",
	".cpp":      "C++",
	".hpp":      "C++",
	".cs":       "C#",
	".php":      "PHP",
	".sh":       "Shell",
	".bash":     "Shell",
	".zsh":      "Shell",
	".sql":      "SQL",
	".yaml":     "YAML",
	".yml":      "YAML",
	".json":     "JSON",
	".toml":     "TOML",
	".html":     "HTML",
	".css":      "CSS",
	".scss":     "CSS",
	".txt":      "Text",
}

// Language returns the language of a file by extension, or "".
func Language(path string) string {
	ext := strings.ToLower(filepath.Ext(path))
	return byExt[ext]
}

// Supported reports whether a dedicated analyzer exists for language.
func Supported(language string) bool {
	return language == "Go"
}

// Parse extracts symbols from a source file.
func Parse(path, language string) ([]Symbol, error) {
	switch language {
	case "Go":
		return parseGo(path)
	default:
		return nil, nil
	}
}

func parseGo(path string) ([]Symbol, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	var syms []Symbol
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			s := Symbol{
				Name:   d.Name.Name,
				Kind:   "func",
				Line:   fset.Position(d.Pos()).Line,
				Detail: funcSignature(d),
			}
			if d.Recv != nil && len(d.Recv.List) > 0 {
				s.Kind = "method"
				s.Parent = exprName(d.Recv.List[0].Type)
			}
			syms = append(syms, s)
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch sp := spec.(type) {
				case *ast.TypeSpec:
					kind := "type"
					switch sp.Type.(type) {
					case *ast.StructType:
						kind = "struct"
					case *ast.InterfaceType:
						kind = "interface"
					}
					syms = append(syms, Symbol{Name: sp.Name.Name, Kind: kind, Line: fset.Position(sp.Pos()).Line})
				case *ast.ValueSpec:
					kind := "var"
					if d.Tok == token.CONST {
						kind = "const"
					}
					for _, n := range sp.Names {
						syms = append(syms, Symbol{Name: n.Name, Kind: kind, Line: fset.Position(n.Pos()).Line})
					}
				}
			}
		}
	}
	return syms, nil
}

func exprName(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.Ident:
		return t.Name
	case *ast.StarExpr:
		return exprName(t.X)
	case *ast.SelectorExpr:
		return exprName(t.X) + "." + t.Sel.Name
	case *ast.IndexExpr:
		return exprName(t.X)
	case *ast.IndexListExpr:
		return exprName(t.X)
	}
	return ""
}

func funcSignature(d *ast.FuncDecl) string {
	var b strings.Builder
	b.WriteString("func")
	if d.Recv != nil && len(d.Recv.List) > 0 {
		b.WriteString(" (" + exprName(d.Recv.List[0].Type) + ")")
	}
	b.WriteString(" " + d.Name.Name + "(")
	for i, p := range d.Type.Params.List {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(fieldNames(p) + " " + typeString(p.Type))
	}
	b.WriteString(")")
	return b.String()
}

func fieldNames(f *ast.Field) string {
	if len(f.Names) == 0 {
		return ""
	}
	names := make([]string, len(f.Names))
	for i, n := range f.Names {
		names[i] = n.Name
	}
	return strings.Join(names, ", ")
}

func typeString(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.Ident:
		return t.Name
	case *ast.StarExpr:
		return "*" + typeString(t.X)
	case *ast.SelectorExpr:
		return typeString(t.X) + "." + t.Sel.Name
	case *ast.ArrayType:
		return "[]" + typeString(t.Elt)
	case *ast.MapType:
		return "map[" + typeString(t.Key) + "]" + typeString(t.Value)
	case *ast.InterfaceType:
		return "interface{}"
	case *ast.Ellipsis:
		return "..." + typeString(t.Elt)
	default:
		return fmt.Sprintf("%T", e)
	}
}
