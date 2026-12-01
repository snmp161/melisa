package main

import (
	"bufio"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

type functionInfo struct {
	name       string
	start      int
	end        int
	complexity int
	coverage   float64
	score      float64
}

type statementRange struct {
	start, end int
	statements int
	count      int
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: go run ./scripts/crap <coverprofile>")
		os.Exit(2)
	}
	if err := run(os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(profilePath string) error {
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	moduleData, err := os.ReadFile("go.mod")
	if err != nil {
		return err
	}
	module := strings.TrimSpace(strings.TrimPrefix(strings.SplitN(string(moduleData), "\n", 2)[0], "module "))
	coverage, err := readCoverage(profilePath)
	if err != nil {
		return err
	}
	var functions []functionInfo
	for _, directory := range []string{"cmd", "internal"} {
		err := filepath.WalkDir(directory, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			return analyzeFile(path, module, root, coverage, &functions)
		})
		if err != nil {
			return err
		}
	}
	slices.SortFunc(functions, func(a, b functionInfo) int {
		if a.score != b.score {
			return int(b.score - a.score)
		}
		return strings.Compare(a.name, b.name)
	})
	fmt.Println("CRAP\tCC\tCoverage\tFunction")
	for i, function := range functions {
		if i == 30 {
			break
		}
		fmt.Printf("%.0f\t%d\t%.1f%%\t%s\n", function.score, function.complexity, function.coverage*100, function.name)
	}
	return nil
}

func analyzeFile(path, module, root string, coverage map[string][]statementRange, functions *[]functionInfo) error {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		return err
	}
	absolutePath, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	relative, err := filepath.Rel(root, absolutePath)
	if err != nil {
		return err
	}
	profileKey := module + "/" + filepath.ToSlash(relative)
	for _, declaration := range file.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if !ok {
			continue
		}
		info := functionInfo{
			name:       functionName(function, profileKey),
			start:      fset.Position(function.Pos()).Line,
			end:        fset.Position(function.End()).Line,
			complexity: complexity(function.Body),
		}
		var total, covered int
		for _, statement := range coverage[profileKey] {
			if statement.start >= info.start && statement.end <= info.end {
				total += statement.statements
				if statement.count > 0 {
					covered += statement.statements
				}
			}
		}
		if total > 0 {
			info.coverage = float64(covered) / float64(total)
		}
		remaining := 1 - info.coverage
		info.score = float64(info.complexity*info.complexity)*remaining*remaining*remaining + float64(info.complexity)
		*functions = append(*functions, info)
	}
	return nil
}

func functionName(function *ast.FuncDecl, path string) string {
	if function.Recv == nil || len(function.Recv.List) == 0 {
		return path + ":" + function.Name.Name
	}
	receiver := function.Recv.List[0].Type
	for {
		switch current := receiver.(type) {
		case *ast.ParenExpr:
			receiver = current.X
		case *ast.StarExpr:
			receiver = current.X
		default:
			return path + ":" + receiverName(receiver) + "." + function.Name.Name
		}
	}
}

func receiverName(expression ast.Expr) string {
	switch expression := expression.(type) {
	case *ast.Ident:
		return expression.Name
	case *ast.IndexExpr:
		return receiverName(expression.X)
	default:
		return "receiver"
	}
}

func complexity(body *ast.BlockStmt) int {
	complexity := 1
	ast.Inspect(body, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt, *ast.CaseClause, *ast.CommClause:
			complexity++
		case *ast.BinaryExpr:
			if node.Op == token.LAND || node.Op == token.LOR {
				complexity++
			}
		}
		return true
	})
	return complexity
}

func readCoverage(path string) (map[string][]statementRange, error) {
	// #nosec G304,G703 -- the coverage profile is an explicit CLI argument.
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	result := make(map[string][]statementRange)
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" || strings.HasPrefix(line, "mode:") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 3 {
			return nil, fmt.Errorf("invalid coverage line %q", line)
		}
		location := strings.LastIndex(fields[0], ":")
		if location < 0 {
			return nil, fmt.Errorf("invalid coverage location %q", fields[0])
		}
		path := fields[0][:location]
		bounds := strings.Split(fields[0][location+1:], ",")
		if len(bounds) != 2 {
			return nil, fmt.Errorf("invalid coverage range %q", fields[0])
		}
		start, err := strconv.Atoi(strings.Split(bounds[0], ".")[0])
		if err != nil {
			return nil, err
		}
		end, err := strconv.Atoi(strings.Split(bounds[1], ".")[0])
		if err != nil {
			return nil, err
		}
		statements, err := strconv.Atoi(fields[1])
		if err != nil {
			return nil, err
		}
		count, err := strconv.Atoi(fields[2])
		if err != nil {
			return nil, err
		}
		result[path] = append(result[path], statementRange{start: start, end: end, statements: statements, count: count})
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return result, nil
}
