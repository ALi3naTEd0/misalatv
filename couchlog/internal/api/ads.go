package api

import (
	"net/http"
	"strconv"

	"github.com/ALi3naTEd0/couchlog/internal/blocker"
)

// AdsStatus is what the Ads screen reads: the sinkhole's counters and
// switches, plus the address to type into a TV.
type AdsStatus struct {
	blocker.Status
	LAN   string  `json:"lan"`
	Boxes []AdBox `json:"boxes"`
}

// AdBox is an Android TV box where SmartTube can go, the only way to remove
// YouTube's pre-rolls.
type AdBox struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	State string `json:"state,omitempty"`
	Model string `json:"model,omitempty"`
}

func (a *API) adsStatus(w http.ResponseWriter, r *http.Request) {
	if a.Ads == nil {
		http.Error(w, "the ad blocker is not available", http.StatusServiceUnavailable)
		return
	}
	writeJSON(w, AdsStatus{Status: a.Ads.Status(), LAN: blocker.LANAddress(), Boxes: a.boxes()})
}

func (a *API) boxes() []AdBox {
	if a.AdsBoxes == nil {
		return []AdBox{}
	}
	return a.AdsBoxes()
}

// setAds turns blocking on or off and chooses the services. The listener
// itself only starts when the config is enabled; the answer carries any bind
// error (usually port 53 without permission) so the screen can show it.
func (a *API) setAds(w http.ResponseWriter, r *http.Request) {
	if a.Ads == nil {
		http.Error(w, "the ad blocker is not available", http.StatusServiceUnavailable)
		return
	}
	var req struct {
		Enabled  *bool     `json:"enabled"`
		Services *[]string `json:"services"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	cfg := a.Ads.Config()
	if req.Enabled != nil {
		cfg.Enabled = *req.Enabled
	}
	if req.Services != nil {
		seen := map[string]bool{}
		list := []string{}
		for _, k := range *req.Services {
			if _, ok := blocker.ServiceByKey(k); !ok {
				badRequest(w, "unknown service "+k)
				return
			}
			if !seen[k] {
				seen[k] = true
				list = append(list, k)
			}
		}
		cfg.Services = list
	}
	if a.AdsSave != nil {
		if err := a.AdsSave(cfg); err != nil {
			a.fail(w, err)
			return
		}
	}
	err := a.Ads.Set(cfg)
	view := AdsStatus{Status: a.Ads.Status(), LAN: blocker.LANAddress(), Boxes: a.boxes()}
	if err != nil && view.Error == "" {
		view.Error = err.Error()
	}
	writeJSON(w, view)
}

// smartTubeStatus asks a box what it has; the browser asks on demand, so an
// off box does not slow the Ads screen.
func (a *API) smartTubeStatus(w http.ResponseWriter, r *http.Request) {
	id, ok := deviceID(w, r)
	if !ok {
		return
	}
	if a.SmartTube == nil {
		http.Error(w, "SmartTube is not available", http.StatusServiceUnavailable)
		return
	}
	st, err := a.SmartTube(r.Context(), id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	writeJSON(w, st)
}

// installSmartTube downloads and installs the official APK. It takes minutes
// over ADB, so the browser shows a spinner while it waits.
func (a *API) installSmartTube(w http.ResponseWriter, r *http.Request) {
	id, ok := deviceID(w, r)
	if !ok {
		return
	}
	if a.SmartTubeInstall == nil {
		http.Error(w, "SmartTube is not available", http.StatusServiceUnavailable)
		return
	}
	st, err := a.SmartTubeInstall(r.Context(), id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	writeJSON(w, st)
}

func deviceID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		badRequest(w, "unknown device")
		return 0, false
	}
	return id, true
}
