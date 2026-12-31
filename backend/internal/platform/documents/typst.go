package documents

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

const typstCompileTimeout = 15 * time.Second

// TypstAvailable reports whether the Typst CLI binary is installed on PATH.
func TypstAvailable() bool {
	_, err := exec.LookPath("typst")
	return err == nil
}

// TypstSource generates the sandboxed Typst 0.15 template for d, passing all
// dynamic content as escaped JSON bytes so user strings cannot inject markup.
func (d *Document) TypstSource() (string, error) {
	if d == nil {
		return "", errors.New("documents: nil document")
	}
	payload, err := json.Marshal(d)
	if err != nil {
		return "", fmt.Errorf("marshal document for typst: %w", err)
	}
	escaped := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(string(payload))
	return `#let doc = json(bytes("` + escaped + `"))
#let nn(x, fb) = if x == none { fb } else { x }
#let arr(obj, k) = nn(obj.at(k, default: ()), ())
#let txt(obj, k) = str(nn(obj.at(k, default: ""), ""))

#set page(
  paper: "a4",
  margin: (x: 15mm, y: 15mm),
  footer: context [
    #set text(size: 8pt, fill: rgb("#666666"))
    #if txt(doc, "footer") != "" [
      #line(length: 100%, stroke: 0.5pt + rgb("#e0e0e0"))
      #v(4pt)
      #text(txt(doc, "footer"))
    ]
    #h(1fr)
    #counter(page).display("Page 1 of 1", both: true)
  ],
)
#set text(size: 9pt, fill: rgb("#1a1a1a"))

#let render-table(tbl) = {
  let cols = arr(tbl, "columns")
  let rows = arr(tbl, "rows")
  if cols.len() == 0 { return }
  let col-widths = (1fr,) + (auto,) * (cols.len() - 1)
  table(
    columns: col-widths,
    inset: (x: 6pt, y: 5pt),
    stroke: (x: none, y: 0.5pt + rgb("#e5e7eb")),
    fill: (_, row) => if row == 0 { rgb("#f3f4f6") } else { none },
    ..cols.map(c => {
      let al = if nn(c.at("number", default: false), false) { right } else { left }
      align(al, text(size: 8pt, weight: "bold")[#txt(c, "title")])
    }),
    ..if rows.len() == 0 {
      (table.cell(colspan: cols.len(), text(size: 8.5pt, fill: rgb("#666666"))[#txt(tbl, "empty")]),)
    } else {
      rows.map(r => {
        let strong = nn(r.at("strong", default: false), false)
        arr(r, "cells").enumerate().map(((i, cell)) => {
          let is-num = i < cols.len() and nn(cols.at(i).at("number", default: false), false)
          let al = if is-num { right } else { left }
          let detail = txt(cell, "detail")
          align(al)[
            #text(weight: if strong { "bold" } else { "regular" })[#txt(cell, "text")]
            #if detail != "" [ \ #text(size: 7.5pt, fill: rgb("#666666"))[#detail] ]
          ]
        })
      }).flatten()
    }
  )
}

#grid(
  columns: (1fr, auto),
  gutter: 12pt,
  [
    #let seller = nn(doc.at("seller", default: (:)), (:))
    #text(size: 12pt, weight: "bold")[#txt(seller, "name")]
    #for dline in arr(seller, "details") [
      \ #text(size: 8pt, fill: rgb("#555555"))[#str(nn(dline, ""))]
    ]
  ],
  align(right)[
    #text(size: 17pt, weight: "bold")[#txt(doc, "title")]
    #if txt(doc, "number") != "" [ \ #text(size: 10pt, weight: "semibold")[#txt(doc, "number")] ]
    #if txt(doc, "mark") != "" [ \ #text(size: 8.5pt, weight: "bold", fill: rgb("#b91c1c"))[(#txt(doc, "mark"))] ]
    #for f in arr(doc, "facts") [
      \ #text(size: 8pt, fill: rgb("#555555"))[#txt(f, "label"): ]
      #text(size: 8pt, weight: "medium")[#txt(f, "value")]
    ]
  ]
)

#v(10pt)
#line(length: 100%, stroke: 0.75pt + rgb("#d1d5db"))
#v(8pt)

#let parties = arr(doc, "parties")
#if parties.len() > 0 [
  #grid(
    columns: (1fr,) * parties.len(),
    gutter: 12pt,
    ..parties.map(party => [
      #if txt(party, "label") != "" [ #text(size: 7.5pt, fill: rgb("#666666"))[#txt(party, "label")] \ ]
      #text(size: 9.5pt, weight: "bold")[#txt(party, "name")]
      #for dline in arr(party, "details") [
        \ #text(size: 8pt, fill: rgb("#555555"))[#str(nn(dline, ""))]
      ]
    ])
  )
  #v(10pt)
]

#if "lines" in doc and doc.lines != none {
  render-table(doc.lines)
}

#let totals = arr(doc, "totals")
#if totals.len() > 0 [
  #v(8pt)
  #align(right)[
    #box(width: 240pt)[
      #table(
        columns: (1fr, auto),
        inset: (x: 4pt, y: 3.5pt),
        stroke: none,
        ..totals.map(t => {
          let w = if nn(t.at("strong", default: false), false) { "bold" } else { "regular" }
          (
            align(right, text(weight: w)[#txt(t, "label")]),
            align(right, text(weight: w)[#txt(t, "amount")]),
          )
        }).flatten()
      )
    ]
  ]
]

#for after in arr(doc, "after") [
  #v(10pt)
  #render-table(after)
]

#for sec in arr(doc, "sections") [
  #v(8pt)
  #text(size: 8.5pt, weight: "bold")[#txt(sec, "title")] \
  #text(size: 8pt, fill: rgb("#555555"))[#txt(sec, "text")]
]
`, nil
}

// PDFWithTypst renders d via Typst CLI, preserving Unicode and RTL text shaping.
func (d *Document) PDFWithTypst(ctx context.Context) ([]byte, error) {
	if !TypstAvailable() {
		return nil, errors.New("documents: typst binary not available")
	}
	src, err := d.TypstSource()
	if err != nil {
		return nil, err
	}
	runCtx, cancel := context.WithTimeout(ctx, typstCompileTimeout)
	defer cancel()

	cmd := exec.CommandContext(runCtx, "typst", "compile", "--format", "pdf", "-", "-")
	cmd.Stdin = strings.NewReader(src)
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errBuf.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("typst compile: %s: %w", msg, err)
	}
	return out.Bytes(), nil
}

// PDFAuto uses Typst when the CLI binary is available, falling back seamlessly
// to the built-in pure-Go HarfBuzz PDF writer otherwise.
func (d *Document) PDFAuto(ctx context.Context) ([]byte, error) {
	if TypstAvailable() {
		return d.PDFWithTypst(ctx)
	}
	return d.PDF()
}
