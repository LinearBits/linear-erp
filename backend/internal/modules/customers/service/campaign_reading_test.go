package service

import (
	"bytes"
	"image/gif"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/modules/customers/repository"
	"github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/mailmarkup"
	"github.com/LinearBits/linear-erp/internal/platform/mailqueue"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/publicpage"
)

func TestPixelIsOneTransparentPixel(t *testing.T) {
	image, err := gif.DecodeAll(bytes.NewReader(pixel))
	if err != nil {
		t.Fatal(err)
	}
	if len(image.Image) != 1 || image.Config.Width != 1 || image.Config.Height != 1 {
		t.Fatalf("the image is %dx%d in %d frames", image.Config.Width, image.Config.Height, len(image.Image))
	}
	if _, _, _, alpha := image.Image[0].At(0, 0).RGBA(); alpha != 0 {
		t.Errorf("the pixel shows: alpha %d", alpha)
	}
}

func TestLinkKeys(t *testing.T) {
	seen := map[string]bool{}
	for range 200 {
		key := publicpage.NewToken(linkKeyBytes)
		if !isLinkKey(key) || len(key) != 22 || seen[key] {
			t.Fatalf("key %q", key)
		}
		seen[key] = true
	}
	secret, _ := publicpage.NewSecret()
	for _, bad := range []string{"", "x", strings.Repeat("A", 21), strings.Repeat("A", 23), strings.Repeat("!", 22), strings.Repeat("A", 21) + "/", "https://evil.example", secret} {
		if isLinkKey(bad) {
			t.Errorf("%q passes for a key", bad)
		}
	}
}

func TestCampaignLinksAreEachAddressOnce(t *testing.T) {
	campaign := repository.Campaign{
		Message:     "[Shop](https://nile.example/shop) and https://nile.example/blog and [again](https://nile.example/shop) [no](javascript:alert(1))",
		ButtonLabel: "  " + strings.Repeat("é", 300), ButtonURL: "https://nile.example/spring",
	}
	links := newCampaignLinks(campaign)
	if len(links) != 3 {
		t.Fatalf("links = %+v", links)
	}
	for i, want := range []string{"https://nile.example/shop|Shop", "https://nile.example/blog|", "https://nile.example/spring|" + strings.Repeat("é", maxLinkLabel)} {
		if got := links[i].URL + "|" + links[i].Label; got != want {
			t.Errorf("link %d = %q, want %q", i, got, want)
		}
		if !isLinkKey(links[i].Key) || (i > 0 && links[i].Key == links[i-1].Key) {
			t.Errorf("link %d has the key %q", i, links[i].Key)
		}
	}
	campaign.ButtonURL = "https://nile.example/shop"
	if again := campaignLinks(campaign); len(again) != 2 {
		t.Errorf("a button to an address of the message is a link of its own: %+v", again)
	}
	campaign.Message, campaign.ButtonURL = "No links", ""
	if none := campaignLinks(campaign); len(none) != 0 {
		t.Errorf("links of a mail without any: %+v", none)
	}
}

func testCampaigns() *Campaigns {
	return &Campaigns{deps: pluginkit.ServiceDeps{Config: config.Config{AppBaseURL: "https://erp.example/erp"}}}
}

// The mail a reader gets counts through this server, in its HTML only, and only
// for the addresses the campaign was started with. The name of the reader is
// text wherever it stands.
func TestCampaignMail(t *testing.T) {
	c := testCampaigns()
	campaign := repository.Campaign{
		Subject: "Spring for {name}", Message: "Dear {name},\n\nSee [our shop](https://nile.example/shop) or https://nile.example/late.",
		ButtonLabel: "See them", ButtonURL: "https://nile.example/spring", Counts: true,
	}
	sender := mailqueue.Company{Name: "Nile"}
	name := `<b>Dina</b> **x** [y](https://evil.example)`
	doc := mailmarkup.Parse(campaign.Message)

	plain, err := c.mail(sender, campaign, doc, name, "stop-secret", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`Dear &lt;b&gt;Dina&lt;/b&gt; **x** [y](https://evil.example),`,
		`<a href="https://nile.example/shop" style="color:`,
		`<a href="https://nile.example/spring" style="display:inline-block`,
		`href="https://erp.example/erp/stop-emails#stop-secret"`,
	} {
		if !strings.Contains(plain.HTML, want) {
			t.Errorf("a mail that counts nothing is missing %q", want)
		}
	}
	if strings.Contains(plain.HTML, "campaign-mail") || strings.Contains(plain.HTML, "<img") || strings.Contains(plain.HTML, `href="https://evil.example`) {
		t.Errorf("a mail that counts nothing counts, or the reader's name made a link:\n%s", plain.HTML)
	}
	if plain.Subject != "Spring for <b>Dina</b> **x** [y](https://evil.example)" || plain.UnsubscribeURL != "https://erp.example/api/v1/public/stop-emails/stop-secret" {
		t.Errorf("subject %q, unsubscribe %q", plain.Subject, plain.UnsubscribeURL)
	}

	read := &reading{secret: "reader-secret", links: map[string]string{"https://nile.example/shop": "KEY-SHOP", "https://nile.example/spring": "KEY-SPRING"}}
	counted, err := c.mail(sender, campaign, doc, name, "stop-secret", read)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`<a href="https://erp.example/api/v1/public/campaign-mail/l/KEY-SHOP/reader-secret" style="color:`,
		`<a href="https://erp.example/api/v1/public/campaign-mail/l/KEY-SPRING/reader-secret" style="display:inline-block`,
		`<img src="https://erp.example/api/v1/public/campaign-mail/o/reader-secret" width="1" height="1" alt=""`,
		// An address the campaign did not start with is not sent through.
		`<a href="https://nile.example/late" style="color:`,
		// What stops the mail is never counted.
		`href="https://erp.example/erp/stop-emails#stop-secret"`,
	} {
		if !strings.Contains(counted.HTML, want) {
			t.Errorf("a mail that counts is missing %q in:\n%s", want, counted.HTML)
		}
	}
	if strings.Contains(counted.Text, "campaign-mail") || strings.Contains(counted.Text, "reader-secret") {
		t.Errorf("the text counts:\n%s", counted.Text)
	}
	for _, want := range []string{"our shop (https://nile.example/shop)", "See them: https://nile.example/spring", "Dear <b>Dina</b> **x** [y](https://evil.example),"} {
		if !strings.Contains(counted.Text, want) {
			t.Errorf("the text is missing %q in:\n%s", want, counted.Text)
		}
	}
	if counted.UnsubscribeURL != plain.UnsubscribeURL || strings.Contains(counted.UnsubscribeURL, "reader-secret") {
		t.Errorf("unsubscribe %q", counted.UnsubscribeURL)
	}
}

