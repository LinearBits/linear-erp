package mailmarkup

import (
	"regexp"
	"strings"
	"testing"
	"time"
)

func render(source string) Rendered { return Parse(source).Render(Options{}) }

func TestRenderHTML(t *testing.T) {
	for _, tc := range []struct{ name, in, want string }{
		{"one line", "Hello", `<p dir="auto" style="margin:0;white-space:pre-wrap">Hello</p>`},
		{"lines of a paragraph", "Dear Dina,\nnew offers.", `<p dir="auto" style="margin:0;white-space:pre-wrap">Dear Dina,<br>new offers.</p>`},
		{"two paragraphs", "One\n\nTwo", `<p dir="auto" style="margin:0;white-space:pre-wrap">One</p><p dir="auto" style="margin:24px 0 0;white-space:pre-wrap">Two</p>`},
		{"more empty lines", "One\n\n\n\nTwo", `<p dir="auto" style="margin:0;white-space:pre-wrap">One</p><p dir="auto" style="margin:72px 0 0;white-space:pre-wrap">Two</p>`},
		{"windows line ends", "One\r\nTwo\rThree", `<p dir="auto" style="margin:0;white-space:pre-wrap">One<br>Two<br>Three</p>`},
		{"indent is kept", "Total:\n    12.50", `<p dir="auto" style="margin:0;white-space:pre-wrap">Total:<br>    12.50</p>`},
		{"bold", "A **big** sale", `<p dir="auto" style="margin:0;white-space:pre-wrap">A <strong>big</strong> sale</p>`},
		{"italic", "A *small* sale", `<p dir="auto" style="margin:0;white-space:pre-wrap">A <em>small</em> sale</p>`},
		{"italic in bold", "**big *and* loud**", `<p dir="auto" style="margin:0;white-space:pre-wrap"><strong>big </strong><strong><em>and</em></strong><strong> loud</strong></p>`},
		{"bold in italic", "*a **b** c*", `<p dir="auto" style="margin:0;white-space:pre-wrap"><em>a </em><strong><em>b</em></strong><em> c</em></p>`},
		{"three stars", "***both***", `<p dir="auto" style="margin:0;white-space:pre-wrap"><strong><em>both</em></strong></p>`},
		{"bold ends in italic", "**a *b***", `<p dir="auto" style="margin:0;white-space:pre-wrap"><strong>a </strong><strong><em>b</em></strong></p>`},
		{"heading", "# Spring\nNew things", `<h2 dir="auto" style="margin:0;font-size:19px;font-weight:600;line-height:1.35">Spring</h2><p dir="auto" style="margin:0px 0 0;white-space:pre-wrap">New things</p>`},
		{"small heading", "Hello\n\n## For you", `<p dir="auto" style="margin:0;white-space:pre-wrap">Hello</p><h3 dir="auto" style="margin:24px 0 0;font-size:16px;font-weight:600;line-height:1.5">For you</h3>`},
		{"bullets", "This week:\n- apples\n- *red* pears\nSee you", `<p dir="auto" style="margin:0;white-space:pre-wrap">This week:</p><ul style="margin:0px 0 0;padding:0 0 0 24px"><li dir="auto" style="margin:0">apples</li><li dir="auto" style="margin:0"><em>red</em> pears</li></ul><p dir="auto" style="margin:0px 0 0;white-space:pre-wrap">See you</p>`},
		{"star bullets", "* one\n* two", `<ul style="margin:0;padding:0 0 0 24px"><li dir="auto" style="margin:0">one</li><li dir="auto" style="margin:0">two</li></ul>`},
		{"an item goes on", "- one\n  more\n- two", `<ul style="margin:0;padding:0 0 0 24px"><li dir="auto" style="margin:0">one<br>more</li><li dir="auto" style="margin:0">two</li></ul>`},
		{"numbers", "1. one\n2. two", `<ol style="margin:0;padding:0 0 0 24px"><li dir="auto" style="margin:0">one</li><li dir="auto" style="margin:0">two</li></ol>`},
		{"numbers from three", "3) three\n4) four", `<ol start="3" style="margin:0;padding:0 0 0 24px"><li dir="auto" style="margin:0">three</li><li dir="auto" style="margin:0">four</li></ol>`},
		{"link", "See [our shop](https://nile.example/a?b=1&c=2).", `<p dir="auto" style="margin:0;white-space:pre-wrap">See <a href="https://nile.example/a?b=1&amp;c=2" style="text-decoration:underline">our shop</a>.</p>`},
		{"bold link", "**[Shop](https://nile.example)**", `<p dir="auto" style="margin:0;white-space:pre-wrap"><a href="https://nile.example" style="text-decoration:underline"><strong>Shop</strong></a></p>`},
		{"link with bold words", "[the **best** shop](https://nile.example)", `<p dir="auto" style="margin:0;white-space:pre-wrap"><a href="https://nile.example" style="text-decoration:underline">the <strong>best</strong> shop</a></p>`},
		{"link with brackets in its address", "[x](https://nile.example/a_(b))", `<p dir="auto" style="margin:0;white-space:pre-wrap"><a href="https://nile.example/a_(b)" style="text-decoration:underline">x</a></p>`},
		{"bare address", "Go to https://nile.example/spring.", `<p dir="auto" style="margin:0;white-space:pre-wrap">Go to <a href="https://nile.example/spring" style="text-decoration:underline">https://nile.example/spring</a>.</p>`},
		{"bare address in brackets", "(see http://nile.example/a_(b))", `<p dir="auto" style="margin:0;white-space:pre-wrap">(see <a href="http://nile.example/a_(b)" style="text-decoration:underline">http://nile.example/a_(b)</a>)</p>`},
		{"bare address with a list in it", "https://nile.example/?tags[]=a", `<p dir="auto" style="margin:0;white-space:pre-wrap"><a href="https://nile.example/?tags[]=a" style="text-decoration:underline">https://nile.example/?tags[]=a</a></p>`},

		{"html is text", "Dear Dina,\n<b>new</b> offers & more", `<p dir="auto" style="margin:0;white-space:pre-wrap">Dear Dina,<br>&lt;b&gt;new&lt;/b&gt; offers &amp; more</p>`},
		{"script", `<script>alert("x")</script>`, `<p dir="auto" style="margin:0;white-space:pre-wrap">&lt;script&gt;alert(&#34;x&#34;)&lt;/script&gt;</p>`},
		{"script in bold", "**<img src=x onerror=alert(1)>**", `<p dir="auto" style="margin:0;white-space:pre-wrap"><strong>&lt;img src=x onerror=alert(1)&gt;</strong></p>`},
		{"script as link words", `[<script>](https://nile.example)`, `<p dir="auto" style="margin:0;white-space:pre-wrap"><a href="https://nile.example" style="text-decoration:underline">&lt;script&gt;</a></p>`},
		{"javascript link", "[click](javascript:alert(1))", `<p dir="auto" style="margin:0;white-space:pre-wrap">[click](javascript:alert(1))</p>`},
		{"javascript link in capitals", "[click](JaVaScRiPt:alert(1))", `<p dir="auto" style="margin:0;white-space:pre-wrap">[click](JaVaScRiPt:alert(1))</p>`},
		{"data link", "[click](data:text/html;base64,PHNjcmlwdD4=)", `<p dir="auto" style="margin:0;white-space:pre-wrap">[click](data:text/html;base64,PHNjcmlwdD4=)</p>`},
		{"link without a host", "[click](https:///x) [y](//evil.example) [z](/local)", `<p dir="auto" style="margin:0;white-space:pre-wrap">[click](https:///x) [y](//evil.example) [z](/local)</p>`},
		{"quote in an address", `[x](https://nile.example/"onmouseover="alert(1))`, `<p dir="auto" style="margin:0;white-space:pre-wrap">[x](<a href="https://nile.example/" style="text-decoration:underline">https://nile.example/</a>&#34;onmouseover=&#34;alert(1))</p>`},
		{"space in an address", "[x](https://nile.example/a b)", `<p dir="auto" style="margin:0;white-space:pre-wrap">[x](<a href="https://nile.example/a" style="text-decoration:underline">https://nile.example/a</a> b)</p>`},
		{"address that only starts like one", "xhttps://nile.example and https:// and http://", `<p dir="auto" style="margin:0;white-space:pre-wrap">xhttps://nile.example and https:// and http://</p>`},
		{"control characters", "a\x00b\x1bc\x7f", `<p dir="auto" style="margin:0;white-space:pre-wrap">abc</p>`},
		{"broken utf-8", "a\xffb", `<p dir="auto" style="margin:0;white-space:pre-wrap">a` + "\uFFFD" + `b</p>`},

		{"a star alone", "2 * 3 * 4 and 5*3*2", `<p dir="auto" style="margin:0;white-space:pre-wrap">2 * 3 * 4 and 5*3*2</p>`},
		{"a footnote star", "Free delivery*\n*from 50", `<p dir="auto" style="margin:0;white-space:pre-wrap">Free delivery*<br>*from 50</p>`},
		{"bold that is not closed", "**never closed and *neither", `<p dir="auto" style="margin:0;white-space:pre-wrap">**never closed and *neither</p>`},
		{"stars with nothing in them", "**** and ** ** and * *", `<p dir="auto" style="margin:0;white-space:pre-wrap">**** and ** ** and * *</p>`},
		{"link that is not closed", "[never closed](https://nile.example", `<p dir="auto" style="margin:0;white-space:pre-wrap">[never closed](<a href="https://nile.example" style="text-decoration:underline">https://nile.example</a></p>`},
		{"brackets alone", "[] [x] [x]() [[x]]", `<p dir="auto" style="margin:0;white-space:pre-wrap">[] [x] [x]() [[x]]</p>`},
		{"link in a link", "[a [b](https://b.example)](https://a.example)", `<p dir="auto" style="margin:0;white-space:pre-wrap">[a <a href="https://b.example" style="text-decoration:underline">b</a>](<a href="https://a.example" style="text-decoration:underline">https://a.example</a>)</p>`},
		{"a hash that is no heading", "#1 seller\n### too deep\n#", `<p dir="auto" style="margin:0;white-space:pre-wrap">#1 seller<br>### too deep<br>#</p>`},
		{"a dash that is no list", "-5 degrees\n-\n--", `<p dir="auto" style="margin:0;white-space:pre-wrap">-5 degrees<br>-<br>--</p>`},
		{"a number inside a paragraph", "We are open from 9 to\n5. Come by", `<p dir="auto" style="margin:0;white-space:pre-wrap">We are open from 9 to<br>5. Come by</p>`},
		{"a year is no list", "2026. A good year", `<p dir="auto" style="margin:0;white-space:pre-wrap">2026. A good year</p>`},
		{"words without spaces", "这是**重要**的", `<p dir="auto" style="margin:0;white-space:pre-wrap">这是<strong>重要</strong>的</p>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := string(render(tc.in).HTML); got != tc.want {
				t.Errorf("Parse(%q) as HTML\n got: %s\nwant: %s", tc.in, got, tc.want)
			}
		})
	}
}

func TestRenderText(t *testing.T) {
	for _, tc := range []struct{ name, in, want string }{
		{"marks are left out", "# Spring\n\nA **big** and *small* sale", "Spring\n\nA big and small sale"},
		{"lists", "* one\n* two\n\n3. three\n4. four\n   more", "- one\n- two\n\n3. three\n4. four\n  more"},
		{"a link shows where it goes", "See [our shop](https://nile.example/a) or https://nile.example/b.", "See our shop (https://nile.example/a) or https://nile.example/b."},
		{"a link named by its address", "[https://nile.example](https://nile.example)", "https://nile.example"},
		{"html stays as typed", "<b>new</b> & more", "<b>new</b> & more"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := render(tc.in).Text; got != tc.want {
				t.Errorf("Parse(%q) as text\n got: %q\nwant: %q", tc.in, got, tc.want)
			}
		})
	}
}

// A message that was written before there were marks reads the same: its text
// is what was typed, and every line stands where it stood.
func TestPlainMessagesStayAsTheyWere(t *testing.T) {
	for _, plain := range []string{
		"Dear {name},\n<b>new</b> offers.",
		"Hello,\n\nWe are open again.\n\n\nSee you soon,\nThe Nile team",
		"Prices:\n  Tea     2.50\n  Coffee  3.00\n\n- no card fee\n- free parking",
		"1. Come in\n2. Say hello",
		"Free delivery*\n\n*on orders over 50",
		"Reply to this mail, or call 010 5*3*2.",
	} {
		got := render(plain)
		if got.Text != plain {
			t.Errorf("text of %q = %q", plain, got.Text)
		}
		if strings.ContainsAny(string(got.HTML), "*") != strings.Contains(plain, "*") || strings.Contains(string(got.HTML), "<strong>") || strings.Contains(string(got.HTML), "<em>") {
			t.Errorf("%q got marks it did not ask for: %s", plain, got.HTML)
		}
	}
}

func TestWordsAndHref(t *testing.T) {
	doc := Parse("Dear {name},\n**{name}**, see [the {name} page](https://nile.example/{name}) or https://nile.example/{name}")
	got := doc.Render(Options{
		Words: func(s string) string {
			return strings.ReplaceAll(s, "{name}", "<Dina> **x** [y](https://evil.example)")
		},
		Href:      func(s string) string { return "https://count.example/?to=" + s + `"&x` },
		LinkColor: "#2563eb",
	})
	want := `<p dir="auto" style="margin:0;white-space:pre-wrap">Dear &lt;Dina&gt; **x** [y](https://evil.example),<br>` +
		`<strong>&lt;Dina&gt; **x** [y](https://evil.example)</strong>, see ` +
		`<a href="https://count.example/?to=https://nile.example/{name}&#34;&amp;x" style="color:#2563eb;text-decoration:underline">the &lt;Dina&gt; **x** [y](https://evil.example) page</a> or ` +
		`<a href="https://count.example/?to=https://nile.example/{name}&#34;&amp;x" style="color:#2563eb;text-decoration:underline">https://nile.example/{name}</a></p>`
	if string(got.HTML) != want {
		t.Errorf("html\n got: %s\nwant: %s", got.HTML, want)
	}
	wantText := "Dear <Dina> **x** [y](https://evil.example),\n<Dina> **x** [y](https://evil.example), see the <Dina> **x** [y](https://evil.example) page (https://nile.example/{name}) or https://nile.example/{name}"
	if got.Text != wantText {
		t.Errorf("text\n got: %q\nwant: %q", got.Text, wantText)
	}
	if bad := Parse("[x](https://nile.example)").Render(Options{LinkColor: `red" onclick="x`}); strings.Contains(string(bad.HTML), "onclick") {
		t.Errorf("a color that is none got through: %s", bad.HTML)
	}
}

