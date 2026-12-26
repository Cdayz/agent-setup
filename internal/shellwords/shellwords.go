// Package shellwords parses shell command lines into tokens with a real
// shell parser (mvdan.cc/sh). Quote handling, operators, and expansions
// follow real shell semantics; expansions are preserved as their source
// text since they cannot be resolved statically.
package shellwords

import (
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// Split parses command and returns the tokens of the whole line: words of
// every command (unquoted, expansions kept as source text) and operator
// symbols (|, &&, ;) as their own tokens. ok is false when the line does
// not parse as shell — callers must not rewrite what they cannot parse.
func Split(command string) ([]string, bool) {
	parser := syntax.NewParser()
	prog, err := parser.Parse(strings.NewReader(command), "")
	if err != nil {
		return nil, false
	}
	var out []string
	for _, stmt := range prog.Stmts {
		collect(stmt, command, &out)
	}
	return out, true
}

func collect(n syntax.Node, src string, out *[]string) {
	switch node := n.(type) {
	case *syntax.Stmt:
		if node.Cmd != nil {
			collect(node.Cmd, src, out)
		}
	case *syntax.BinaryCmd:
		collect(node.X, src, out)
		*out = append(*out, node.Op.String())
		collect(node.Y, src, out)
	case *syntax.CallExpr:
		for _, w := range node.Args {
			*out = append(*out, wordText(w, src))
		}
	case *syntax.Subshell:
		for _, s := range node.Stmts {
			collect(s, src, out)
		}
	case *syntax.Block:
		for _, s := range node.Stmts {
			collect(s, src, out)
		}
	case *syntax.IfClause:
		for _, s := range node.Cond {
			collect(s, src, out)
		}
		for _, s := range node.Then {
			collect(s, src, out)
		}
		if node.Else != nil {
			collect(node.Else, src, out)
		}
	case *syntax.ForClause:
		if node.Loop != nil {
			collect(node.Loop, src, out)
		}
		for _, s := range node.Do {
			collect(s, src, out)
		}
	case *syntax.WhileClause:
		for _, s := range node.Cond {
			collect(s, src, out)
		}
		for _, s := range node.Do {
			collect(s, src, out)
		}
	case *syntax.WordIter:
		if node.Name != nil {
			*out = append(*out, node.Name.Value)
		}
		for _, w := range node.Items {
			*out = append(*out, wordText(w, src))
		}
	case *syntax.Word:
		*out = append(*out, wordText(node, src))
	default:
		*out = append(*out, sliceSrc(n, src))
	}
}

func wordText(w *syntax.Word, src string) string {
	var b strings.Builder
	for _, part := range w.Parts {
		writePart(&b, part, src)
	}
	return b.String()
}

func writePart(b *strings.Builder, part syntax.WordPart, src string) {
	switch node := part.(type) {
	case *syntax.Lit:
		b.WriteString(node.Value)
	case *syntax.SglQuoted:
		b.WriteString(node.Value)
	case *syntax.DblQuoted:
		for _, p := range node.Parts {
			writePart(b, p, src)
		}
	case *syntax.ParamExp:
		b.WriteString(sliceSrc(node, src))
	default:
		b.WriteString(sliceSrc(part, src))
	}
}

func sliceSrc(n syntax.Node, src string) string {
	start, end := int(n.Pos().Offset()), int(n.End().Offset())
	if start >= 0 && end >= start && end <= len(src) {
		return src[start:end]
	}
	return ""
}
