package mailbox

import (
	"bytes"
	"encoding/base64"
	"io"
	"mime/quotedprintable"
	"net/url"
	"strings"

	"github.com/emersion/go-message/charset"
	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"carrel.dev/carrel/server/view"
)

// A letter's text as the blocks of a note (carrel-mailbox.md M-5, C-6.9):
// its transfer encoding and charset are read first — koi8-r, windows-1251
// and the rest of go-message's charsets; an unknown one is shown as it is
// with its name (s-mailbox-8) —, a flowed text is unflowed (RFC 3676), and
// the result is turned into paragraphs, quotations, lists and links. A link
// carries where it leads (Block.Address): in a letter the address is shown
// beside the words, since a link is the chief way to be cheated (s-mailbox-6).

// decodeText reads the bytes of a text part out of their transfer encoding
// and charset. An unknown charset is no refusal: the bytes come as they are
// and the charset is named (s-mailbox-8) — Carrel shows the letter, it does
// not hide it.
func decodeText(src []byte, encoding, name string) ([]byte, string) {
	body, _ := io.ReadAll(decodeReader(bytes.NewReader(src), encoding)) // a cut part ends in a broken piece: what was read is kept
	if name == "" || strings.EqualFold(name, "utf-8") || strings.EqualFold(name, "us-ascii") {
		return bytes.ToValidUTF8(body, nil), ""
	}
	cr, err := charset.Reader(name, bytes.NewReader(body))
	if err != nil {
		return bytes.ToValidUTF8(body, nil), name
	}
	out, err := io.ReadAll(cr)
	if err != nil && len(out) == 0 {
		return bytes.ToValidUTF8(body, nil), name
	}
	return bytes.ToValidUTF8(out, nil), ""
}

// decodeReader is a part's bytes with its transfer coding taken off as they
// are read: base64's line breaks and padding go, quoted-printable becomes
// bytes. Nothing is read ahead of the caller, so a part is decoded while it
// is written and never held whole (M-11).
func decodeReader(r io.Reader, encoding string) io.Reader {
	switch strings.ToLower(encoding) {
	case "base64":
		return base64.NewDecoder(base64.StdEncoding, &base64Clean{r: r})
	case "quoted-printable":
		return quotedprintable.NewReader(r)
	}
	return r
}

// base64Clean reads a base64 part past the spaces and line breaks a mail
// server puts between its lines: the decoder wants the alphabet alone.
type base64Clean struct {
	r io.Reader
}

func (c *base64Clean) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	m := 0
	for _, b := range p[:n] {
		switch b {
		case ' ', '\r', '\n', '\t':
			continue
		}
		p[m] = b
		m++
	}
	return m, err
}

// unflow reads a text in format=flowed (RFC 3676): a line ending in a space
// goes on in the next one, the space-stuffing is taken off, the signature's
// line («-- ») ends the flowing. The quotations' «>» stay where they are:
// plainBlocks reads them as a quotation.
func unflow(b []byte) []byte {
	s := strings.ReplaceAll(string(bytes.ToValidUTF8(b, nil)), "\r\n", "\n")
	lines := strings.Split(s, "\n")
	var out, line strings.Builder
	for i, ln := range lines {
		// Space-stuffing: a line that begins with a space was stuffed by the
		// sender so that it could begin with one.
		if strings.HasPrefix(ln, " ") {
			ln = ln[1:]
		}
		soft := strings.HasSuffix(ln, " ") && strings.TrimSpace(ln) != "" && strings.TrimRight(ln, " ") != "--"
		if soft {
			line.WriteString(ln) // the space is the join: the words go on
		} else {
			line.WriteString(strings.TrimRight(ln, " "))
		}
		if !soft || i == len(lines)-1 {
			out.WriteString(line.String())
			line.Reset()
			if i != len(lines)-1 {
				out.WriteByte('\n')
			}
		}
	}
	return []byte(out.String())
}

