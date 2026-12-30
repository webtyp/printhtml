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

func TestTableWidthBecomesGeneratedClass(t *testing.T) {
	out, err := printhtml.RenderBytes(&document.Doc{
		Keeps: document.PrintOnly,
		Paper: document.Roll80mm,
		Blocks: []document.Block{{
			Kind: document.BlockKindTable,
			Cols: []document.TableCol{{Width: "36%"}, {Width: "36%"}, {Width: "25.5mm"}},
			Rows: []document.TableRow{{Cells: []document.TableCell{{Text: "a"}, {Text: "b"}, {Text: "c"}}}},
		}},
	})
	if err != nil {
		t.Fatalf("RenderBytes failed: %v", err)
	}
	html := string(out)
	if strings.Count(html, ".w-36p{width:36%}") != 1 {
		t.Fatalf("want one rule .w-36p for two equal columns: %s", html)
	}
	if !strings.Contains(html, ".w-25_5mm{width:25.5mm}") {
		t.Fatalf("missing rule for 25.5mm column: %s", html)
	}
}

func TestTableWidthThatIsNotPercentOrMillimetresIsRejected(t *testing.T) {
	_, err := printhtml.RenderBytes(&document.Doc{
		Keeps: document.PrintOnly,
		Paper: document.Roll80mm,
		Blocks: []document.Block{{
			Kind: document.BlockKindTable,
			Cols: []document.TableCol{{Width: "1px;background:red"}},
		}},
	})
	if err == nil {
		t.Fatal("want an error for a width that is not % or mm")
	}
}

func TestPictureTheDocumentCarriesIsWrittenInline(t *testing.T) {
	out, err := printhtml.RenderBytes(&document.Doc{
		Keeps:       document.PrintOnly,
		Paper:       document.Roll80mm,
		HeaderImage: "logo.svg",
		HeaderRight: "Clinic",
		Files:       []document.DocFile{{Path: "logo.svg", Data: []byte("<svg/>")}},
	})
	if err != nil {
		t.Fatalf("RenderBytes failed: %v", err)
	}
	if !strings.Contains(string(out), "src=\"data:image/svg+xml;base64,PHN2Zy8+\"") {
		t.Fatalf("logo not inline: %s", out)
	}
}

func TestPictureOfUnknownTypeIsRejected(t *testing.T) {
	_, err := printhtml.RenderBytes(&document.Doc{
		Keeps:       document.PrintOnly,
		Paper:       document.Roll80mm,
		HeaderImage: "logo.bmp",
		Files:       []document.DocFile{{Path: "logo.bmp", Data: []byte("x")}},
	})
	if err == nil {
		t.Fatal("want an error for a picture type the engine cannot name")
	}
}

func TestLetterPageRuleAndChartCSS(t *testing.T) {
	out, err := printhtml.RenderBytes(&document.Doc{
		Keeps: document.PrintOnly,
		Paper: document.Letter,
		Blocks: []document.Block{
			{Kind: document.BlockKindH1, Text: "Summary", Align: document.AlignCenter},
			{Kind: document.BlockKindChart, Text: "Top", ChartKind: document.ChartHorizontalBars, ChartItems: []document.ChartItem{
				{Label: "General", Value: 80, Detail: "80"},
			}},
		},
	})
	if err != nil {
		t.Fatalf("RenderBytes Letter failed: %v", err)
	}
	html := string(out)
	if !strings.Contains(html, "@page{size:letter;") {
		t.Fatalf("missing letter @page rule: %s", html)
	}
	if strings.Contains(html, "style=") {
		t.Fatalf("inline style attribute violates strict CSP: %s", html)
	}
	if !strings.Contains(html, "<svg class=\"doc-chart-bar\"") || !strings.Contains(html, "<rect class=\"doc-chart-fg\" x=\"0\" y=\"0\" width=\"100\"") {
		t.Fatalf("expected inline vector SVG chart bars so printing works without background graphics: %s", html)
	}
}
