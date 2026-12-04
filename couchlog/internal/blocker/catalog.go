package blocker

// Level says how much of a service's advertising can be blocked from the
// outside, at the DNS level. It is honest on purpose: most ad-supported
// services stitch their ads into the video stream, where no DNS answer
// reaches them.
type Level string

const (
	// Effective: the ads come from third-party ad servers the app calls
	// before playing them. Blocking those names usually skips the ad (a few
	// seconds of black screen are normal while the player gives up).
	Effective Level = "effective"
	// Partial: the app calls ad servers for part of its inventory (bumpers,
	// banners, some mid-rolls); the rest arrives inside the video.
	Partial Level = "partial"
	// Tracking: the ads are part of the stream. All a DNS blocker can do is
	// stop the tracking and measurement around them.
	Tracking Level = "tracking"
)

// Service is one app in the Ads screen: its switch, how well it works, and
// the names it owns. The same service key is used by the dashboard's logos.
type Service struct {
	Key   string
	Name  string
	Level Level
	Note  string
	Own   []string // names only this service uses (in addition to Shared)
	Apps  []string // Android package names, to tell who is asking
	On    bool     // on when the master switch is first turned on
	WebOS string   // the LG app id, when it differs from the package
}

// Shared are the ad exchanges, verification scripts and data brokers that
// almost every free, ad-supported TV app calls. They are shared on purpose:
// a query for one of them is blocked when any service that uses them is on.
var Shared = []string{
	// Video ad serving and exchanges.
	"doubleclick.net", "googlesyndication.com", "googleadservices.com", "2mdn.net",
	"adnxs.com", "adsrvr.org", "rubiconproject.com", "pubmatic.com", "openx.net",
	"indexexchange.com", "spotxchange.com", "spotx.tv", "fwmrm.net", "freewheel.tv",
	"springserve.com", "tremorhub.com", "teads.tv", "innovid.com", "beachfront.com",
	"aniview.com", "connatix.com", "primis.tech", "smartadserver.com", "adform.net",
	"casalemedia.com", "33across.com", "sharethrough.com", "yieldmo.com",
	"rhythmone.com", "districtm.io", "1rx.io", "bidswitch.net", "sovrn.com",
	"lijit.com", "gumgum.com", "cedato.com", "unrulymedia.com", "amazon-adsystem.com",
	"criteo.com", "criteo.net", "taboola.com", "outbrain.com", "adsymptotic.com",
	"agkn.com", "mathtag.com", "rlcdn.com", "crwdcntrl.net",
	// Measurement and audience data.
	"scorecardresearch.com", "quantserve.com", "krxd.net", "demdex.net",
	"everesttech.net", "bluekai.com", "exelator.com", "imrworldwide.com",
	"doubleverify.com", "adsafeprotected.com", "moatads.com", "tidaltv.com",
	"google-analytics.com", "googletagmanager.com", "chartbeat.com",
}

