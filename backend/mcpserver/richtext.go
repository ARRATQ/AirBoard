package mcpserver

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
)

// Les articles et les événements sont enregistrés au format de l'éditeur (JSON Tiptap). Les
// assistants écrivent et lisent du Markdown : ce fichier convertit dans les deux sens.

type rtMark struct {
	Type  string         `json:"type"`
	Attrs map[string]any `json:"attrs,omitempty"`
}

type rtNode struct {
	Type    string         `json:"type"`
	Attrs   map[string]any `json:"attrs,omitempty"`
	Content []rtNode       `json:"content,omitempty"`
	Marks   []rtMark       `json:"marks,omitempty"`
	Text    string         `json:"text,omitempty"`
}

var markdown = goldmark.New(goldmark.WithExtensions(extension.Table, extension.Strikethrough, extension.Linkify))

// markdownToRichText convertit du Markdown au format de l'éditeur ("" reste "").
func markdownToRichText(src string) (string, error) {
	if strings.TrimSpace(src) == "" {
		return "", nil
	}
	source := []byte(src)
	c := mdConverter{source: source}
	blocks := c.blocks(markdown.Parser().Parse(text.NewReader(source)))
	if len(blocks) == 0 {
		return "", nil
	}
	raw, err := json.Marshal(rtNode{Type: "doc", Content: blocks})
	return string(raw), err
}

type mdConverter struct{ source []byte }

func (c mdConverter) blocks(parent ast.Node) []rtNode {
	var out []rtNode
	for n := parent.FirstChild(); n != nil; n = n.NextSibling() {
		switch n := n.(type) {
		case *ast.Heading:
			out = append(out, c.textBlocks(n, "heading", map[string]any{"level": n.Level})...)
		case *ast.Paragraph, *ast.TextBlock:
			out = append(out, c.textBlocks(n, "paragraph", nil)...)
		case *ast.ThematicBreak:
			out = append(out, rtNode{Type: "horizontalRule"})
		case *ast.Blockquote:
			out = append(out, rtNode{Type: "blockquote", Content: atLeastParagraph(c.blocks(n))})
		case *ast.FencedCodeBlock:
			out = append(out, codeBlock(string(n.Language(c.source)), c.lines(n)))
		case *ast.CodeBlock:
			out = append(out, codeBlock("", c.lines(n)))
		case *ast.HTMLBlock:
			// Le HTML n'est pas interprété : il apparaît comme du texte
			if s := strings.TrimSpace(c.lines(n)); s != "" {
				out = append(out, rtNode{Type: "paragraph", Content: []rtNode{{Type: "text", Text: s}}})
			}
		case *ast.List:
			out = append(out, c.list(n))
		case *east.Table:
			out = append(out, c.table(n))
		}
	}
	return out
}

