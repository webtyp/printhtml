# webtyp/printhtml
<img src="docs/img/badges.svg">

HTML/SVG rendering engine for `webtyp/document`. Implements `document.Engine` for `document.PrintOnly` documents on `Roll80mm`, `Letter`, and `A4` paper sizes using `@page` CSS rules.

The output carries no `style` attribute: all CSS is in one `<style>` that the viewer applies through CSSOM (`dom` `Reference.FitFrame`), so it survives a strict `style-src 'self'`. Table column widths accept only `%` or `mm`. On screen the 80 mm voucher fills the viewer with a sans font that grows with it; in print it is black on white, 72 mm wide, with no backgrounds (thermal-printer safe).
