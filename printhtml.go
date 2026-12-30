// Package printhtml implements webtyp.com/document.Engine by rendering declarative documents
// into self-contained HTML5 with @page CSS rules (80 mm thermal roll, Letter, or A4).
//
// Every rule lives in the one <style> element of <head>; the output never carries a style
// attribute, because the page shows it in a blob: iframe that inherits the app's
// Content-Security-Policy (style-src 'self'), which drops style attributes. The page applies
// that <style> through CSSOM (webtyp.com/dom Reference.FitFrame).
package printhtml

import (
	"encoding/base64"
	"strings"

	"webtyp.com/document"
	"webtyp.com/fmt"
)

// Engine renders document.Doc values into self-contained HTML5 documents ready for preview
// (components/mediaviewer) and printing.
type Engine struct{}

// NewEngine returns a document.Engine that renders PrintOnly documents to HTML with @page rules.
func NewEngine() *Engine {
	return &Engine{}
}

// Supports reports true for PrintOnly documents on any valid paper size (Roll80mm, Letter, A4).
func (*Engine) Supports(keeps document.Retention, paper document.Paper) bool {
	return keeps == document.PrintOnly && document.ValidPaper(paper)
}

// Render converts doc into UTF-8 HTML bytes and hands them to done.
func (e *Engine) Render(doc *document.Doc, done func(document.Rendered, error)) {
	data, err := RenderBytes(doc)
	if err != nil {
		done(document.Rendered{}, err)
		return
	}
	done(document.Rendered{Format: document.FormatHTML, Bytes: data}, nil)
}

// Class names shared by the markup and the stylesheet.
const (
	classBold         = "b"
	classItalic       = "i"
	classAlignCenter  = "al-c"
	classAlignRight   = "al-r"
	classAlignJustify = "al-j"
)

// generatedRules collects the rules for values only known while rendering (column widths,
// space heights, grid columns), once each, in the order they first appear.
type generatedRules struct {
	names []string
	css   strings.Builder
}

func (g *generatedRules) add(name, declarations string) string {
	for _, n := range g.names {
		if n == name {
			return name
		}
	}
	g.names = append(g.names, name)
	g.css.WriteString(".")
	g.css.WriteString(name)
	g.css.WriteString("{")
	g.css.WriteString(declarations)
	g.css.WriteString("}")
	return name
}

// RenderBytes renders doc into a standalone HTML5 document with @page rules.
func RenderBytes(doc *document.Doc) ([]byte, error) {
	if doc == nil {
		return nil, document.ErrInvalidDoc
	}
	var body strings.Builder
	var rules generatedRules
	body.WriteString("<main class=\"doc\">")

	if doc.HeaderImage != "" || doc.HeaderLeft != "" || doc.HeaderRight != "" {
		body.WriteString("<header class=\"doc-header\">")
		if doc.HeaderImage != "" {
			src, err := imageSource(doc, doc.HeaderImage)
			if err != nil {
				return nil, err
			}
			body.WriteString("<img class=\"doc-logo\" src=\"")
			writeEscaped(&body, src)
			body.WriteString("\" alt=\"\">")
		}
		if doc.HeaderLeft != "" {
			body.WriteString("<span class=\"doc-hleft\">")
			writeEscaped(&body, doc.HeaderLeft)
			body.WriteString("</span>")
		}
		if doc.HeaderRight != "" {
			body.WriteString("<span class=\"doc-hright\">")
			writeEscaped(&body, doc.HeaderRight)
			body.WriteString("</span>")
		}
		body.WriteString("</header>")
	}

	for i := range doc.Blocks {
		if err := renderBlock(&body, &rules, doc, &doc.Blocks[i]); err != nil {
			return nil, err
		}
	}

	if doc.FooterCenter != "" {
		body.WriteString("<footer class=\"doc-footer\">")
		writeEscaped(&body, doc.FooterCenter)
		body.WriteString("</footer>")
	}
	body.WriteString("</main>")

	var b strings.Builder
	b.WriteString("<!doctype html><html><head><meta charset=\"utf-8\"><meta name=\"viewport\" content=\"width=device-width,initial-scale=1\"><style>")
	b.WriteString(pageCSS(doc.Paper))
	b.WriteString(rules.css.String())
	b.WriteString("</style></head><body>")
	b.WriteString(body.String())
	b.WriteString("</body></html>")
	return []byte(b.String()), nil
}

