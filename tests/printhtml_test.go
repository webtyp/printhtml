package printhtml_test

import (
	"strings"
	"testing"

	"webtyp.com/document"
	"webtyp.com/document/conformance"
	"webtyp.com/printhtml"
)

func TestPrintHTMLEngineConformance(t *testing.T) {
	conformance.Run(t, conformance.Factory{
		New: func(t *testing.T) document.Engine {
			return printhtml.NewEngine()
		},
		Supports: []document.Requirement{
			{Keeps: document.PrintOnly, Paper: document.Roll80mm},
			{Keeps: document.PrintOnly, Paper: document.Letter},
			{Keeps: document.PrintOnly, Paper: document.A4},
		},
		Format: document.FormatHTML,
	})
}

func TestRoll80mmPageRuleAndEscaping(t *testing.T) {
	out, err := printhtml.RenderBytes(&document.Doc{
		Keeps: document.PrintOnly,
		Paper: document.Roll80mm,
		Blocks: []document.Block{
			{Kind: document.BlockKindH1, Text: "Voucher <script>alert(1)</script>", Align: document.AlignCenter},
			{Kind: document.BlockKindSeparator},
		},
	})
	if err != nil {
		t.Fatalf("RenderBytes failed: %v", err)
	}
	html := string(out)
	if !strings.Contains(html, "@page{size:80mm auto;") {
		t.Fatalf("missing 80mm @page rule: %s", html)
	}
	if strings.Contains(html, "<script>") {
		t.Fatalf("unescaped HTML in output: %s", html)
	}
	if !strings.Contains(html, "&lt;script&gt;") {
		t.Fatalf("expected escaped script text: %s", html)
	}
}
