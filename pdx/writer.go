package pdx

import "strings"

func quoteIfNeeded(s string) string {
	if s == "" {
		return `""`
	}
	if strings.ContainsAny(s, " \t\n{}=#\"") || strings.ContainsRune(s, ' ') {
		return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
	}
	return s
}

// Write renders nodes as Paradox script with the given starting indent (tabs).
func Write(nodes []*Node, indent int) string {
	var sb strings.Builder
	writeNodes(&sb, nodes, indent)
	return sb.String()
}

func writeNodes(sb *strings.Builder, nodes []*Node, indent int) {
	tabs := strings.Repeat("\t", indent)
	for _, n := range nodes {
		sb.WriteString(tabs)
		writeNode(sb, n, indent)
		sb.WriteString("\n")
	}
}

func writeNode(sb *strings.Builder, n *Node, indent int) {
	if n.Key != "" {
		sb.WriteString(n.Key)
		op := n.Op
		if op == "" {
			op = "="
		}
		sb.WriteString(" " + op + " ")
	}
	if !n.IsBlock {
		sb.WriteString(quoteIfNeeded(n.Value))
		return
	}
	if n.Value != "" {
		sb.WriteString(n.Value + " ")
	}
	// short lists of scalars on one line
	simple := len(n.Children) <= 12
	for _, c := range n.Children {
		if c.IsBlock || c.Key != "" {
			simple = false
			break
		}
	}
	if simple {
		sb.WriteString("{")
		for _, c := range n.Children {
			sb.WriteString(" " + quoteIfNeeded(c.Value))
		}
		sb.WriteString(" }")
		return
	}
	sb.WriteString("{\n")
	writeNodes(sb, n.Children, indent+1)
	sb.WriteString(strings.Repeat("\t", indent) + "}")
}
