package publicpage

import "strings"

// Device names the browser and system a user agent says it is, "Safari on
// iPhone", for a person who wants to know what opened a link.
func Device(userAgent string) string {
	browser, system := firstNamed(userAgent, browsers), firstNamed(userAgent, systems)
	switch {
	case browser == "" && system == "":
		return "Unknown device"
	case browser == "":
		return system
	case system == "":
		return browser
	}
	return browser + " on " + system
}

type named struct{ in, name string }

// Ordered: Edge and Opera also say Chrome, and Chrome also says Safari.
var (
	browsers = []named{
		{"Edg", "Edge"}, {"OPR/", "Opera"}, {"SamsungBrowser", "Samsung Internet"}, {"FxiOS", "Firefox"}, {"Firefox/", "Firefox"},
		{"CriOS", "Chrome"}, {"Chrome/", "Chrome"}, {"Safari/", "Safari"},
	}
	systems = []named{
		{"iPhone", "iPhone"}, {"iPad", "iPad"}, {"Android", "Android"}, {"Windows", "Windows"}, {"Mac OS X", "Mac"}, {"CrOS", "Chromebook"}, {"Linux", "Linux"},
	}
)

func firstNamed(userAgent string, list []named) string {
	for _, n := range list {
		if strings.Contains(userAgent, n.in) {
			return n.name
		}
	}
	return ""
}
