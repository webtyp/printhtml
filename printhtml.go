// Package printhtml implements webtyp.com/document.Engine by rendering declarative documents
// into self-contained HTML5 with @page CSS rules (80 mm thermal roll, Letter, or A4).
package printhtml

import (
	"strings"

	"webtyp.com/document"
	"webtyp.com/fmt"
)

// Engine renders document.Doc values into self-contained HTML5 documents ready for preview
// (components/mediaviewer) and printing (webtyp/print.HTML).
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

// RenderBytes renders doc into a standalone HTML5 document with @page rules.
func RenderBytes(doc *document.Doc) ([]byte, error) {
	if doc == nil {
		return nil, document.ErrInvalidDoc
	}
	var b strings.Builder
	b.WriteString("<!doctype html><html><head><meta charset=\"utf-8\"><style>")
	b.WriteString(pageCSS(doc.Paper))
	b.WriteString("</style></head><body><main class=\"doc\">")

	if doc.HeaderImage != "" || doc.HeaderLeft != "" || doc.HeaderRight != "" {
		b.WriteString("<header class=\"doc-header\">")
		if doc.HeaderImage != "" {
			b.WriteString("<img class=\"doc-logo\" src=\"")
			writeEscaped(&b, doc.HeaderImage)
			b.WriteString("\" alt=\"\">")
		}
		if doc.HeaderLeft != "" {
			b.WriteString("<span class=\"doc-hleft\">")
			writeEscaped(&b, doc.HeaderLeft)
			b.WriteString("</span>")
		}
		if doc.HeaderRight != "" {
			b.WriteString("<span class=\"doc-hright\">")
			writeEscaped(&b, doc.HeaderRight)
			b.WriteString("</span>")
		}
		b.WriteString("</header>")
	}

	for i := range doc.Blocks {
		if err := renderBlock(&b, &doc.Blocks[i]); err != nil {
			return nil, err
		}
	}

	if doc.FooterCenter != "" {
		b.WriteString("<footer class=\"doc-footer\">")
		writeEscaped(&b, doc.FooterCenter)
		b.WriteString("</footer>")
	}

	b.WriteString("</main></body></html>")
	return []byte(b.String()), nil
}

func pageCSS(paper string) string {
	switch paper {
	case document.Roll80mm:
		return "@page{size:80mm auto;margin:4mm}" +
			"body{margin:0;padding:4mm;font-family:ui-monospace,SFMono-Regular,Menlo,monospace;font-size:11px;line-height:1.35;color:#000;background:#fff}" +
			".doc{width:72mm;margin:0 auto}" +
			".doc-header{display:flex;justify-content:space-between;align-items:center;gap:6px;margin-bottom:6px}" +
			".doc-logo{max-width:24mm;height:auto}" +
			"h1{font-size:13px;margin:4px 0}h2{font-size:12px;margin:4px 0}h3{font-size:11px;margin:3px 0}" +
			"p{margin:2px 0}hr{border:0;border-top:1px dashed #000;margin:6px 0}" +
			"table{width:100%;border-collapse:collapse;margin:4px 0}td{padding:2px 2px;vertical-align:top}" +
			".img-grid{display:grid;gap:4px;margin:4px 0}.img-grid img{width:100%;height:auto;display:block}" +
			".page-break{page-break-before:always;break-before:page}" +
			".doc-footer{margin-top:8px;text-align:center;font-size:10px}"
	case document.A4:
		return basePagedCSS("A4")
	default:
		return basePagedCSS("letter")
	}
}