// plainBlocks is a plain-text letter as the blocks of a note: paragraphs of
// its lines, a run of «- » lines a bullet list, a run of «>» lines a quotation
// (nested by their depth), links with their address beside their words. A
// blank line ends a block, and so does a change from quoted lines to plain
// ones — a letter's quotation stands as a block of its own, as the frame draws
// it (s-mailbox-6). The signature («-- » alone) stays a paragraph of its own,
// as a letter writes it.
func plainBlocks(text string) []view.Block {
	// A lone CR is a line break too: unflow turns CRLF into LF, and a letter
	// written on an old Mac keeps its bare CRs. (The old replacement of
	// "\nr\n" was a leftover — review 15.12.2026, step 10.)
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	var out []view.Block
	var para []string
	quoted, bullets := false, false
	flush := func() {
		if len(para) == 0 {
			return
		}
		joined := strings.Join(para, "\n")
		para = nil
		if bullets {
			var items []view.Block
			for _, ln := range strings.Split(joined, "\n") {
				items = append(items, view.Block{Kind: view.BlockPara, Children: []view.Block{{Kind: view.BlockPara, Children: linkify(strings.TrimPrefix(ln, "- "))}}})
			}
			out = append(out, view.Block{Kind: view.BlockList, Children: items})
			return
		}
		if depth := quoteDepth(joined); depth > 0 {
			out = append(out, quoteBlocks(depth, joined))
			return
		}
		out = append(out, view.Block{Kind: view.BlockPara, Children: linkify(joined)})
	}
	for _, ln := range strings.Split(text, "\n") {
		if strings.TrimSpace(ln) == "" {
			flush()
			quoted, bullets = false, false
			continue
		}
		nowQuote := strings.HasPrefix(strings.TrimLeft(ln, " "), ">")
		nowBullets := strings.HasPrefix(ln, "- ")
		if nowQuote != quoted || nowBullets != bullets {
			flush()
			quoted, bullets = nowQuote, nowBullets
		}
		para = append(para, ln)
	}
	flush()
	return out
}

// quoteDepth is how deep a run of lines is quoted: how many «>» the lines
// carry, one more than the shallowest when they differ (a «>» line holding
// an unmarked one is still a quotation of its own).
func quoteDepth(text string) int {
	depth := 0
	for _, ln := range strings.Split(text, "\n") {
		d := 0
		for d < len(ln) && ln[d] == '>' {
			d++
		}
		if d == 0 {
			return 0 // an unmarked line: a paragraph, not a quotation
		}
		if d > depth {
			depth = d
		}
	}
	return depth
}

// quoteBlocks is a quotation of depth levels: its lines are read with the
// marks taken off, nested again as deep as they went. A line under fewer
// marks than its neighbours keeps them: the inner text is read by
// plainBlocks, which finds its own quotations in it.
func quoteBlocks(depth int, text string) view.Block {
	var lines []string
	for _, ln := range strings.Split(text, "\n") {
		d := 0
		for d < len(ln) && ln[d] == '>' {
			d++
		}
		if d > 0 {
			ln = strings.TrimPrefix(ln[d:], " ")
		}
		if depth > 1 && d == 1 {
			ln = ">" + ln // still quoted one level deeper than this one
		}
		lines = append(lines, ln)
	}
	return view.Block{Kind: view.BlockQuote, Children: plainBlocks(strings.Join(lines, "\n"))}
}

// linkify is a run of words with the links it holds: an http(s) address or a
// mailto: becomes a link whose address stands beside its words (s-mailbox-6);
// anything else — javascript:, data:, a relative address — stays words.
func linkify(text string) []view.Block {
	var out []view.Block
	var run strings.Builder
	flush := func() {
		if run.Len() > 0 {
			out = append(out, view.Block{Kind: view.BlockPara, Text: view.Text(run.String())})
			run.Reset()
		}
	}
	for i := 0; i < len(text); {
		if start, end := linkAt(text, i); end > start {
			flush()
			shown, href := splitLink(text[start:end])
			if href != "" {
				out = append(out, view.Block{Kind: view.BlockLink, Text: view.Text(shown), Href: href, Address: addressShown(href)})
			} else {
				run.WriteString(text[start:end])
			}
			i = end
			continue
		}
		run.WriteByte(text[i])
		i++
	}
	flush()
	return out
}

