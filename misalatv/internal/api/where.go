package api

import (
	"context"
	"net/http"
	"sort"

	"github.com/ALi3naTEd0/misalatv/internal/identify"
)

// WhereRow is one service and the countries it offers a title in, by how:
// in the subscription, free (with or without ads), or to rent or buy.
type WhereRow struct {
	Provider int      `json:"provider"`
	Name     string   `json:"name"`
	Logo     string   `json:"logo,omitempty"`
	Yours    bool     `json:"yours,omitempty"` // a service you pay for or someone shares
	Stream   []string `json:"stream,omitempty"`
	Free     []string `json:"free,omitempty"`
	Buy      []string `json:"buy,omitempty"` // rent or buy
}

// noVPN are countries some service has a catalog for and VPNs do not reach:
// those missing from the widest one's list (api.nordvpn.com, 150 countries,
// January 2027). They never count as yours "with a VPN".
var noVPN = map[string]bool{
	"BY": true, "CI": true, "CM": true, "CU": true, "GF": true, "GG": true, "GI": true, "GQ": true,
	"ML": true, "NE": true, "NI": true, "OM": true, "PF": true, "PS": true, "RU": true, "SA": true,
	"SM": true, "TC": true, "UG": true, "VA": true, "XK": true, "ZW": true,
}

// WhereTo is where a title is, every country at once: with a VPN, a
// service's catalog anywhere is yours to watch.
type WhereTo struct {
	Region string            `json:"region,omitempty"` // your country
	VPN    bool              `json:"vpn,omitempty"`    // you use one (Settings)
	NoVPN  []string          `json:"no_vpn,omitempty"` // countries below that VPNs do not reach
	Rows   []WhereRow        `json:"rows"`
	Links  map[string]string `json:"links,omitempty"` // TMDB's page per country
}

func (a *API) where(w http.ResponseWriter, r *http.Request) {
	if !a.needIdent(w) {
		return
	}
	k, ok := listKind(r.PathValue("kind"))
	id, ok2 := pathInt(r, "tmdb")
	if !ok || !ok2 || id <= 0 {
		badRequest(w, "kind is movie or show, tmdb a number")
		return
	}
	ac, ok := a.Ident.Catalog.(identify.AvailabilityCatalog)
	if !ok {
		writeJSON(w, WhereTo{Rows: []WhereRow{}})
		return
	}
	got, err := ac.Availability(r.Context(), k, id)
	if err != nil {
		a.fail(w, err)
		return
	}
	out := whereTo(got, a.Ident.Region, a.yourProviders(r.Context()))
	out.VPN = a.usesVPN(r.Context())
	writeJSON(w, out)
}

// yourProviders are the TMDB provider ids of the services you have.
func (a *API) yourProviders(ctx context.Context) map[int]bool {
	mine := map[int]bool{}
	if have, err := a.yourServices(ctx); err == nil {
		for _, h := range have {
			for _, p := range h.ids {
				mine[p] = true
			}
		}
	}
	return mine
}

func whereTo(got map[string]identify.Where, region string, mine map[int]bool) WhereTo {
	out := WhereTo{Region: region, Rows: []WhereRow{}, Links: map[string]string{}}
	rows := map[string]*WhereRow{} // by name: TMDB lists Prime Video under two ids
	type seen struct {
		p   string
		how string
		c   string
	}
	dup := map[seen]bool{}
	for country, wh := range got {
		if wh.Link != "" {
			out.Links[country] = wh.Link
		}
		if noVPN[country] && country != region && len(wh.Offers) > 0 {
			out.NoVPN = append(out.NoVPN, country)
		}
		for _, o := range wh.Offers {
			row := rows[o.Name]
			if row == nil {
				row = &WhereRow{Provider: o.Provider, Name: o.Name, Logo: o.Logo}
				rows[o.Name] = row
			}
			row.Yours = row.Yours || mine[o.Provider] || hasAny(mine, identify.ProvidersOf(identify.ServiceOfProvider(o.Name)))
			how := o.How
			switch how {
			case "ads":
				how = "free"
			case "rent":
				how = "buy"
			}
			if dup[seen{o.Name, how, country}] {
				continue
			}
			dup[seen{o.Name, how, country}] = true
			switch how {
			case "stream":
				row.Stream = append(row.Stream, country)
			case "free":
				row.Free = append(row.Free, country)
			case "buy":
				row.Buy = append(row.Buy, country)
			}
		}
	}
	sort.Strings(out.NoVPN)
	for _, row := range rows {
		sort.Strings(row.Stream)
		sort.Strings(row.Free)
		sort.Strings(row.Buy)
		out.Rows = append(out.Rows, *row)
	}
	// yours first, then what streams in the most countries, then the rest
	sort.Slice(out.Rows, func(i, j int) bool {
		a, b := out.Rows[i], out.Rows[j]
		if a.Yours != b.Yours {
			return a.Yours
		}
		as, bs := len(a.Stream)+len(a.Free), len(b.Stream)+len(b.Free)
		if as != bs {
			return as > bs
		}
		if len(a.Buy) != len(b.Buy) {
			return len(a.Buy) > len(b.Buy)
		}
		return a.Name < b.Name
	})
	return out
}

func hasAny(set map[int]bool, ids []int) bool {
	for _, id := range ids {
		if set[id] {
			return true
		}
	}
	return false
}
