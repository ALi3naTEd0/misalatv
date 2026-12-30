package api

import "strings"

// Service groups apps the way people think of them: Netflix on the TV and
// Netflix in the browser are one service.
type ServiceInfo struct {
	Key  string `json:"key"`  // netflix, hbomax, plex, youtube, tubi, or the app id
	Name string `json:"name"` // Netflix, HBO Max, ...
	// Free is how the service is paid for when it is not a subscription:
	// "library" (Plex, your own files), "free", "ads"; "" = you pay for it.
	Free string `json:"free,omitempty"`
	// Plan is what a free service sells on top (Plex Pass, YouTube Premium):
	// yours to say you pay for, never asked. "" = it sells nothing.
	Plan string `json:"plan,omitempty"`
}

var known = []struct {
	match []string
	info  ServiceInfo
}{
	{[]string{"netflix"}, ServiceInfo{Key: "netflix", Name: "Netflix"}},
	{[]string{"hbo", "wbd"}, ServiceInfo{Key: "hbomax", Name: "HBO Max"}},
	{[]string{"plex", "plezy"}, ServiceInfo{Key: "plex", Name: "Plex", Free: "library", Plan: "Plex Pass"}},
	{[]string{"jellyfin"}, ServiceInfo{Key: "jellyfin", Name: "Jellyfin", Free: "library"}},
	{[]string{"kodi"}, ServiceInfo{Key: "kodi", Name: "Kodi", Free: "library"}},
	{[]string{"emby"}, ServiceInfo{Key: "emby", Name: "Emby", Free: "library", Plan: "Emby Premiere"}},
	{[]string{"player.", "vlc", "mpv"}, ServiceInfo{Key: "files", Name: "Your files", Free: "library"}},
	{[]string{"youtube"}, ServiceInfo{Key: "youtube", Name: "YouTube", Free: "free", Plan: "YouTube Premium"}},
	{[]string{"tubi"}, ServiceInfo{Key: "tubi", Name: "Tubi", Free: "ads"}},
	{[]string{"disney"}, ServiceInfo{Key: "disney", Name: "Disney+"}},
	{[]string{"appletv", "apple tv", "apple"}, ServiceInfo{Key: "appletv", Name: "Apple TV+"}}, // before Amazon: com.apple.atve.amazon.appletv
	{[]string{"amazon", "primevideo", "prime video", "prime"}, ServiceInfo{Key: "prime", Name: "Prime Video"}},
	{[]string{"hulu"}, ServiceInfo{Key: "hulu", Name: "Hulu"}},
	{[]string{"peacock"}, ServiceInfo{Key: "peacock", Name: "Peacock"}},
	{[]string{"starz"}, ServiceInfo{Key: "starz", Name: "STARZ"}},
	{[]string{"paramount"}, ServiceInfo{Key: "paramount", Name: "Paramount+"}},
	{[]string{"crunchyroll"}, ServiceInfo{Key: "crunchyroll", Name: "Crunchyroll"}},
	{[]string{"pluto"}, ServiceInfo{Key: "pluto", Name: "Pluto TV", Free: "ads"}},
	{[]string{"vix"}, ServiceInfo{Key: "vix", Name: "ViX", Free: "ads", Plan: "ViX Premium"}},
	{[]string{"mubi"}, ServiceInfo{Key: "mubi", Name: "MUBI"}},
	{[]string{"usanetwork", "usatv"}, ServiceInfo{Key: "usanetwork", Name: "USA Network"}},
	{[]string{"web.nrk", "nrk tv", "no.nrk"}, ServiceInfo{Key: "nrk", Name: "NRK TV", Free: "free"}},
	{[]string{"channel4"}, ServiceInfo{Key: "channel4", Name: "Channel 4", Free: "ads", Plan: "Channel 4+"}},
	{[]string{"cbc"}, ServiceInfo{Key: "cbcgem", Name: "CBC Gem", Free: "ads", Plan: "CBC Gem Premium"}},
}

// notAService says whether an app is not one you watch on: JustWatch, the
// launcher, settings, the app store. Its time is not a service's.
func notAService(appID string) bool {
	a := strings.ToLower(appID)
	for _, m := range []string{"justwatch", "tvlauncher", "leanbacklauncher", "launcherx", "tv.settings", "com.android.settings", "com.android.vending"} {
		if strings.Contains(a, m) {
			return true
		}
	}
	return false
}

// ServiceOf names the service behind an app id / name on any device.
func ServiceOf(appID, appName string) ServiceInfo {
	s := strings.ToLower(appID + " " + appName)
	for _, k := range known {
		for _, m := range k.match {
			if strings.Contains(s, m) {
				return k.info
			}
		}
	}
	name := appName
	if name == "" {
		name = appID
	}
	return ServiceInfo{Key: appID, Name: name}
}

// keyFor turns a name you type ("Disney Plus", "disney+") into a service:
// a known one when it matches, else a short key made from the name.
func keyFor(name string) ServiceInfo {
	if info := ServiceOf("", name); info.Key != "" {
		for _, k := range known {
			if k.info.Key == info.Key {
				return info
			}
		}
	}
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return ServiceInfo{Key: b.String(), Name: strings.TrimSpace(name)}
}

func knownInfo(key string) (ServiceInfo, bool) {
	for _, k := range known {
		if k.info.Key == key {
			return k.info, true
		}
	}
	return ServiceInfo{}, false
}