func TestLinks(t *testing.T) {
	got := Parse("[Shop](https://nile.example/shop) and https://nile.example/b\n\n- [again](https://nile.example/shop)\n- [**New** things](https://nile.example/new) [no](javascript:x)").Links()
	want := []Link{{"https://nile.example/shop", "Shop"}, {"https://nile.example/b", ""}, {"https://nile.example/new", "New things"}}
	if len(got) != len(want) {
		t.Fatalf("links = %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("link %d = %v, want %v", i, got[i], want[i])
		}
	}
}

func TestAddress(t *testing.T) {
	for address, want := range map[string]bool{
		"https://nile.example":                    true,
		"http://nile.example/a?b=c#d":             true,
		"HTTPS://NILE.EXAMPLE/":                   true,
		"https://user@nile.example:8443/":         true,
		"":                                        false,
		"nile.example":                            false,
		"//nile.example":                          false,
		"/erp/customers":                          false,
		"https://":                                false,
		"https:///path":                           false,
		"https://:443":                            false,
		"javascript:alert(1)":                     false,
		"JAVASCRIPT://nile.example/%0aalert(1)":   false,
		"data:text/html,<script>":                 false,
		"vbscript:msgbox(1)":                      false,
		"file:///etc/passwd":                      false,
		"mailto:dina@example.com":                 false,
		"ftp://nile.example":                      false,
		"https://nile.example/a b":                false,
		"https://nile.example/\nSet-Cookie: x=1":  false,
		"https://nile.example/\r\nLocation: evil": false,
		"https://nile.example/\x00":               false,
		"https://nile.example/\"x":                false,
		"https://nile.example/<x>":                false,
		"https://nile.example\\@evil.example":     false,
		" https://nile.example":                   false,
		"https://nile.example/%zz":                false,
		"https://" + strings.Repeat("a", MaxAddress) + ".example": false,
	} {
		if got := Address(address); got != want {
			t.Errorf("Address(%q) = %v, want %v", address, got, want)
		}
	}
}

