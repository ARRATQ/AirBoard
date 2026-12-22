package mcpserver

import (
	"encoding/json"
	"strings"
	"testing"
)

func convert(t *testing.T, md string) rtNode {
	t.Helper()
	raw, err := markdownToRichText(md)
	if err != nil {
		t.Fatal(err)
	}
	var doc rtNode
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		t.Fatalf("%q : %v", raw, err)
	}
	return doc
}

// Lire puis réécrire un article ne doit pas l'abîmer.
func TestMarkdownRoundTrip(t *testing.T) {
	for name, md := range map[string]string{
		"titres et texte": "# Titre\n\nUn *mot* en **gras**, ~~barré~~ et `code`.",
		"lien":            "Voir [le site](https://example.org/a?b=c).",
		"listes":          "- un\n- deux\n  - deux bis\n\n3. trois\n4. quatre",
		"citation":        "> Première ligne\n>\n> Seconde",
		"code":            "```go\nfunc main() {}\n\n// fin\n```",
		"tableau":         "| A | B |\n| --- | --- |\n| 1 | **2** |",
		"image":           "Avant\n\n![Légende](https://example.org/i.png)\n\nAprès",
		"séparateur":      "a\n\n---\n\nb",
		"échappements":    `5 \* 3 \_x\_ \[y\]`,
		"arabe":           "## مرحبا\n\nنص **مهم**",
	} {
		t.Run(name, func(t *testing.T) {
			raw, err := markdownToRichText(md)
			if err != nil {
				t.Fatal(err)
			}
			if got := richTextToMarkdown(raw); got != md {
				t.Errorf("obtenu :\n%s\nattendu :\n%s", got, md)
			}
		})
	}
}

func TestMarkdownBecomesValidEditorContent(t *testing.T) {
	// L'éditeur refuse un texte vide, et une image à l'intérieur d'un paragraphe
	var walk func(parent string, n rtNode)
	walk = func(parent string, n rtNode) {
		if n.Type == "text" && n.Text == "" {
			t.Errorf("texte vide dans %s", parent)
		}
		if n.Type == "image" && parent == "paragraph" {
			t.Error("image dans un paragraphe")
		}
		if n.Type == "listItem" && (len(n.Content) == 0 || n.Content[0].Type != "paragraph") {
			t.Error("un élément de liste doit commencer par un paragraphe")
		}
		for _, c := range n.Content {
			walk(n.Type, c)
		}
	}
	walk("", convert(t, "Texte ![a](https://e.org/a.png) suite\n\n- # titre\n-\n\n| a |\n|---|\n|  |\n\n<b>x</b>\n"))
}

func TestMarkdownDropsUnsafeTargets(t *testing.T) {
	raw, _ := markdownToRichText("[a](javascript:alert(1)) [b](//evil.example/x) ![c](javascript:alert(1)) ![d](data:text/html,x)\n\n<script>alert(1)</script>")
	for _, bad := range []string{`"link"`, `"image"`, `"href"`, `"src"`} {
		if strings.Contains(raw, bad) {
			t.Errorf("%s présent dans %s", bad, raw)
		}
	}
}

func TestPlainTextContentIsReturnedAsIs(t *testing.T) {
	for _, s := range []string{"", "Ancien texte *simple*", `{"a":1}`} {
		if got := richTextToMarkdown(s); got != s {
			t.Errorf("%q devient %q", s, got)
		}
	}
}