// Services is the Ads screen, in display order. The order matters for
// attribution: a shared name belongs to the first service that lists it.
var Services = []Service{
	{
		Key: "tubi", Name: "Tubi", Level: Effective, On: true,
		Note: "Ad exchanges (FreeWheel, SpotX, Google IMA). Usually skips the ad; a black screen for a few seconds is normal.",
		Own:  []string{"ads.tubi.io", "ads.tubitv.com", "analytics.tubi.io", "events.tubi.io"},
		Apps: []string{"com.tubitv"},
	},
	{
		Key: "youtube", Name: "YouTube", Level: Partial,
		Note:  "Only banners and tracking: pre-rolls arrive inside the video. On the Android TV, installing SmartTube removes them for real.",
		Own:   []string{"youtube.2mdn.net", "static.doubleclick.net"},
		Apps:  []string{"com.google.android.youtube.tv"},
		WebOS: "youtube.leanback.v4",
	},
	{
		Key: "pluto", Name: "Pluto TV", Level: Effective,
		Note: "Free channels with third-party ad breaks; blocking them usually skips the break.",
		Own:  []string{"ads.pluto.tv", "analytics.pluto.tv"},
		Apps: []string{"tv.pluto.android"},
	},
	{
		Key: "vix", Name: "ViX", Level: Partial,
		Note: "Free tier ads come from exchanges and Google IMA; some breaks are stitched into the stream.",
		Own:  []string{"ads.vix.com", "analytics.vix.com"},
		Apps: []string{"com.univision.prendetv"},
	},
	{
		Key: "peacock", Name: "Peacock", Level: Partial,
		Note: "The free tier calls FreeWheel and Google IMA; paid-tier ads are stitched into the video.",
		Own:  []string{"ads.peacocktv.com"},
		Apps: []string{"com.peacocktv.peacockandroid"},
	},
	{
		Key: "clarovideo", Name: "Claro Video", Level: Partial,
		Note: "Ad breaks come from exchanges; some are part of the stream.",
		Own:  []string{"ads.clarovideo.com"},
		Apps: []string{"com.clarovideo.androidtv"},
	},
	{
		Key: "mercadoplay", Name: "Mercado Play", Level: Partial,
		Note: "Ad breaks come from exchanges; some are part of the stream.",
		Own:  []string{"ads.mercadoplay.com"},
		Apps: []string{"com.mercadolibre.mercadoplay"},
	},
	{
		Key: "prime", Name: "Prime Video", Level: Tracking,
		Note:  "The ad tier is stitched server-side: this only stops Amazon's ad tracking.",
		Own:   []string{"mads.amazon.com", "unagi.amazon.com"},
		Apps:  []string{"com.amazon.amazonvideo.livingroom"},
		WebOS: "amazon.html",
	},
	{
		Key: "disney", Name: "Disney+", Level: Tracking,
		Note:  "Ads are part of the stream; only Disney's ad tracking can be blocked.",
		Own:   []string{"ads.disney.com", "disneyadsales.com"},
		Apps:  []string{"com.disney.disneyplus"},
		WebOS: "com.disney.disneyplus",
	},
	{
		Key: "hbomax", Name: "HBO Max", Level: Tracking,
		Note:  "Ads are part of the stream; only tracking can be blocked.",
		Own:   []string{"ads.hbomax.com"},
		Apps:  []string{"com.wbd.stream", "com.hbo.hbonow"},
		WebOS: "com.hbomax.app",
	},
	{
		Key: "netflix", Name: "Netflix", Level: Tracking,
		Note:  "The ad tier is stitched server-side; blocking names would break playback, so only tracking is stopped.",
		Apps:  []string{"com.netflix.ninja"},
		WebOS: "netflix",
	},
	{
		Key: "crunchyroll", Name: "Crunchyroll", Level: Tracking,
		Note:  "Ads are part of the stream; only tracking can be blocked.",
		Own:   []string{"ads.crunchyroll.com"},
		Apps:  []string{"com.crunchyroll.crunchyroid"},
		WebOS: "crunchyroll",
	},
}

// ServiceByKey finds a service.
func ServiceByKey(key string) (Service, bool) {
	for _, s := range Services {
		if s.Key == key {
			return s, true
		}
	}
	return Service{}, false
}

// serviceForApp maps an Android package or an LG app id to the service key,
// so a blocked query is credited to what is playing when we know it.
func serviceForApp(app string) string {
	for _, s := range Services {
		for _, a := range s.Apps {
			if a == app {
				return s.Key
			}
		}
		if s.WebOS != "" && s.WebOS == app {
			return s.Key
		}
	}
	return ""
}

// ownerOf says which service a name belongs to: the first one that lists it,
// the shared ad exchanges being listed by every service that uses them.
func ownerOf(name string) string {
	for _, s := range Services {
		if contains(s.Own, name) {
			return s.Key
		}
	}
	if contains(Shared, name) {
		for _, s := range Services {
			if s.Level == Effective || s.Level == Partial {
				return s.Key
			}
		}
	}
	return ""
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