var (
	ownTags  = regexp.MustCompile(`</?(p|h2|h3|ul|ol|li|strong|em|br)( (dir="auto"|start="\d+"|style="[a-z0-9:;. -]+"))*>|</a>`)
	ownLinks = regexp.MustCompile(`<a href="(https?://[^"<> ]*)" style="text-decoration:underline">`)
)

// Whatever is typed, the HTML holds the tags of this package and nothing else
// that a mail program could read as a tag, and every link goes to the web.
func TestNoHTMLOfTheWriterGetsThrough(t *testing.T) {
	hostile := []string{
		`<script>alert(1)</script>`,
		`<img src=x onerror=alert(1)>`,
		`<a href="javascript:alert(1)">x</a>`,
		`</p></td></tr></table><h1>Pay here</h1>`,
		`<!-- --><style>*{display:none}</style>`,
		`**<b>**</b> *<i>* [<u>](https://nile.example/<u>)`,
		`[x](https://nile.example/"><script>alert(1)</script>)`,
		`[x](https://nile.example/'onmouseover='alert(1))`,
		`[x](javascript:alert(1)) [y](JAVASCRIPT:alert(1)) [z](vbscript:x) [d](data:text/html,<b>)`,
		`[x](https://nile.example) javascript:alert(1) https://nile.example/"onload="x`,
		"[x](https://nile.example/\x00\"><b>)",
		`https://nile.example/<script>alert(1)</script>`,
		`# <script>` + "\n" + `## <style>` + "\n" + `- <li onclick=x>` + "\n" + `1. </ol><script>`,
		`&lt;script&gt; &#60;script&#62; &amp;lt;`,
		"\u202e<script>\u2028<b>\u2029</b>",
		strings.Repeat("**[*", 300) + strings.Repeat("*](https://x.example)**", 300),
		strings.Repeat("[", 2000) + strings.Repeat("](https://nile.example/<)", 2000),
		strings.Repeat("<", 5000) + strings.Repeat("*a ", 2000),
	}
	for _, source := range hostile {
		for _, part := range []string{source, strings.ReplaceAll(source, " ", "\n"), "- " + source, "# " + source, "**" + source + "**"} {
			out := string(Parse(part).Render(Options{}).HTML)
			for _, link := range ownLinks.FindAllStringSubmatch(out, -1) {
				if target := strings.NewReplacer("&amp;", "&", "&#39;", "'").Replace(link[1]); !Address(target) {
					t.Errorf("a link of %q goes to %q", part, target)
				}
			}
			left := ownTags.ReplaceAllString(ownLinks.ReplaceAllString(out, ""), "")
			if strings.ContainsAny(left, "<>\"") {
				t.Errorf("%q leaves HTML behind: %.300s", part, left)
			}
		}
	}
}

