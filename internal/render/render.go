// Package render turns an inventory into inventory.json, OPERATIONS.md and
// a Mermaid diagram. Renderers only read the inventory.
package render

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/gaurangomkar/sremap/internal/inventory"
)

// Options control rendering.
type Options struct {
	// LinkBase is the URL prefix for citations, e.g.
	// https://github.com/org/repo/blob/<sha>. When empty it is built from
	// the inventory's RepoURL and Commit if both are known, otherwise
	// citations are plain file:line text.
	LinkBase string
	// Runbook replaces the generated runbook sections, e.g. with a version
	// polished by an LLM. Nil means use Runbook(inv).
	Runbook []Section
}

// JSON writes the inventory as indented JSON.
func JSON(w io.Writer, inv *inventory.Inventory) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(inv)
}

func linkBase(inv *inventory.Inventory, opt Options) string {
	if opt.LinkBase != "" {
		return strings.TrimSuffix(opt.LinkBase, "/")
	}
	if inv.RepoURL != "" && inv.Commit != "" {
		return inv.RepoURL + "/blob/" + inv.Commit
	}
	return ""
}

// cite formats a location as a markdown link when a base is known.
func cite(base string, l inventory.Location) string {
	if base == "" {
		return "`" + l.String() + "`"
	}
	return fmt.Sprintf("[%s](%s/%s#L%d)", l.String(), base, l.File, l.Line)
}

// cites lists up to max locations and says how many more there are.
func cites(base string, ls []inventory.Location, max int) string {
	var parts []string
	for i, l := range ls {
		if i == max {
			parts = append(parts, fmt.Sprintf("and %d more", len(ls)-max))
			break
		}
		parts = append(parts, cite(base, l))
	}
	return strings.Join(parts, ", ")
}

// cell makes text safe for a markdown table cell.
func cell(s string) string {
	s = strings.ReplaceAll(s, "|", `\|`)
	s = strings.ReplaceAll(s, "\n", " ")
	return s
}

// code wraps a value in backticks for a table cell, or returns a dash.
func code(s string) string {
	if s == "" {
		return "-"
	}
	s = strings.ReplaceAll(s, "`", "'")
	return "`" + cell(s) + "`"
}

func shortSHA(s string) string {
	if len(s) > 12 {
		return s[:12]
	}
	return s
}