// linkAt finds a link in text from i: where its words begin and where they
// end. A link ends at a space, a bracket or a quotation mark; the punctuation
// that closes a sentence is not the link's.
func linkAt(text string, i int) (start, end int) {
	if i > 0 && !isLinkStart(text[i-1]) {
		return 0, 0
	}
	// The scheme is compared in place, not by lowercasing the whole tail:
	// otherwise linkify is quadratic in the letter's length.
	var scheme int
	for _, s := range []string{"https://", "http://", "mailto:"} {
		if len(text)-i >= len(s) && strings.EqualFold(text[i:i+len(s)], s) {
			scheme = len(s)
			break
		}
	}
	if scheme == 0 {
		return 0, 0
	}
	j := i + scheme
	for j < len(text) && !isLinkEnd(text[j]) {
		j++
	}
	// «…contacts.», «…all,» — the full stop and the comma are the sentence's.
	for j > i+scheme && strings.ContainsRune(".,;:!?", rune(text[j-1])) {
		j--
	}
	if j <= i+scheme {
		return 0, 0
	}
	return i, j
}

// isLinkStart says whether a link may begin after b: a space, a bracket, the
// text's beginning.
func isLinkStart(b byte) bool {
	return b == ' ' || b == '\n' || b == '\t' || b == '(' || b == '[' || b == '<' || b == '"' || b == '\''
}

// isLinkEnd says whether b ends a link.
func isLinkEnd(b byte) bool {
	return b == ' ' || b == '\n' || b == '\t' || b == '<' || b == '>' || b == '"' || b == '\'' || b == ')' || b == ']'
}

// splitLink reads a link's words and where it goes: an address's own words,
// or — when the letter writes «words <address>» — the words before it.
func splitLink(link string) (shown, href string) {
	if u, err := url.Parse(link); err == nil && (u.Scheme == "http" || u.Scheme == "https" || u.Scheme == "mailto") {
		return link, link
	}
	return "", ""
}

// addressShown is where a link leads as the page shows it beside its words:
// the host and the path, «slovo.example/contacts»; a mailto: its address.
func addressShown(href string) string {
	u, err := url.Parse(href)
	if err != nil {
		return ""
	}
	if strings.EqualFold(u.Scheme, "mailto") {
		return strings.TrimPrefix(href, u.Scheme+":")
	}
	if u.Host == "" {
		return ""
	}
	return u.Host + u.Path
}

// htmlBlocks is an HTML letter as the blocks of a note (M-5): paragraphs,
// headings, lists, quotations, emphasis and links with their address; the
// styles, pictures and scripts are left out, and so is anything the letter
// only shows. It is a translation, not a retelling: what the letter says in
// paragraphs stays paragraphs. The second result is how many trailing blocks
// a last <footer> of the body contributes; they are the letter's muted foot.
func htmlBlocks(body []byte) ([]view.Block, int) {
	doc, err := xhtml.Parse(bytes.NewReader(body))
	if err != nil {
		return plainBlocks(string(body)), 0
	}
	root := findBody(doc)
	if root == nil {
		root = doc
	}
	blocks := htmlFlow(root)
	for c := root.LastChild; c != nil; c = c.PrevSibling {
		if c.Type != xhtml.ElementNode {
			continue
		}
		if c.DataAtom == atom.Footer {
			// Count the footer exactly as htmlFlow(root) rendered it: its
			// paragraphs may be one inline run in the parent block.
			foot := htmlBlock(c)
			if len(foot) > 0 && len(foot) < len(blocks) {
				return blocks, len(foot)
			}
		}
		break
	}
	return blocks, 0
}

// findBody is the <body> of a parsed document, or nil.
func findBody(n *xhtml.Node) *xhtml.Node {
	if n.Type == xhtml.ElementNode && n.DataAtom == atom.Body {
		return n
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if b := findBody(c); b != nil {
			return b
		}
	}
	return nil
}

