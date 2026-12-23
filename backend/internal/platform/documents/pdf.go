package documents

import (
	"fmt"
	"strings"
)

// Measures of the paper, in points.
const (
	margin       = 42.0
	contentWidth = pageWidth - 2*margin
	// footRoom is what the page number keeps free at the bottom.
	footRoom   = 24.0
	pageBottom = pageHeight - margin - footRoom
	leading    = 1.4

	sizeText, sizeSmall, sizeLabel, sizeTitle, sizeName = 9.0, 8.0, 7.5, 18.0, 12.0

	cellGap     = 6.0
	rowPadding  = 4.0
	logoWidth   = 130.0
	logoHeight  = 44.0
	totalsWidth = 230.0
)

var (
	ink   = rgb{0.1, 0.1, 0.1}
	muted = rgb{0.4, 0.4, 0.4}
	edge  = rgb{0.88, 0.88, 0.88}
	alarm = rgb{0.75, 0.15, 0.15}
)

// paper is a document being drawn from the top down: y is where the next line
// goes, and a block that does not fit starts the next page.
type paper struct {
	doc  *Document
	set  *typesetter
	out  *pdfWriter
	y    float64
	fits float64
}

// PDF renders the document on A4. The same document gives the same bytes.
func (d *Document) PDF() ([]byte, error) {
	set, err := newTypesetter()
	if err != nil {
		return nil, err
	}
	p := &paper{doc: d, set: set, out: &pdfWriter{}}
	p.start()
	p.head()
	p.parties()
	p.table(d.Lines)
	p.totals()
	for _, table := range d.After {
		p.y += 14
		p.table(table)
	}
	for _, section := range d.Sections {
		p.section(section)
	}
	if d.Footer != "" {
		p.y += 12
		p.room(sizeSmall*leading + 8)
		p.out.rule(margin, pageWidth-margin, p.y, 0.6, edge)
		p.y += 8
		p.prose(d.Footer, sizeSmall, muted)
	}
	p.pageNumbers()
	return p.out.bytes(joinedBy(" ", d.Title, d.Number), d.Seller.Name), nil
}

func (p *paper) start() {
	p.out.newPage()
	p.y = margin
}

// room starts a new page when height does not fit on this one.
func (p *paper) room(height float64) bool {
	if p.y+height <= pageBottom || p.y == margin {
		return false
	}
	p.start()
	return true
}

type alignment int

const (
	left alignment = iota
	right
	// natural sets a paragraph flush with the side it starts reading from.
	natural
)

// draw puts lines in a column at x and returns the height they took.
func (p *paper) draw(lines []line, x, y, width, size float64, align alignment, colour rgb) float64 {
	for i, l := range lines {
		at := x
		if align == right || (align == natural && l.rtl) {
			at = x + width - l.width*size/1000
		}
		p.out.text(l, at, y+float64(i)*size*leading+size, size, colour)
	}
	return float64(len(lines)) * size * leading
}

func (p *paper) put(text string, bold bool, x, y, width, size float64, align alignment, colour rgb) float64 {
	return p.draw(p.set.layout(text, bold, size, width), x, y, width, size, align, colour)
}

// head is the seller at the left, and the title with its facts at the right.
func (p *paper) head() {
	const side = contentWidth * 0.55
	y := p.y
	if index, width, height, ok := p.logo(); ok {
		scale := min(logoWidth/float64(width), logoHeight/float64(height), 1)
		p.out.image(index, margin, y, float64(width)*scale, float64(height)*scale)
		y += float64(height)*scale + 8
	}
	y += p.party(p.doc.Seller, margin, y, side)

	x, width := margin+side+12, contentWidth-side-12
	at := p.y + p.put(p.doc.Title, true, x, p.y, width, sizeTitle, right, ink) + 2
	if p.doc.Mark != "" {
		mark := p.set.layout(p.doc.Mark, true, sizeText, width)
		wide := mark[0].width * sizeText / 1000
		p.draw(mark, x+width-wide-5, at+2, wide, sizeText, left, alarm)
		p.out.box(x+width-wide-10, at, wide+10, sizeText*leading+3, alarm)
		at += sizeText*leading + 8
	}
	facts := p.doc.Facts
	if p.doc.Number != "" {
		facts = append([]Fact{{"Number", p.doc.Number}}, facts...)
	}
	for _, fact := range facts {
		if fact.Value == "" {
			continue
		}
		at += p.put(fact.Label, false, x, at, width, sizeLabel, right, muted)
		at += p.put(fact.Value, true, x, at, width, sizeText, right, ink) + 3
	}
	p.y = max(y, at) + 14
}

func (p *paper) logo() (index, width, height int, ok bool) {
	if len(p.doc.Logo) == 0 {
		return 0, 0, 0, false
	}
	return p.out.addImage(p.doc.Logo)
}