func (c mdConverter) lines(n ast.Node) string {
	var b strings.Builder
	for i := 0; i < n.Lines().Len(); i++ {
		line := n.Lines().At(i)
		b.Write(line.Value(c.source))
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func codeBlock(language, code string) rtNode {
	node := rtNode{Type: "codeBlock"}
	if language != "" {
		node.Attrs = map[string]any{"language": language}
	}
	if code != "" {
		node.Content = []rtNode{{Type: "text", Text: code}}
	}
	return node
}

func (c mdConverter) list(n *ast.List) rtNode {
	node := rtNode{Type: "bulletList"}
	if n.IsOrdered() {
		node = rtNode{Type: "orderedList", Attrs: map[string]any{"start": n.Start}}
	}
	for item := n.FirstChild(); item != nil; item = item.NextSibling() {
		node.Content = append(node.Content, rtNode{Type: "listItem", Content: atLeastParagraph(c.blocks(item))})
	}
	return node
}

func (c mdConverter) table(n *east.Table) rtNode {
	table := rtNode{Type: "table"}
	for row := n.FirstChild(); row != nil; row = row.NextSibling() {
		cellType := "tableCell"
		if _, ok := row.(*east.TableHeader); ok {
			cellType = "tableHeader"
		}
		r := rtNode{Type: "tableRow"}
		for cell := row.FirstChild(); cell != nil; cell = cell.NextSibling() {
			r.Content = append(r.Content, rtNode{Type: cellType, Content: atLeastParagraph(c.textBlocks(cell, "paragraph", nil))})
		}
		table.Content = append(table.Content, r)
	}
	return table
}

// atLeastParagraph : l'éditeur exige que ces blocs commencent par un paragraphe.
func atLeastParagraph(blocks []rtNode) []rtNode {
	if len(blocks) == 0 || blocks[0].Type != "paragraph" {
		return append([]rtNode{{Type: "paragraph"}}, blocks...)
	}
	return blocks
}

// textBlocks convertit un bloc de texte. Une image est un bloc dans l'éditeur : elle coupe le
// texte qui l'entoure en deux.
func (c mdConverter) textBlocks(n ast.Node, blockType string, attrs map[string]any) []rtNode {
	var out, current []rtNode
	flush := func() {
		if len(current) > 0 {
			out = append(out, rtNode{Type: blockType, Attrs: attrs, Content: current})
			current = nil
		}
	}
	for _, inline := range c.inlines(n, nil) {
		if inline.Type == "image" {
			flush()
			out = append(out, inline)
			continue
		}
		current = append(current, inline)
	}
	flush()
	return out
}

func (c mdConverter) inlines(parent ast.Node, marks []rtMark) []rtNode {
	var out []rtNode
	addText := func(s string, marks []rtMark) {
		if s != "" {
			out = append(out, rtNode{Type: "text", Text: s, Marks: marks})
		}
	}
	with := func(m rtMark) []rtMark { return append(append([]rtMark{}, marks...), m) }

	for n := parent.FirstChild(); n != nil; n = n.NextSibling() {
		switch n := n.(type) {
		case *ast.Text:
			s := string(n.Value(c.source))
			if !n.IsRaw() {
				s = unescapeMarkdown(s)
			}
			if n.SoftLineBreak() {
				s += " "
			}
			addText(s, marks)
			if n.HardLineBreak() {
				out = append(out, rtNode{Type: "hardBreak"})
			}
		case *ast.String:
			addText(string(n.Value), marks)
		case *ast.CodeSpan:
			var b strings.Builder
			for t := n.FirstChild(); t != nil; t = t.NextSibling() {
				if t, ok := t.(*ast.Text); ok {
					b.Write(t.Value(c.source))
				}
			}
			// Dans l'éditeur, le code exclut toute autre mise en forme
			addText(b.String(), []rtMark{{Type: "code"}})
		case *ast.Emphasis:
			mark := rtMark{Type: "italic"}
			if n.Level == 2 {
				mark.Type = "bold"
			}
			out = append(out, c.inlines(n, with(mark))...)
		case *east.Strikethrough:
			out = append(out, c.inlines(n, with(rtMark{Type: "strike"}))...)
		case *ast.Link:
			out = append(out, c.inlines(n, linkMarks(marks, string(n.Destination)))...)
		case *ast.AutoLink:
			target := string(n.URL(c.source))
			label := string(n.Label(c.source))
			if n.AutoLinkType == ast.AutoLinkEmail && !strings.HasPrefix(target, "mailto:") {
				target = "mailto:" + target
			} else if strings.HasPrefix(target, "www.") {
				target = "https://" + target
			}
			addText(label, linkMarks(marks, target))
		case *ast.Image:
			var alt strings.Builder
			for _, t := range c.inlines(n, nil) {
				alt.WriteString(t.Text)
			}
			if src := string(n.Destination); safeMediaURL(src) {
				out = append(out, rtNode{Type: "image", Attrs: map[string]any{"src": src, "alt": alt.String()}})
			} else {
				addText(alt.String(), marks)
			}
		case *ast.RawHTML:
			var b strings.Builder
			for i := 0; i < n.Segments.Len(); i++ {
				seg := n.Segments.At(i)
				b.Write(seg.Value(c.source))
			}
			if tag := strings.ToLower(strings.ReplaceAll(b.String(), " ", "")); tag == "<br>" || tag == "<br/>" {
				out = append(out, rtNode{Type: "hardBreak"})
			} else {
				addText(b.String(), marks)
			}
		}
	}
	return out
}

// linkMarks ajoute un lien aux mises en forme ; un lien d'un schéma inattendu reste du texte.
func linkMarks(marks []rtMark, target string) []rtMark {
	u, err := url.Parse(target)
	if err != nil {
		return marks
	}
	switch u.Scheme {
	case "http", "https", "mailto", "tel":
	case "":
		if !strings.HasPrefix(target, "/") || strings.HasPrefix(target, "//") {
			return marks
		}
	default:
		return marks
	}
	return append(append([]rtMark{}, marks...), rtMark{Type: "link", Attrs: map[string]any{"href": target}})
}

// safeMediaURL : image en ligne (http, https) ou déjà déposée dans AirBoard (/uploads/…).
func safeMediaURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	return ((u.Scheme == "https" || u.Scheme == "http") && u.Host != "") ||
		(u.Scheme == "" && u.Host == "" && strings.HasPrefix(u.Path, "/uploads/"))
}

const markdownPunctuation = "!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~"

// unescapeMarkdown retire les échappements (« \* ») ; goldmark les laisse au rendu HTML.
func unescapeMarkdown(s string) string {
	if !strings.Contains(s, "\\") && !strings.Contains(s, "&") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) && strings.IndexByte(markdownPunctuation, s[i+1]) >= 0 {
			i++
		}
		b.WriteByte(s[i])
	}
	return entities.Replace(b.String())
}

var entities = strings.NewReplacer("&nbsp;", "\u00a0", "&lt;", "<", "&gt;", ">", "&quot;", `"`, "&#39;", "'", "&amp;", "&")