// Shared rules of every paper: classes for bold/italic/alignment, the image grid and page breaks.
const commonCSS = ".b{font-weight:700}.i{font-style:italic}.al-c{text-align:center}.al-r{text-align:right}.al-j{text-align:justify}" +
	".img-grid{display:grid;gap:.4em;margin:.4em 0}.img-grid img{width:100%;height:auto;display:block}" +
	".page-break{page-break-before:always;break-before:page}" +
	"table{width:100%;border-collapse:collapse}td{vertical-align:top}"

func pageCSS(paper string) string {
	switch paper {
	case document.Roll80mm:
		return rollCSS
	case document.A4:
		return basePagedCSS("A4")
	default:
		return basePagedCSS("letter")
	}
}

// rollCSS: on screen the voucher fills the whole viewer with a crisp sans font that grows with it
// (reception reads it all day, never zooms); colours only tell parts apart. In print it becomes
// black on white, 72 mm wide, no backgrounds: a thermal printer prints it as is.
const rollCSS = "@page{size:80mm auto;margin:3mm}" +
	":root{color-scheme:light}" +
	"html,body{margin:0;background:#fff}" +
	"body{color:#1f1e26;font-family:system-ui,-apple-system,\"Segoe UI\",Roboto,sans-serif;font-size:clamp(14px,3vw,20px);line-height:1.4;-webkit-font-smoothing:antialiased}" +
	".doc{box-sizing:border-box;width:100%;padding:.9em 1.1em}" +
	".doc-header{display:flex;align-items:center;gap:.6em;padding-bottom:.45em;margin-bottom:.6em;border-bottom:2px solid #2a7fe0}" +
	".doc-logo{height:2.2em;width:auto}" +
	".doc-hleft,.doc-hright{font-weight:700;font-size:1.05em}" +
	"h1{font-size:1.1em;font-weight:800;letter-spacing:.04em;text-transform:uppercase;margin:.3em 0 .5em}" +
	"h2{font-size:1.05em;margin:.4em 0}h3{font-size:.95em;margin:.6em 0 .15em;color:#3d3b47}" +
	"p{margin:.15em 0}" +
	"hr{border:0;border-top:1px dashed #c9c7d4;margin:.6em 0}" +
	"table{margin:.2em 0}td{padding:.18em .6em .18em 0;font-weight:600}td.b{color:#5b5968;white-space:nowrap;width:1%}" +
	".doc-footer{margin-top:.8em;padding-top:.5em;border-top:1px dashed #c9c7d4;text-align:center;font-size:.78em;color:#6b697a}" +
	commonCSS +
	"@media print{" +
	"body{font-size:11.5px;color:#000}" +
	".doc{width:72mm;padding:0}" +
	"*{color:#000 !important;background:none !important;border-color:#000 !important;box-shadow:none !important}" +
	".doc-logo{filter:grayscale(1) contrast(1.4)}" +
	"}"

func basePagedCSS(size string) string {
	return "@page{size:" + size + ";margin:14mm 16mm}" +
		":root{color-scheme:light}" +
		"html,body{margin:0;background:#fff}" +
		"body{color:#1f1e26;font-family:system-ui,-apple-system,\"Segoe UI\",Roboto,sans-serif;font-size:13.5px;line-height:1.45;-webkit-font-smoothing:antialiased}" +
		".doc{box-sizing:border-box;width:100%;padding:22px 28px}" +
		".doc-header{display:flex;align-items:center;justify-content:space-between;gap:12px;padding-bottom:10px;margin-bottom:14px;border-bottom:2px solid #2a7fe0}" +
		".doc-logo{max-height:36px;width:auto}" +
		".doc-hleft,.doc-hright{font-weight:700;font-size:14px}" +
		"h1{font-size:20px;font-weight:800;margin:6px 0 4px}" +
		"h2{font-size:16px;margin:10px 0 4px}" +
		"h3{font-size:13.5px;font-weight:700;color:#2d2b38;margin:12px 0 6px}" +
		"p{margin:5px 0}" +
		"hr{border:0;border-top:1px solid #d8dbe6;margin:12px 0}" +
		"table{margin:8px 0}td{padding:6px 8px;border-bottom:1px solid #eceef5}" +
		"tr:first-child td.b{background:#f6f8fc;border-bottom:1px solid #d8dbe6}" +
		".doc-footer{margin-top:16px;padding-top:8px;border-top:1px solid #d8dbe6;text-align:center;font-size:11.5px;color:#6b697a}" +
		commonCSS +
		"@media print{body{font-size:11.5px}.doc{padding:0}}"
}

