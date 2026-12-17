# PLAN — printhtml sin estilos en línea, comprobante nítido en pantalla y apto para impresora térmica

> Lee `AGENTS.md` en la raíz del repo antes de cualquier cambio.
> Termina solo: cuando la verificación final pase, no preguntes nada; deja el resultado en tu archivo de trabajo.

Master: `webtyp/docs/PRINTHTML_CSP_MASTER_PLAN.md` (D1, D4). Ejecución local. Antes: fase 1 (`webtyp/document`, subtest «html output carries no inline style attribute»).

## Herramientas
```bash
go install webtyp.com/devflow/cmd/gotest@latest
export PATH="$PATH:$(go env GOPATH)/bin"
```
`go.mod`: agrega `replace webtyp.com/document => ../document` (copia local con el subtest nuevo). Nunca escribas líneas de `go.sum` a mano: `go mod tidy`.

## Por qué
Hoy `printhtml.go` escribe `style="font-weight:700;text-align:center"`, `style="width:36%"`, `style="height:3mm"` y `style="grid-template-columns:repeat(3,1fr)"`. Bajo `style-src 'self'` el navegador los ignora y también el `<style>` (ese lo rescata `dom.Reference.FitFrame`, fase 3, porque su texto sigue en el DOM; los atributos no). Además el CSS del rollo usa monoespaciada de 11 px y 72 mm fijos: en el visor de recepción se ve chico y obliga a hacer zoom.

## Etapa 1 — red: el subtest de conformidad falla
Con el `replace`, corre `gotest`: `TestPrintHTMLEngineConformance/html_output_carries_no_inline_style_attribute` debe fallar con «HTML engine wrote a style attribute». Si no falla, detente y anótalo.

## Etapa 2 — reemplazar `printhtml.go` completo por esto (exacto)

```go
// Package printhtml implements webtyp.com/document.Engine by rendering declarative documents
// into self-contained HTML5 with @page CSS rules (80 mm thermal roll, Letter, or A4).
//
// Every rule lives in the one <style> element of <head>; the output never carries a style
// attribute, because the page shows it in a blob: iframe that inherits the app's
// Content-Security-Policy (style-src 'self'), which drops style attributes. The page applies
// that <style> through CSSOM (webtyp.com/dom Reference.FitFrame).
package printhtml

import (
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
	classBold        = "b"
	classItalic      = "i"
	classAlignCenter = "al-c"
	classAlignRight  = "al-r"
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
			body.WriteString("<img class=\"doc-logo\" src=\"")
			writeEscaped(&body, doc.HeaderImage)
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
		if err := renderBlock(&body, &rules, &doc.Blocks[i]); err != nil {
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
	"body{color:#1f1e26;font-family:system-ui,-apple-system,\"Segoe UI\",Roboto,sans-serif;font-size:clamp(14px,3.6vw,22px);line-height:1.4;-webkit-font-smoothing:antialiased}" +
	".doc{box-sizing:border-box;width:100%;padding:.9em 1.1em}" +
	".doc-header{display:flex;align-items:center;gap:.6em;padding-bottom:.45em;margin-bottom:.6em;border-bottom:2px solid #2a7fe0}" +
	".doc-logo{height:2.2em;width:auto}" +
	".doc-hleft{font-weight:700}.doc-hright{margin-left:auto;font-weight:700;text-align:right}" +
	"h1{font-size:1.1em;font-weight:800;letter-spacing:.04em;text-transform:uppercase;margin:.3em 0 .5em}" +
	"h2{font-size:1.05em;margin:.4em 0}h3{font-size:.95em;margin:.6em 0 .15em;color:#3d3b47}" +
	"p{margin:.15em 0}" +
	"hr{border:0;border-top:1px dashed #c9c7d4;margin:.6em 0}" +
	"table{margin:.2em 0}td{padding:.18em .6em .18em 0;font-weight:600}td.b{color:#5b5968}" +
	".doc-footer{margin-top:.8em;padding-top:.5em;border-top:1px dashed #c9c7d4;text-align:center;font-size:.78em;color:#6b697a}" +
	commonCSS +
	"@media print{" +
	"body{font-size:11.5px;color:#000}" +
	".doc{width:72mm;padding:0}" +
	"*{color:#000 !important;background:none !important;border-color:#000 !important;box-shadow:none !important}" +
	".doc-logo{filter:grayscale(1) contrast(1.4)}" +
	"}"

func basePagedCSS(size string) string {
	return "@page{size:" + size + ";margin:15mm}" +
		"body{margin:0;padding:15mm;font-family:system-ui,-apple-system,sans-serif;font-size:12px;line-height:1.45;color:#111;background:#fff}" +
		".doc{max-width:180mm;margin:0 auto}" +
		".doc-header{display:flex;justify-content:space-between;align-items:center;gap:8px;margin-bottom:10px}" +
		".doc-logo{max-width:30mm;height:auto}" +
		"h1{font-size:18px;margin:8px 0}h2{font-size:15px;margin:6px 0}h3{font-size:13px;margin:4px 0}" +
		"p{margin:4px 0}hr{border:0;border-top:1px solid #ccc;margin:8px 0}" +
		"table{margin:6px 0}td{padding:3px 4px}" +
		".doc-footer{margin-top:12px;text-align:center;font-size:10px;color:#555}" +
		commonCSS
}

func renderBlock(b *strings.Builder, rules *generatedRules, blk *document.Block) error {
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
```

Notas para no equivocarse:
- `strings` ya se usaba en este archivo; se queda (es la librería de un motor que corre en el navegador vía goesm, igual que hoy).
- `fmt.Err(document.ErrInvalidDoc, "width", c.Width)`: `webtyp.com/fmt.Err` acepta el error base y más valores, igual que la línea `fmt.Err(document.ErrUnknownBlockKind, blk.Kind)` que ya existía.
- `td.b{color:#5b5968}`: en el rollo, la celda en negrita es la etiqueta («Paciente»): gris para distinguirla del valor; en impresión pasa a negro.
- Borrar: `writeHeading` y `writeInlineStyle` ya no existen. Comprobar: `grep -n "style=\\\\\"" printhtml.go` → vacío; `grep -n "writeInlineStyle\|writeHeading" printhtml.go` → vacío.

## Etapa 3 — test de ancho inválido y de clases en `tests/printhtml_test.go`
Agrega (no cambies los tests existentes):

```go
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
```
Si el repo tiene `docs/TESTS.md`, agrega sus dos filas `| [TestNombre](../tests/printhtml_test.go) | regla |`.

## Etapa 4 — documentación
`README.md` (inglés): en la descripción del motor, una línea: «Output carries no `style` attribute; all CSS is in one `<style>` that the viewer applies through CSSOM (`dom` `Reference.FitFrame`), so it survives `style-src 'self'`. On screen the 80 mm voucher fills the viewer; in print it is black on white, 72 mm wide (thermal-safe).» Las columnas aceptan solo `%` o `mm`.

## Verificación
`gotest` verde en `webtyp/printhtml` (incluye `TestPrintHTMLEngineConformance` con el subtest nuevo). No publicar.

| Etapa | Archivos |
|---|---|
| 1 | `go.mod` (`replace`) |
| 2 | `printhtml.go` |
| 3 | `tests/printhtml_test.go`, `docs/TESTS.md` si existe |
| 4 | `README.md` |