func (p *paper) party(who Party, x, y, width float64) float64 {
	top := y
	size := sizeName
	if who.Label != "" {
		y += p.put(who.Label, false, x, y, width, sizeLabel, left, muted)
		size = sizeText + 1
	}
	if who.Name != "" {
		y += p.put(who.Name, true, x, y, width, size, left, ink)
	}
	for _, detail := range who.Details {
		y += p.put(detail, false, x, y, width, sizeSmall, left, muted)
	}
	return y - top
}

func (p *paper) parties() {
	if len(p.doc.Parties) == 0 {
		return
	}
	width := contentWidth / float64(max(2, len(p.doc.Parties)))
	tallest := 0.0
	for i, who := range p.doc.Parties {
		tallest = max(tallest, p.party(who, margin+float64(i)*width, p.y, width-16))
	}
	p.y += tallest + 14
}

// tableRow is a row laid out in its columns.
type tableRow struct {
	cells  []rowCell
	strong bool
	height float64
}

type rowCell struct{ text, detail []line }

func (p *paper) table(t Table) {
	if len(t.Columns) == 0 {
		return
	}
	widths := p.columnWidths(t)
	heading := p.layoutRow(Row{Cells: headings(t)}, widths, sizeLabel, true)
	drawHeading := func() {
		p.drawRow(heading, t, widths, sizeLabel, muted)
		p.out.rule(margin, pageWidth-margin, p.y, 1, ink)
	}
	rows := t.Rows
	if len(rows) == 0 && t.Empty != "" {
		p.room(heading.height + sizeText*leading + 2*rowPadding)
		drawHeading()
		p.y += rowPadding + p.put(t.Empty, false, margin+cellGap, p.y+rowPadding, contentWidth-2*cellGap, sizeText, left, muted) + rowPadding
		return
	}
	for i, r := range rows {
		row := p.layoutRow(r, widths, sizeText, r.Strong)
		if i == 0 {
			p.room(heading.height + min(row.height, pageBottom-margin-heading.height))
			drawHeading()
		}
		// A row taller than a page goes on over the next ones.
		for {
			free := pageBottom - p.y
			if row.height <= free {
				break
			}
			var head tableRow
			if row.height > pageBottom-margin-heading.height {
				head, row = splitRow(row, free)
			}
			if head.height > 0 {
				p.drawRow(head, t, widths, sizeText, ink)
			}
			p.start()
			drawHeading()
		}
		p.drawRow(row, t, widths, sizeText, ink)
		p.out.rule(margin, pageWidth-margin, p.y, 0.5, edge)
	}
}

func headings(t Table) []Cell {
	cells := make([]Cell, len(t.Columns))
	for i, column := range t.Columns {
		cells[i].Text = column.Title
	}
	return cells
}

// columnWidths gives number columns what their widest value needs and shares
// the rest among the text columns by what theirs would take.
func (p *paper) columnWidths(t Table) []float64 {
	wanted := make([]float64, len(t.Columns))
	natural := func(text string, bold bool, size float64) float64 {
		widest := 0.0
		for _, l := range p.set.layout(text, bold, size, 1e6) {
			widest = max(widest, l.width*size/1000)
		}
		return widest + 2*cellGap + 0.5
	}
	for i, column := range t.Columns {
		wanted[i] = natural(column.Title, true, sizeLabel)
		for _, row := range t.Rows {
			if i < len(row.Cells) {
				wanted[i] = max(wanted[i], natural(row.Cells[i].Text, row.Strong, sizeText))
				if column.Number {
					wanted[i] = max(wanted[i], natural(row.Cells[i].Detail, false, sizeSmall))
				}
			}
		}
	}
	numbers, words := 0.0, 0.0
	for i, column := range t.Columns {
		if column.Number {
			numbers += wanted[i]
		} else {
			words += wanted[i]
		}
	}
	widths := make([]float64, len(t.Columns))
	// Words keep a third of the paper however long the numbers are.
	shrink := 1.0
	if limit := contentWidth * 2 / 3; words > 0 && numbers > limit {
		shrink = limit / numbers
	}
	spare := contentWidth - numbers*shrink
	for i, column := range t.Columns {
		switch {
		case !column.Number:
			widths[i] = spare * wanted[i] / words
		case words == 0:
			widths[i] = contentWidth / float64(len(t.Columns))
		default:
			widths[i] = wanted[i] * shrink
		}
	}
	return widths
}

func (p *paper) layoutRow(r Row, widths []float64, size float64, bold bool) tableRow {
	out := tableRow{cells: make([]rowCell, len(widths)), strong: bold}
	for i := range widths {
		if i >= len(r.Cells) {
			break
		}
		width := widths[i] - 2*cellGap
		cell := rowCell{text: p.set.layout(r.Cells[i].Text, bold, size, width)}
		if r.Cells[i].Detail != "" {
			cell.detail = p.set.layout(r.Cells[i].Detail, false, sizeSmall, width)
		}
		out.cells[i] = cell
		out.height = max(out.height, cell.height(size))
	}
	out.height += 2 * rowPadding
	return out
}