func renderBlock(b *strings.Builder, rules *generatedRules, doc *document.Doc, blk *document.Block) error {
	switch blk.Kind {
	case document.BlockKindPage:
		b.WriteString("<div class=\"page-break\"></div>")
	case document.BlockKindH1:
		writeTextElement(b, "h1", blk.Text, false, false, blk.Align)
	case document.BlockKindH2:
		writeTextElement(b, "h2", blk.Text, false, false, blk.Align)
	case document.BlockKindH3:
		writeTextElement(b, "h3", blk.Text, false, false, blk.Align)
	case document.BlockKindText:
		writeTextElement(b, "p", blk.Text, blk.Bold, blk.Italic, blk.Align)
	case document.BlockKindSpace:
		mm := blk.SpaceMm
		if mm <= 0 {
			mm = 2
		}
		n := fmt.Convert(mm).String()
		b.WriteString("<div class=\"")
		b.WriteString(rules.add("sp-"+n, "height:"+n+"mm"))
		b.WriteString("\"></div>")
	case document.BlockKindSeparator:
		b.WriteString("<hr>")
	case document.BlockKindTable:
		return renderTable(b, rules, blk)
	case document.BlockKindChart:
		renderChartHTML(b, rules, blk)
	case document.BlockKindImageGrid:
		cols := blk.Columns
		if cols < 1 {
			cols = 1
		}
		n := fmt.Convert(cols).String()
		b.WriteString("<div class=\"img-grid ")
		b.WriteString(rules.add("cols-"+n, "grid-template-columns:repeat("+n+",1fr)"))
		b.WriteString("\">")
		for _, img := range blk.Images {
			src, err := imageSource(doc, img.Path)
			if err != nil {
				return err
			}
			b.WriteString("<img src=\"")
			writeEscaped(b, src)
			b.WriteString("\" alt=\"\">")
		}
		b.WriteString("</div>")
	default:
		return fmt.Err(document.ErrUnknownBlockKind, blk.Kind)
	}
	return nil
}

// imageSource returns what an <img> of the document points at. A picture the document carries in Doc.Files is
// written inline as a data: URL: the page shows the HTML in a blob: frame, where a relative path resolves to
// nothing. A path the document does not carry is written as given.
func imageSource(doc *document.Doc, path string) (string, error) {
	for _, f := range doc.Files {
		if f.Path != path || len(f.Data) == 0 {
			continue
		}
		mime, ok := imageMIME(path)
		if !ok {
			return "", fmt.Err(document.ErrInvalidDoc, "image", path)
		}
		return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(f.Data), nil
	}
	return path, nil
}

// imageMIME names the picture type from the file extension.
func imageMIME(path string) (string, bool) {
	lower := strings.ToLower(path)
	switch {
	case strings.HasSuffix(lower, ".svg"):
		return "image/svg+xml", true
	case strings.HasSuffix(lower, ".png"):
		return "image/png", true
	case strings.HasSuffix(lower, ".jpg"), strings.HasSuffix(lower, ".jpeg"):
		return "image/jpeg", true
	case strings.HasSuffix(lower, ".webp"):
		return "image/webp", true
	}
	return "", false
}

func writeTextElement(b *strings.Builder, tag, text string, bold, italic bool, align string) {
	b.WriteString("<")
	b.WriteString(tag)
	writeClasses(b, bold, italic, align)
	b.WriteString(">")
	writeEscaped(b, text)
	b.WriteString("</")
	b.WriteString(tag)
	b.WriteString(">")
}

func renderTable(b *strings.Builder, rules *generatedRules, blk *document.Block) error {
	b.WriteString("<table>")
	if len(blk.Cols) > 0 {
		b.WriteString("<colgroup>")
		for _, c := range blk.Cols {
			b.WriteString("<col")
			if c.Width != "" && c.Width != "auto" {
				name, ok := widthClass(c.Width)
				if !ok {
					return fmt.Err(document.ErrInvalidDoc, "width", c.Width)
				}
				b.WriteString(" class=\"")
				b.WriteString(rules.add(name, "width:"+c.Width))
				b.WriteString("\"")
			}
			b.WriteString(">")
		}
		b.WriteString("</colgroup>")
	}
	b.WriteString("<tbody>")
	for _, r := range blk.Rows {
		b.WriteString("<tr>")
		for _, cell := range r.Cells {
			b.WriteString("<td")
			writeClasses(b, cell.Bold, cell.Italic, cell.Align)
			b.WriteString(">")
			writeEscaped(b, cell.Text)
			b.WriteString("</td>")
		}
		b.WriteString("</tr>")
	}
	b.WriteString("</tbody></table>")
	return nil
}