func basePagedCSS(size string) string {
	return "@page{size:" + size + ";margin:15mm}" +
		"body{margin:0;padding:15mm;font-family:system-ui,-apple-system,sans-serif;font-size:12px;line-height:1.45;color:#111;background:#fff}" +
		".doc{max-width:180mm;margin:0 auto}" +
		".doc-header{display:flex;justify-content:space-between;align-items:center;gap:8px;margin-bottom:10px}" +
		".doc-logo{max-width:30mm;height:auto}" +
		"h1{font-size:18px;margin:8px 0}h2{font-size:15px;margin:6px 0}h3{font-size:13px;margin:4px 0}" +
		"p{margin:4px 0}hr{border:0;border-top:1px solid #ccc;margin:8px 0}" +
		"table{width:100%;border-collapse:collapse;margin:6px 0}td{padding:3px 4px;vertical-align:top}" +
		".img-grid{display:grid;gap:6px;margin:6px 0}.img-grid img{width:100%;height:auto;display:block}" +
		".page-break{page-break-before:always;break-before:page}" +
		".doc-footer{margin-top:12px;text-align:center;font-size:10px;color:#555}"
}

func renderBlock(b *strings.Builder, blk *document.Block) error {
	switch blk.Kind {
	case document.BlockKindPage:
		b.WriteString("<div class=\"page-break\"></div>")
	case document.BlockKindH1:
		writeHeading(b, "h1", blk.Text, blk.Align)
	case document.BlockKindH2:
		writeHeading(b, "h2", blk.Text, blk.Align)
	case document.BlockKindH3:
		writeHeading(b, "h3", blk.Text, blk.Align)
	case document.BlockKindText:
		b.WriteString("<p")
		writeInlineStyle(b, blk.Bold, blk.Italic, blk.Align)
		b.WriteString(">")
		writeEscaped(b, blk.Text)
		b.WriteString("</p>")
	case document.BlockKindSpace:
		mm := blk.SpaceMm
		if mm <= 0 {
			mm = 2
		}
		b.WriteString("<div style=\"height:")
		b.WriteString(fmt.Convert(mm).String())
		b.WriteString("mm\"></div>")
	case document.BlockKindSeparator:
		b.WriteString("<hr>")
	case document.BlockKindTable:
		renderTable(b, blk)
	case document.BlockKindImageGrid:
		cols := blk.Columns
		if cols < 1 {
			cols = 1
		}
		b.WriteString("<div class=\"img-grid\" style=\"grid-template-columns:repeat(")
		b.WriteString(fmt.Convert(cols).String())
		b.WriteString(",1fr)\">")
		for _, img := range blk.Images {
			b.WriteString("<img src=\"")
			writeEscaped(b, img.Path)
			b.WriteString("\" alt=\"\">")
		}
		b.WriteString("</div>")
	default:
		return fmt.Err(document.ErrUnknownBlockKind, blk.Kind)
	}
	return nil
}

func writeHeading(b *strings.Builder, tag, text, align string) {
	b.WriteString("<")
	b.WriteString(tag)
	writeInlineStyle(b, false, false, align)
	b.WriteString(">")
	writeEscaped(b, text)
	b.WriteString("</")
	b.WriteString(tag)
	b.WriteString(">")
}

func renderTable(b *strings.Builder, blk *document.Block) {
	b.WriteString("<table>")
	if len(blk.Cols) > 0 {
		b.WriteString("<colgroup>")
		for _, c := range blk.Cols {
			b.WriteString("<col")
			if c.Width != "" && c.Width != "auto" {
				b.WriteString(" style=\"width:")
				writeEscaped(b, c.Width)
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
			writeInlineStyle(b, cell.Bold, cell.Italic, cell.Align)
			b.WriteString(">")
			writeEscaped(b, cell.Text)
			b.WriteString("</td>")
		}
		b.WriteString("</tr>")
	}
	b.WriteString("</tbody></table>")
}

func writeInlineStyle(b *strings.Builder, bold, italic bool, align string) {
	var parts []string
	if bold {
		parts = append(parts, "font-weight:700")
	}
	if italic {
		parts = append(parts, "font-style:italic")
	}
	switch align {
	case document.AlignCenter:
		parts = append(parts, "text-align:center")
	case document.AlignRight:
		parts = append(parts, "text-align:right")
	case document.AlignJustify:
		parts = append(parts, "text-align:justify")
	}
	if len(parts) == 0 {
		return
	}
	b.WriteString(" style=\"")
	b.WriteString(strings.Join(parts, ";"))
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