// htmlBlockTags are the elements that make a block of their own: a letter's
// text is cut at them.
var htmlBlockTags = map[atom.Atom]bool{
	atom.P: true, atom.Div: true, atom.Section: true, atom.Article: true, atom.Header: true,
	atom.Footer: true, atom.Main: true, atom.Table: true, atom.Tr: true, atom.Ul: true,
	atom.Ol: true, atom.Li: true, atom.Blockquote: true, atom.H1: true, atom.H2: true,
	atom.H3: true, atom.H4: true, atom.H5: true, atom.H6: true, atom.Hr: true,
	atom.Center: true, atom.Address: true, atom.Dl: true, atom.Dt: true, atom.Dd: true,
}

// htmlSkip are the elements whose contents are not the letter's text.
var htmlSkip = map[atom.Atom]bool{
	atom.Head: true, atom.Style: true, atom.Script: true, atom.Title: true, atom.Meta: true,
	atom.Link: true, atom.Iframe: true, atom.Object: true, atom.Svg: true, atom.Video: true,
	atom.Audio: true, atom.Form: true, atom.Button: true, atom.Noscript: true,
}

// htmlFlow is a node's children as blocks: a run of words becomes a
// paragraph, every block element a block of its own.
func htmlFlow(n *xhtml.Node) []view.Block {
	var out []view.Block
	var run []view.Block
	flush := func() {
		if len(run) == 0 {
			return
		}
		out = append(out, view.Block{Kind: view.BlockPara, Children: trimRun(run)})
		run = nil
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		switch c.Type {
		case xhtml.TextNode:
			if s := collapse(c.Data); s != "" {
				run = append(run, view.Block{Kind: view.BlockPara, Text: view.Text(s)})
			}
		case xhtml.ElementNode:
			if htmlSkip[c.DataAtom] {
				continue
			}
			if !htmlBlockTags[c.DataAtom] {
				run = append(run, htmlInline(c)...)
				continue
			}
			flush()
			out = append(out, htmlBlock(c)...)
		}
	}
	flush()
	return out
}

// htmlBlock is one block element as blocks: a heading, a list with its items,
// a quotation, a rule — the rule gone, its place kept as a paragraph's gap —
// or, for anything else, the paragraph its parts make.
func htmlBlock(n *xhtml.Node) []view.Block {
	switch n.DataAtom {
	case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
		in := trimRun(htmlInlineChildren(n))
		if len(in) == 0 {
			return nil
		}
		level := int(n.DataAtom-atom.H1) + 1
		return []view.Block{{Kind: view.BlockHeading, Level: level, Children: in}}
	case atom.Ul, atom.Ol:
		var items []view.Block
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type == xhtml.ElementNode && c.DataAtom == atom.Li {
				items = append(items, htmlItem(c))
			}
		}
		if len(items) == 0 {
			return nil
		}
		return []view.Block{{Kind: view.BlockList, Children: items}}
	case atom.Blockquote:
		inner := htmlFlow(n)
		if len(inner) == 0 {
			return nil
		}
		return []view.Block{{Kind: view.BlockQuote, Children: inner}}
	case atom.Hr:
		return nil // a letter's rule has nothing to say in text
	default:
		in := trimRun(htmlInlineChildren(n))
		if len(in) == 0 {
			// A container (div, table row, cell) whose text is in blocks.
			return htmlFlow(n)
		}
		return []view.Block{{Kind: view.BlockPara, Children: in}}
	}
}

// htmlItem is one item of a list: its words and, nested in it, the list or
// the quotation it holds.
func htmlItem(n *xhtml.Node) view.Block {
	var kids []view.Block
	var run []view.Block
	flush := func() {
		if len(run) == 0 {
			return
		}
		kids = append(kids, view.Block{Kind: view.BlockPara, Children: trimRun(run)})
		run = nil
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		switch c.Type {
		case xhtml.TextNode:
			if s := collapse(c.Data); s != "" {
				run = append(run, view.Block{Kind: view.BlockPara, Text: view.Text(s)})
			}
		case xhtml.ElementNode:
			if htmlSkip[c.DataAtom] {
				continue
			}
			if htmlBlockTags[c.DataAtom] && c.DataAtom != atom.P && c.DataAtom != atom.Div {
				flush()
				kids = append(kids, htmlBlock(c)...)
				continue
			}
			run = append(run, htmlInline(c)...)
		}
	}
	flush()
	item := view.Block{Kind: view.BlockItem}
	if len(kids) == 1 && kids[0].Kind == view.BlockPara {
		return kids[0] // the item's line alone
	}
	item.Children = kids
	return item
}

