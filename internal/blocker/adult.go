package blocker

import "strings"

// internalAdultDomains is permanently enforced at the OS layer (/etc/hosts + proxy 403).
// Intentionally unexported and never exposed in Dashboard settings or status APIs.
var internalAdultDomains = []string{
	"pornhub.com",
	"pornhubpremium.com",
	"xvideos.com",
	"xvideos2.com",
	"xnxx.com",
	"xnxx2.com",
	"xhamster.com",
	"xhamster2.com",
	"xhamsterlive.com",
	"redtube.com",
	"youporn.com",
	"tube8.com",
	"spankbang.com",
	"eporner.com",
	"txxx.com",
	"tnaflix.com",
	"beeg.com",
	"hqporner.com",
	"daftsex.com",
	"sxyprn.com",
	"motherless.com",
	"brazzers.com",
	"bangbros.com",
	"realitykings.com",
	"naughtyamerica.com",
	"onlyfans.com",
	"fansly.com",
	"chaturbate.com",
	"stripchat.com",
	"bongacams.com",
	"livejasmin.com",
	"cam4.com",
	"myfreecams.com",
	"camsoda.com",
	"flirt4free.com",
	"rule34.xxx",
	"rule34video.com",
	"nhentai.net",
	"hanime.tv",
	"hentaihaven.xxx",
	"e-hentai.org",
	"exhentai.org",
	"literotica.com",
	"erome.com",
	"fapello.com",
	"coomer.su",
	"kemono.su",
	"youjizz.com",
	"jizzbunker.com",
	"drtuber.com",
	"sunporno.com",
	"porntrex.com",
	"anyporn.com",
	"ixxx.com",
	"thumbzilla.com",
	"gotporn.com",
	"4tube.com",
	"fuq.com",
	"porn.com",
	"sex.com",
}

var internalAdultHostTokens = []string{
	"porn",
	"xvideos",
	"xnxx",
	"xhamster",
	"redtube",
	"youporn",
	"spankbang",
	"chaturbate",
	"onlyfans",
	"brazzers",
	"hentai",
	"rule34",
	"stripchat",
	"bongacams",
	"livejasmin",
	"cam4",
	"eporner",
	"youjizz",
}

func isInternalAdultHost(host string) bool {
	if matchesAnyDomain(host, internalAdultDomains) {
		return true
	}
	for _, tld := range []string{".xxx", ".adult", ".porn", ".sex"} {
		if strings.HasSuffix(host, tld) {
			return true
		}
	}
	labels := strings.FieldsFunc(host, func(r rune) bool { return r == '.' || r == '-' })
	for _, lbl := range labels {
		for _, tok := range internalAdultHostTokens {
			if lbl == tok || strings.Contains(lbl, tok) {
				return true
			}
		}
	}
	return false
}
