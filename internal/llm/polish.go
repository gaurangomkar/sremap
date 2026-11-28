package llm

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/gaurangomkar/sremap/internal/render"
)

const systemPrompt = `You edit runbook sections for on-call engineers.
Rewrite the markdown you are given so it is clear and easy to follow at 3am.
Rules:
- Keep every markdown link and every inline code span exactly as written.
- Do not add facts, commands, numbers, file names or links that are not in the input.
- Do not remove a bullet that has a link.
- Plain wording. No em dashes, no exclamation marks, no emoji.
- Return only the rewritten markdown body, without the section title and without a code fence around it.`

var (
	linkRe = regexp.MustCompile(`\]\(([^)\s]+)\)`)
	locRe  = regexp.MustCompile(`[A-Za-z0-9_./-]+\.[A-Za-z0-9]+:[0-9]+`)
	codeRe = regexp.MustCompile("`[^`\n]+`")
)

// citations returns every link target and file:line reference in s.
func citations(s string) map[string]bool {
	out := map[string]bool{}
	for _, m := range linkRe.FindAllStringSubmatch(s, -1) {
		out[m[1]] = true
	}
	for _, m := range locRe.FindAllString(s, -1) {
		out[m] = true
	}
	return out
}

// check returns an error if out cites something in that was not in or drops
// a citation that was.
func check(in, out string) error {
	ci, co := citations(in), citations(out)
	for c := range co {
		if !ci[c] {
			return fmt.Errorf("added a citation not in the input: %s", c)
		}
	}
	for c := range ci {
		if !co[c] {
			return fmt.Errorf("dropped citation %s", c)
		}
	}
	inCode := map[string]bool{}
	for _, c := range codeRe.FindAllString(in, -1) {
		inCode[c] = true
	}
	for _, c := range codeRe.FindAllString(out, -1) {
		if !inCode[c] && !locRe.MatchString(c) {
			return fmt.Errorf("added code not in the input: %s", c)
		}
	}
	return nil
}

func clean(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "```") {
		s = strings.TrimPrefix(s, "```markdown")
		s = strings.TrimPrefix(s, "```md")
		s = strings.TrimPrefix(s, "```")
		s = strings.TrimSuffix(strings.TrimSpace(s), "```")
	}
	s = strings.ReplaceAll(s, " \u2014 ", ", ")
	s = strings.ReplaceAll(s, "\u2014", ", ")
	return strings.TrimSpace(s) + "\n"
}

// Polish asks p to rewrite each section. A section whose rewrite fails the
// citation check, or errors, keeps its original text and adds a warning.
func Polish(ctx context.Context, p Provider, sections []render.Section) ([]render.Section, []string) {
	out := make([]render.Section, len(sections))
	var warnings []string
	for i, s := range sections {
		out[i] = s
		user := fmt.Sprintf("Section: %s\n\n%s", s.Title, s.Body)
		got, err := p.Complete(ctx, systemPrompt, user)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("llm %s: section %q kept as generated: %v", p.Name(), s.Title, err))
			continue
		}
		got = clean(got)
		if err := check(s.Body, got); err != nil {
			warnings = append(warnings, fmt.Sprintf("llm %s: section %q kept as generated: %v", p.Name(), s.Title, err))
			continue
		}
		out[i].Body = got
	}
	return out, warnings
}