// htmlInlineChildren is a block element's inline parts as one run.
func htmlInlineChildren(n *xhtml.Node) []view.Block {
	var out []view.Block
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		switch c.Type {
		case xhtml.TextNode:
			if s := collapse(c.Data); s != "" {
				out = append(out, view.Block{Kind: view.BlockPara, Text: view.Text(s)})
			}
		case xhtml.ElementNode:
			if htmlSkip[c.DataAtom] {
				continue
			}
			if htmlBlockTags[c.DataAtom] {
				// A block in a paragraph: its words still belong to the
				// paragraph's run, its own gaps going.
				out = append(out, htmlInlineChildren(c)...)
				continue
			}
			out = append(out, htmlInline(c)...)
		}
	}
	return out
}

// htmlInline is one inline element as the parts of a paragraph: emphasis,
// strong words, a link with its address, a line break; anything else is its
// children.
func htmlInline(n *xhtml.Node) []view.Block {
	switch n.DataAtom {
	case atom.Br:
		return []view.Block{{Kind: view.BlockPara, Text: view.Text("\n")}}
	case atom.Strong, atom.B:
		return marked(view.BlockStrong, n)
	case atom.Em, atom.I:
		return marked(view.BlockEmph, n)
	case atom.A:
		kids := trimRun(htmlInlineChildren(n))
		href := linkTarget(n)
		if href == "" || len(kids) == 0 {
			return kids // a link that may not go is its words
		}
		words := flatText(kids)
		if u, err := url.Parse(href); err == nil && strings.EqualFold(u.Scheme, "mailto") {
			return []view.Block{{Kind: view.BlockLink, Text: view.Text(words), Href: href, Address: addressShown(href)}}
		}
		return []view.Block{{Kind: view.BlockLink, Text: view.Text(words), Href: href, Address: addressShown(href)}}
	case atom.Img:
		return nil // a picture's place is not its words
	default:
		return htmlInlineChildren(n)
	}
}

// marked is an emphasis: its words under their face.
func marked(kind view.BlockKind, n *xhtml.Node) []view.Block {
	kids := trimRun(htmlInlineChildren(n))
	if len(kids) == 0 {
		return nil
	}
	if len(kids) == 1 && kids[0].Kind == view.BlockPara {
		return []view.Block{{Kind: kind, Text: kids[0].Text}}
	}
	return []view.Block{{Kind: kind, Children: kids}}
}

// linkTarget is where an <a> leads, or "" when it may not lead at all: only
// http and https with a host and mailto go (C-6.9); a relative address, a
// javascript: or a data: is words.
func linkTarget(n *xhtml.Node) string {
	var href string
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, "href") {
			href = strings.TrimSpace(a.Val)
		}
	}
	if href == "" {
		return ""
	}
	u, err := url.Parse(href)
	if err != nil {
		return ""
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		if u.Host == "" {
			return ""
		}
	case "mailto":
		if u.Opaque == "" && u.Path == "" {
			return ""
		}
	default:
		return ""
	}
	return href
}

// collapse makes one run of an HTML text node: its spaces and lines one
// space each, its ends trimmed; a run of only spaces is nothing.
func collapse(s string) string {
	var b strings.Builder
	space := false
	for _, r := range s {
		if r == '\n' || r == '\r' || r == '\t' || r == ' ' || r == '\u00a0' {
			space = b.Len() > 0
			continue
		}
		if space {
			b.WriteByte(' ')
			space = false
		}
		b.WriteRune(r)
	}
	return b.String()
}