// richTextToMarkdown relit un contenu de l'éditeur. Un ancien contenu en texte simple est
// renvoyé tel quel. Ce que Markdown n'a pas (couleurs, alignement, encadrés) est aplati.
func richTextToMarkdown(raw string) string {
	var doc rtNode
	if json.Unmarshal([]byte(raw), &doc) != nil || doc.Type != "doc" {
		return raw
	}
	return strings.TrimSpace(mdBlocks(doc.Content))
}

func mdBlocks(nodes []rtNode) string {
	parts := make([]string, 0, len(nodes))
	for _, n := range nodes {
		if s := mdBlock(n); s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, "\n\n")
}

func attrInt(n rtNode, key string, fallback int) int {
	if v, ok := n.Attrs[key].(float64); ok {
		return int(v)
	}
	return fallback
}

func attrString(n rtNode, key string) string {
	v, _ := n.Attrs[key].(string)
	return v
}

func mdBlock(n rtNode) string {
	switch n.Type {
	case "heading":
		return strings.Repeat("#", min(max(attrInt(n, "level", 1), 1), 6)) + " " + mdInlines(n.Content)
	case "horizontalRule":
		return "---"
	case "blockquote", "callout":
		return prefixLines(mdBlocks(n.Content), "> ", "> ")
	case "codeBlock":
		var code strings.Builder
		for _, t := range n.Content {
			code.WriteString(t.Text)
		}
		fence := "```"
		for strings.Contains(code.String(), fence) {
			fence += "`"
		}
		return fence + attrString(n, "language") + "\n" + code.String() + "\n" + fence
	case "bulletList", "orderedList":
		items := make([]string, len(n.Content))
		start := attrInt(n, "start", 1)
		for i, item := range n.Content {
			bullet := "- "
			if n.Type == "orderedList" {
				bullet = fmt.Sprintf("%d. ", start+i)
			}
			items[i] = prefixLines(mdListItem(item.Content), bullet, strings.Repeat(" ", len(bullet)))
		}
		return strings.Join(items, "\n")
	case "table":
		return mdTable(n)
	case "image":
		return "![" + attrString(n, "alt") + "](" + attrString(n, "src") + ")"
	case "videoEmbed":
		if src := attrString(n, "src"); src != "" {
			return "<" + src + ">"
		}
		return ""
	}
	return mdInlines(n.Content)
}

// mdListItem colle une sous-liste à son texte : une ligne vide espacerait toute la liste.
func mdListItem(nodes []rtNode) string {
	if len(nodes) == 2 && (nodes[1].Type == "bulletList" || nodes[1].Type == "orderedList") {
		return mdBlock(nodes[0]) + "\n" + mdBlock(nodes[1])
	}
	return mdBlocks(nodes)
}

func prefixLines(s, first, rest string) string {
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		switch {
		case i == 0:
			lines[i] = first + line
		case line != "" || strings.TrimSpace(rest) != "":
			lines[i] = strings.TrimRight(rest+line, " ")
		}
	}
	return strings.Join(lines, "\n")
}

func mdTable(n rtNode) string {
	var lines []string
	for i, row := range n.Content {
		cells := make([]string, len(row.Content))
		for j, cell := range row.Content {
			flat := strings.ReplaceAll(mdBlocks(cell.Content), "|", "\\|")
			cells[j] = strings.Join(strings.Fields(flat), " ")
		}
		lines = append(lines, "| "+strings.Join(cells, " | ")+" |")
		if i == 0 {
			lines = append(lines, "|"+strings.Repeat(" --- |", len(cells)))
		}
	}
	return strings.Join(lines, "\n")
}

var markdownEscaper = strings.NewReplacer(`\`, `\\`, "*", `\*`, "_", `\_`, "`", "\\`", "[", `\[`, "]", `\]`, "<", `\<`, "~", `\~`)

func mdInlines(nodes []rtNode) string {
	var b strings.Builder
	for _, n := range nodes {
		if n.Type == "hardBreak" {
			b.WriteString("  \n")
			continue
		}
		s := n.Text
		if s == "" {
			continue
		}
		wrap, link, code := "", "", false
		for _, m := range n.Marks {
			switch m.Type {
			case "bold":
				wrap += "**"
			case "italic":
				wrap += "*"
			case "strike":
				wrap += "~~"
			case "code":
				code = true
			case "link":
				link, _ = m.Attrs["href"].(string)
			}
		}
		if code {
			s = "`" + s + "`"
		} else {
			s = markdownEscaper.Replace(s)
		}
		if wrap != "" {
			// Les espaces restent hors des marques : « ** gras** » n'est pas du gras
			core := strings.TrimSpace(s)
			if core != "" {
				start := strings.Index(s, core)
				s = s[:start] + wrap + core + reverseMarks(wrap) + s[start+len(core):]
			}
		}
		if link != "" {
			s = "[" + s + "](" + link + ")"
		}
		b.WriteString(s)
	}
	return b.String()
}

// reverseMarks ferme les marques dans l'ordre inverse de leur ouverture.
func reverseMarks(s string) string {
	r := []byte(s)
	for i, j := 0, len(r)-1; i < j; i, j = i+1, j-1 {
		r[i], r[j] = r[j], r[i]
	}
	return string(r)
}