// widthClass turns a column width such as "36%" or "25.5mm" into a class name ("w-36p",
// "w-25_5mm"). Anything else is rejected: the value goes into the stylesheet.
func widthClass(width string) (string, bool) {
	num, unit := width, ""
	switch {
	case strings.HasSuffix(width, "%"):
		num, unit = width[:len(width)-1], "p"
	case strings.HasSuffix(width, "mm"):
		num, unit = width[:len(width)-2], "mm"
	default:
		return "", false
	}
	if num == "" {
		return "", false
	}
	for i := 0; i < len(num); i++ {
		if (num[i] < '0' || num[i] > '9') && num[i] != '.' {
			return "", false
		}
	}
	return "w-" + strings.ReplaceAll(num, ".", "_") + unit, true
}

func writeClasses(b *strings.Builder, bold, italic bool, align string) {
	var names []string
	if bold {
		names = append(names, classBold)
	}
	if italic {
		names = append(names, classItalic)
	}
	switch align {
	case document.AlignCenter:
		names = append(names, classAlignCenter)
	case document.AlignRight:
		names = append(names, classAlignRight)
	case document.AlignJustify:
		names = append(names, classAlignJustify)
	}
	if len(names) == 0 {
		return
	}
	b.WriteString(" class=\"")
	b.WriteString(strings.Join(names, " "))
	b.WriteString("\"")
}

func writeEscaped(b *strings.Builder, s string) {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		case '"':
			b.WriteString("&quot;")
		case '\'':
			b.WriteString("&#39;")
		default:
			b.WriteByte(s[i])
		}
	}
}

// renderChartHTML draws horizontal bars as inline vector <svg> elements so every browser and PDF
// printer renders them even when "Background graphics" is unchecked in the print dialog.
func renderChartHTML(b *strings.Builder, rules *generatedRules, blk *document.Block) {
	if len(blk.ChartItems) == 0 {
		return
	}
	maxVal := 0.0
	for _, it := range blk.ChartItems {
		if it.Value > maxVal {
			maxVal = it.Value
		}
	}
	if maxVal <= 0 {
		maxVal = 1
	}
	rules.add("doc-chart", "margin:8px 0;-webkit-print-color-adjust:exact;print-color-adjust:exact")
	rules.add("doc-chart-row", "display:grid;grid-template-columns:34% 1fr 26%;align-items:center;gap:8px;margin:5px 0;font-size:12.5px")
	rules.add("doc-chart-bar", "display:block;width:100%;height:12px")
	rules.add("doc-chart-bg", "fill:#eceef5")
	rules.add("doc-chart-fg", "fill:#3e67e6")
	rules.add("doc-chart-detail", "text-align:right;color:#555")
	b.WriteString("<div class=\"doc-chart\">")
	if blk.Text != "" {
		writeTextElement(b, "h3", blk.Text, false, false, "")
	}
	for _, it := range blk.ChartItems {
		pct := int64((it.Value / maxVal) * 100)
		if pct < 0 {
			pct = 0
		}
		if pct > 100 {
			pct = 100
		}
		pctStr := fmt.Convert(pct).String()
		detail := it.Detail
		if detail == "" {
			detail = fmt.Convert(it.Value).String()
		}
		b.WriteString("<div class=\"doc-chart-row\"><span>")
		writeEscaped(b, it.Label)
		b.WriteString("</span><svg class=\"doc-chart-bar\" viewBox=\"0 0 100 12\" preserveAspectRatio=\"none\" aria-hidden=\"true\">")
		b.WriteString("<rect class=\"doc-chart-bg\" x=\"0\" y=\"0\" width=\"100\" height=\"12\" rx=\"2\"/>")
		b.WriteString("<rect class=\"doc-chart-fg\" x=\"0\" y=\"0\" width=\"")
		b.WriteString(pctStr)
		b.WriteString("\" height=\"12\" rx=\"2\"/></svg><span class=\"doc-chart-detail\">")
		writeEscaped(b, detail)
		b.WriteString("</span></div>")
	}
	b.WriteString("</div>")
}