// trimRun takes the empty runs off a paragraph's parts and its ends' spaces.
func trimRun(in []view.Block) []view.Block {
	var out []view.Block
	for _, b := range in {
		if b.Kind == view.BlockPara && len(b.Children) == 0 && strings.TrimSpace(string(b.Text)) == "" {
			continue
		}
		out = append(out, b)
	}
	if len(out) == 0 {
		return nil
	}
	if out[0].Kind == view.BlockPara && len(out[0].Children) == 0 {
		out[0].Text = view.Text(strings.TrimLeft(string(out[0].Text), " \n"))
	}
	if last := len(out) - 1; out[last].Kind == view.BlockPara && len(out[last].Children) == 0 {
		out[last].Text = view.Text(strings.TrimRight(string(out[last].Text), " \n"))
	}
	return out
}

// flatText is a run's words without their faces.
func flatText(in []view.Block) string {
	var b strings.Builder
	for _, x := range in {
		b.WriteString(string(x.Text))
		b.WriteString(flatText(x.Children))
	}
	return b.String()
}

// The text view of a letter written out as lines (carrel-mailbox.md M-7: a
// reply quotes the text view of the letter it answers). It is what the page
// shows, in words: a paragraph a line, an item of a list «— text», a
// quotation one level deeper, a link «words (address)», a blank line
// between blocks.

// textLine is one line of the text view and how deep it is quoted.
type textLine struct {
	depth int
	text  string
}

// TextLines is a letter's text view as lines, quotations marked with «> ».
func TextLines(blocks []view.Block) []string {
	var out []string
	for _, l := range linesOf(blocks, 0) {
		mark := strings.Repeat("> ", l.depth)
		out = append(out, strings.TrimRight(mark+l.text, " "))
	}
	// The blank lines at both ends are not part of the text.
	for len(out) > 0 && out[0] == "" {
		out = out[1:]
	}
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	return out
}

// linesOf is a run of blocks as lines, a blank one between neighbours.
func linesOf(blocks []view.Block, depth int) []textLine {
	var out []textLine
	for i, b := range blocks {
		if i > 0 {
			out = append(out, textLine{depth: depth})
		}
		out = append(out, linesOfBlock(b, depth)...)
	}
	return out
}

// linesOfBlock is one block as lines.
func linesOfBlock(b view.Block, depth int) []textLine {
	switch b.Kind {
	case view.BlockQuote:
		return linesOf(b.Children, depth+1)
	case view.BlockList:
		var out []textLine
		for i, item := range b.Children {
			if i > 0 {
				out = append(out, textLine{depth: depth})
			}
			out = append(out, itemLines(item, depth)...)
		}
		return out
	case view.BlockItem:
		return itemLines(b, depth)
	default:
		return wordsOf(b, depth)
	}
}

// itemLines is an item of a list: «— » before its first line.
func itemLines(b view.Block, depth int) []textLine {
	var lines []textLine
	if b.Kind == view.BlockItem {
		lines = linesOf(b.Children, depth)
	} else {
		lines = wordsOf(b, depth)
	}
	if len(lines) > 0 {
		lines[0].text = "— " + lines[0].text
	}
	return lines
}

// wordsOf is a block's own words: its inline parts joined, each line of
// them a line.
func wordsOf(b view.Block, depth int) []textLine {
	var out []textLine
	for _, ln := range strings.Split(inlineWords(b), "\n") {
		out = append(out, textLine{depth: depth, text: ln})
	}
	return out
}

// inlineWords is what a block says in one run: its words and the words of
// its inline parts.
func inlineWords(b view.Block) string {
	switch b.Kind {
	case view.BlockLink:
		words := string(b.Text)
		switch {
		case b.Address == "" || strings.Contains(words, b.Address):
			if words != "" {
				return words
			}
			return b.Href
		case words == "":
			return b.Address
		}
		return words + " (" + b.Address + ")"
	case view.BlockRow:
		var cells []string
		for _, c := range b.Children {
			cells = append(cells, inlineWords(c))
		}
		return strings.Join(cells, " | ")
	case view.BlockTask:
		box := "[ ]"
		if b.Checked {
			box = "[x]"
		}
		return box + " " + flatText(b.Children)
	}
	var s strings.Builder
	s.WriteString(string(b.Text))
	for _, c := range b.Children {
		s.WriteString(inlineWords(c))
	}
	return s.String()
}