// A long line, or thousands of marks that open and never close, are read in
// the time a request can wait.
func TestLongAndUnclosedInputIsReadQuickly(t *testing.T) {
	long := strings.Repeat("word ", 40000)
	for name, source := range map[string]string{
		"one long line":      long,
		"one long bold line": "**" + long + "end**",
		"stars never closed": strings.Repeat("*a ", 14000),
		"bold never closed":  strings.Repeat("**a ", 10000),
		"brackets":           strings.Repeat("[", 40000),
		"half links":         strings.Repeat("[a](", 10000),
		"addresses":          strings.Repeat("https://nile.example/a ", 2000),
		"deep":               strings.Repeat("**a *b [c", 4000),
	} {
		started := time.Now()
		got := Parse(source).Render(Options{})
		if took := time.Since(started); took > 2*time.Second {
			t.Errorf("%s took %s", name, took)
		}
		if got.Text == "" || got.HTML == "" {
			t.Errorf("%s rendered nothing", name)
		}
	}
	if got := render("**" + long + "end**").HTML; !strings.HasPrefix(string(got), `<p dir="auto" style="margin:0;white-space:pre-wrap"><strong>word `) {
		t.Errorf("a long bold line is not bold: %.80s", got)
	}
}

func FuzzRender(f *testing.F) {
	for _, seed := range []string{"**a** *b* [c](https://d.example)", "# h\n- i\n1. n", "<script>", "[x](javascript:alert(1))", "https://nile.example/a_(b)."} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, source string) {
		out := string(Parse(source).Render(Options{}).HTML)
		left := ownTags.ReplaceAllString(ownLinks.ReplaceAllString(out, ""), "")
		if strings.ContainsAny(left, "<>\"") {
			t.Errorf("%q leaves HTML behind: %.300s", source, left)
		}
	})
}