func ask(router http.Handler, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

// The image is the same answer for nonsense and past the limit of requests: a
// mail must never show a broken picture, and nobody learns anything from it.
// None of these tokens can be one, so no database is asked.
func TestOpenRouteAlwaysAnswersTheImage(t *testing.T) {
	router := chi.NewRouter()
	testCampaigns().MountReading(router)
	first := ask(router, "/campaign-mail/o/x")
	if first.Code != http.StatusOK || !bytes.Equal(first.Body.Bytes(), pixel) || first.Header().Get("Content-Type") != "image/gif" ||
		!strings.Contains(first.Header().Get("Cache-Control"), "no-store") {
		t.Fatalf("answer %d %v", first.Code, first.Header())
	}
	for i := range opensPerMinute + 50 {
		token := []string{"x", strings.Repeat("A", 42), strings.Repeat("A", 44), "a.b", "%3Cscript%3E"}[i%5]
		got := ask(router, "/campaign-mail/o/"+token)
		if got.Code != first.Code || !bytes.Equal(got.Body.Bytes(), pixel) || len(got.Header()) != len(first.Header()) {
			t.Fatalf("request %d for %q: %d %v", i, token, got.Code, got.Header())
		}
	}
	post := httptest.NewRecorder()
	router.ServeHTTP(post, httptest.NewRequest(http.MethodPost, "/campaign-mail/o/x", nil))
	if post.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST answers %d", post.Code)
	}
}

// A link whose key cannot be one is refused before anything is looked up, in
// the same words whatever it was, and never sends the reader anywhere; a flood
// from one address is held back.
func TestClickRouteRefusesWhatIsNoKey(t *testing.T) {
	router := chi.NewRouter()
	testCampaigns().MountReading(router)
	secret, _ := publicpage.NewSecret()
	first := ask(router, "/campaign-mail/l/x/"+secret)
	if first.Code != http.StatusNotFound || first.Body.String() != "This link does not work any more.\n" || !strings.HasPrefix(first.Header().Get("Content-Type"), "text/plain") {
		t.Fatalf("answer %d %q", first.Code, first.Body.String())
	}
	for _, key := range []string{
		strings.Repeat("A", 21), strings.Repeat("A", 23), secret, "https:%2F%2Fevil.example", "%2F%2Fevil.example", "..%2F..%2Fadmin",
		strings.Repeat("A", 21) + "%0d", "evil.example",
	} {
		for _, query := range []string{"", "?url=https://evil.example", "?to=//evil.example&next=https://evil.example"} {
			got := ask(router, "/campaign-mail/l/"+key+"/"+secret+query)
			if got.Code != http.StatusNotFound || got.Body.String() != first.Body.String() || got.Header().Get("Location") != "" {
				t.Errorf("%s%s: %d %q to %q", key, query, got.Code, got.Body.String(), got.Header().Get("Location"))
			}
			if !strings.Contains(got.Header().Get("Cache-Control"), "no-store") {
				t.Errorf("%s%s may be kept: %v", key, query, got.Header())
			}
		}
	}
	limited := false
	for range clicksPerMinute + 10 {
		limited = limited || ask(router, "/campaign-mail/l/x/"+secret).Code == http.StatusTooManyRequests
	}
	if !limited {
		t.Error("one address may ask without end")
	}
}