func (c rowCell) height(size float64) float64 {
	return float64(len(c.text))*size*leading + float64(len(c.detail))*sizeSmall*leading
}

// splitRow is the lines of a row that fit in height, and the rest of it.
func splitRow(r tableRow, height float64) (head, rest tableRow) {
	head, rest = tableRow{cells: make([]rowCell, len(r.cells)), strong: r.strong}, tableRow{cells: make([]rowCell, len(r.cells)), strong: r.strong}
	free := height - 2*rowPadding
	for i, cell := range r.cells {
		texts := min(len(cell.text), max(0, int(free/(sizeText*leading))))
		details := 0
		if texts == len(cell.text) {
			details = min(len(cell.detail), max(0, int((free-float64(texts)*sizeText*leading)/(sizeSmall*leading))))
		}
		head.cells[i] = rowCell{cell.text[:texts], cell.detail[:details]}
		rest.cells[i] = rowCell{cell.text[texts:], cell.detail[details:]}
		head.height = max(head.height, head.cells[i].height(sizeText))
		rest.height = max(rest.height, rest.cells[i].height(sizeText))
	}
	if head.height == 0 {
		return tableRow{}, r
	}
	head.height += 2 * rowPadding
	rest.height += 2 * rowPadding
	return head, rest
}

func (p *paper) drawRow(r tableRow, t Table, widths []float64, size float64, colour rgb) {
	x := margin
	for i, cell := range r.cells {
		align := left
		if t.Columns[i].Number {
			align = right
		}
		width := widths[i] - 2*cellGap
		used := p.draw(cell.text, x+cellGap, p.y+rowPadding, width, size, align, colour)
		p.draw(cell.detail, x+cellGap, p.y+rowPadding+used, width, sizeSmall, align, muted)
		x += widths[i]
	}
	p.y += r.height
}

// totals keeps the sums together, so a total is never parted from what it adds.
func (p *paper) totals() {
	if len(p.doc.Totals) == 0 {
		return
	}
	type sum struct {
		label, amount []line
		size, height  float64
		strong        bool
	}
	const amountShare = 0.5
	sums := make([]sum, len(p.doc.Totals))
	height := 10.0
	for i, total := range p.doc.Totals {
		s := sum{size: sizeText, strong: total.Strong}
		if total.Strong {
			s.size = sizeText + 1.5
		}
		s.label = p.set.layout(total.Label, total.Strong, s.size, totalsWidth*(1-amountShare)-cellGap)
		s.amount = p.set.layout(total.Amount, total.Strong, s.size, totalsWidth*amountShare-cellGap)
		s.height = float64(max(len(s.label), len(s.amount)))*s.size*leading + 4
		if total.Strong {
			s.height += 6
		}
		sums[i] = s
		height += s.height
	}
	if p.doc.QR != "" {
		height = max(height, 10+qrSide)
	}
	p.room(height)
	p.y += 10
	below := p.qr(p.y)
	x := pageWidth - margin - totalsWidth
	for _, s := range sums {
		top, colour := p.y+2, muted
		if s.strong {
			p.out.rule(x, pageWidth-margin, p.y+1, 0.8, ink)
			top, colour = p.y+5, ink
		}
		p.draw(s.label, x+cellGap, top, totalsWidth*(1-amountShare)-cellGap, s.size, left, colour)
		p.draw(s.amount, x+totalsWidth*amountShare, top, totalsWidth*amountShare-cellGap, s.size, right, ink)
		p.y += s.height
	}
	p.y = max(p.y, below)
}

func (p *paper) section(s Section) {
	if strings.TrimSpace(s.Text) == "" {
		return
	}
	p.y += 14
	p.room(sizeText*leading*2 + 2)
	p.y += p.put(s.Title, true, margin, p.y, contentWidth, sizeText, left, ink) + 2
	p.prose(s.Text, sizeSmall+0.5, muted)
}

// prose is running text over as many pages as it takes.
func (p *paper) prose(text string, size float64, colour rgb) {
	for _, l := range p.set.layout(text, false, size, contentWidth) {
		p.room(size * leading)
		p.y += p.draw([]line{l}, margin, p.y, contentWidth, size, natural, colour)
	}
}

func (p *paper) pageNumbers() {
	pages := len(p.out.pages)
	name := joinedBy(" ", p.doc.Title, p.doc.Number)
	for i, page := range p.out.pages {
		p.out.page = page
		y := pageHeight - margin - sizeLabel
		p.put(fmt.Sprintf("Page %d of %d", i+1, pages), false, margin, y, contentWidth, sizeLabel, right, muted)
		if i > 0 {
			p.put(name, false, margin, y, contentWidth*0.7, sizeLabel, left, muted)
		}
	}
}
