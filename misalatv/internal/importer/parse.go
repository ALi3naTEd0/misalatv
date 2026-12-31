// Package importer reads the history other apps export (Letterboxd, IMDb,
// TV Time, or any CSV with titles) and matches it to TMDB, for MiSalaTV's
// own history: it is never sent on to Trakt or Simkl.
package importer

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Row is one viewing or rating as the other app wrote it.
type Row struct {
	Kind      string // movie | show | episode | "" (the app did not say)
	Title     string
	Year      int
	Season    int
	Episode   int
	WatchedAt time.Time // zero: not said
	Watched   bool      // a viewing (a ratings-only row is false)
	Rating    int       // 1–10, 0 = none
	IMDb      string    // tt…
	TMDB      int
	TVDB      string // the show's TVDB id
}

// Parsed is what a file holds.
type Parsed struct {
	Source string // letterboxd | imdb | tvtime | csv
	Rows   []Row
}

// ErrNotHistory is a file MiSalaTV cannot read as history.
var ErrNotHistory = errors.New("this file has no titles misala.tv can read")

// Parse reads an export: a ZIP (Letterboxd, TV Time) or a CSV.
func Parse(name string, data []byte) (Parsed, error) {
	if bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		return parseZip(data)
	}
	t, err := readTable(data)
	if err != nil {
		return Parsed{}, err
	}
	src := sourceOf(name, t)
	p := Parsed{Source: src}
	switch src {
	case "letterboxd":
		p.Rows = letterboxd(map[string]table{base(name): t})
	case "imdb":
		if t.col("yourrating") < 0 {
			return p, errors.New("this IMDb file is a list, not your ratings: misala.tv cannot tell if it is what you watched or what you want to watch. Export \"Your ratings\" instead")
		}
		p.Rows = generic(t, false)
	default:
		p.Rows = generic(t, false)
	}
	if len(p.Rows) == 0 {
		return p, ErrNotHistory
	}
	return p, nil
}

func base(name string) string { return strings.ToLower(path.Base(strings.ReplaceAll(name, "\\", "/"))) }

func parseZip(data []byte) (Parsed, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return Parsed{}, fmt.Errorf("the ZIP cannot be read: %w", err)
	}
	if len(zr.File) > 2000 {
		return Parsed{}, fmt.Errorf("the ZIP has %d files: not an export misala.tv reads", len(zr.File))
	}
	tables := map[string]table{}
	left := int64(300 << 20) // all the CSVs together, unpacked
	for _, f := range zr.File {
		n := base(f.Name)
		if !strings.HasSuffix(n, ".csv") || f.UncompressedSize64 > 200<<20 {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		b, err := io.ReadAll(io.LimitReader(rc, min(200<<20, left)+1))
		rc.Close()
		if err != nil {
			continue
		}
		if left -= int64(len(b)); left < 0 {
			return Parsed{}, fmt.Errorf("the ZIP unpacks to more than 300 MB: not an export misala.tv reads")
		}
		if t, err := readTable(b); err == nil {
			tables[n] = t
		}
	}
	p := Parsed{}
	switch {
	case tables["diary.csv"].ok() || tables["watched.csv"].ok() || tables["ratings.csv"].col("letterboxduri") >= 0:
		p.Source, p.Rows = "letterboxd", letterboxd(tables)
	default:
		for _, n := range []string{"tracking-prod-records-v2.csv", "tracking-prod-records.csv", "seen_episode.csv"} {
			if t := tables[n]; t.ok() {
				p.Source, p.Rows = "tvtime", generic(t, true)
				break
			}
		}
	}
	if len(p.Rows) == 0 {
		return p, ErrNotHistory
	}
	return p, nil
}

// table is a CSV with its header folded ("Your Rating" → "yourrating").
type table struct {
	head map[string]int
	rows [][]string
}

func (t table) ok() bool { return len(t.rows) > 0 }

func (t table) col(names ...string) int {
	for _, n := range names {
		if i, ok := t.head[n]; ok {
			return i
		}
	}
	return -1
}

func (t table) get(r []string, names ...string) string {
	if i := t.col(names...); i >= 0 && i < len(r) {
		return strings.TrimSpace(r[i])
	}
	return ""
}

func fold(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func readTable(data []byte) (table, error) {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	cr := csv.NewReader(bytes.NewReader(data))
	cr.FieldsPerRecord = -1
	cr.LazyQuotes = true
	all, err := cr.ReadAll()
	if err != nil || len(all) < 2 {
		return table{}, ErrNotHistory
	}
	t := table{head: map[string]int{}, rows: all[1:]}
	for i, h := range all[0] {
		if k := fold(h); k != "" {
			if _, dup := t.head[k]; !dup {
				t.head[k] = i
			}
		}
	}
	return t, nil
}

func sourceOf(name string, t table) string {
	switch {
	case t.col("letterboxduri") >= 0:
		return "letterboxd"
	case t.col("const") >= 0 && t.col("titletype") >= 0:
		return "imdb"
	case strings.Contains(base(name), "tracking-prod-records") || base(name) == "seen_episode.csv":
		return "tvtime"
	}
	return "csv"
}

// letterboxd joins diary.csv (dated viewings, rewatches), watched.csv
// (films marked watched, maybe never logged) and ratings.csv. Ratings are
// half stars out of five: ×2.
func letterboxd(ts map[string]table) []Row {
	var out []Row
	logged := map[string]bool{}
	for n, t := range ts {
		if n == "ratings.csv" || (t.col("rating") >= 0 && t.col("watcheddate") < 0 && n != "diary.csv") {
			for _, r := range t.rows {
				if v := stars(t.get(r, "rating")); v > 0 {
					out = append(out, Row{Kind: "movie", Title: t.get(r, "name"), Year: atoi(t.get(r, "year")), Rating: v, WatchedAt: date(t.get(r, "date"))})
				}
			}
		}
	}
	if t, ok := ts["diary.csv"]; ok {
		for _, r := range t.rows {
			key := t.get(r, "name") + "|" + t.get(r, "year")
			logged[key] = true
			at := date(t.get(r, "watcheddate"))
			if at.IsZero() {
				at = date(t.get(r, "date"))
			}
			out = append(out, Row{Kind: "movie", Title: t.get(r, "name"), Year: atoi(t.get(r, "year")), WatchedAt: at, Watched: true,
				Rating: stars(t.get(r, "rating"))})
		}
	}
	if t, ok := ts["watched.csv"]; ok {
		for _, r := range t.rows {
			if key := t.get(r, "name") + "|" + t.get(r, "year"); !logged[key] {
				logged[key] = true
				out = append(out, Row{Kind: "movie", Title: t.get(r, "name"), Year: atoi(t.get(r, "year")), WatchedAt: date(t.get(r, "date")), Watched: true})
			}
		}
	}
	// a single CSV that is neither: a list of films seen
	for n, t := range ts {
		if n != "diary.csv" && n != "watched.csv" && n != "ratings.csv" && t.col("rating") < 0 {
			for _, r := range t.rows {
				out = append(out, Row{Kind: "movie", Title: t.get(r, "name"), Year: atoi(t.get(r, "year")), WatchedAt: date(t.get(r, "watcheddate", "date")), Watched: true})
			}
		}
	}
	return dropEmpty(out)
}

// generic reads any table by the names its columns usually have. tvtime
// skips TV Time's rows that are not a viewing (follows, reactions).
func generic(t table, tvtime bool) []Row {
	ratingCol := t.col("yourrating", "rating", "myrating", "score", "userrating")
	five := false // ratings out of five stars: ×2
	if ratingCol >= 0 {
		max := 0.0
		for _, r := range t.rows {
			if ratingCol < len(r) {
				if v, err := strconv.ParseFloat(strings.TrimSpace(r[ratingCol]), 64); err == nil && v > max {
					max = v
				}
			}
		}
		five = max > 0 && max <= 5
	}
	var out []Row
	for _, r := range t.rows {
		if tvtime {
			if k := strings.ToLower(t.get(r, "key")); k != "" && !strings.HasPrefix(k, "watch") && !strings.HasPrefix(k, "rewatch") {
				continue
			}
		}
		row := Row{
			Title:   t.get(r, "title", "name", "movietitle", "moviename", "tvshowname", "seriesname", "showname", "series", "show", "movie", "originaltitle"),
			Year:    yearOf(t.get(r, "year", "releaseyear", "releasedate", "firstairdate")),
			Season:  atoi(t.get(r, "season", "seasonnumber", "sno", "episodeseasonnumber")),
			Episode: atoi(t.get(r, "episode", "episodenumber", "epno")),
			IMDb:    imdbID(t.get(r, "imdb", "imdbid", "const", "imdbtconst", "tconst")),
			TMDB:    atoi(t.get(r, "tmdb", "tmdbid")),
			TVDB:    t.get(r, "tvdb", "tvdbid", "sid", "seriesid", "tvshowid", "showid"),
			WatchedAt: date(t.get(r, "watchedat", "watcheddate", "datewatched", "watched", "lastwatchedat",
				"createdat", "date", "daterated", "updatedat")),
			Watched: true,
		}
		if ratingCol >= 0 && ratingCol < len(r) {
			if v, err := strconv.ParseFloat(strings.TrimSpace(r[ratingCol]), 64); err == nil && v > 0 {
				if five {
					v *= 2
				}
				row.Rating = clamp(int(v + 0.5))
			}
		}
		row.Kind = kindOf(t.get(r, "type", "kind", "mediatype", "titletype", "entitytype", "category"), row)
		if tvtime && row.Kind == "" && (row.Season > 0 || row.TVDB != "") {
			row.Kind = "episode"
		}
		out = append(out, row)
	}
	return dropEmpty(out)
}

func kindOf(v string, r Row) string {
	v = fold(v)
	switch {
	case strings.Contains(v, "episode"):
		return "episode"
	case strings.Contains(v, "movie") || strings.Contains(v, "film") || v == "video":
		return "movie"
	case strings.Contains(v, "series") || strings.Contains(v, "show") || v == "tv" || strings.Contains(v, "mini"):
		if r.Season > 0 && r.Episode > 0 {
			return "episode"
		}
		return "show"
	}
	if r.Season > 0 && r.Episode > 0 {
		return "episode"
	}
	return ""
}

func dropEmpty(rs []Row) []Row {
	out := rs[:0]
	for _, r := range rs {
		if r.Title != "" || r.IMDb != "" || r.TMDB > 0 || r.TVDB != "" {
			out = append(out, r)
		}
	}
	return out
}

func stars(s string) int {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v <= 0 {
		return 0
	}
	return clamp(int(v*2 + 0.5))
}

func clamp(v int) int {
	if v < 1 {
		return 1
	}
	if v > 10 {
		return 10
	}
	return v
}

func atoi(s string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(s))
	return n
}

func yearOf(s string) int {
	if len(s) >= 4 {
		if y := atoi(s[:4]); y > 1870 && y < 2200 {
			return y
		}
	}
	return 0
}

func imdbID(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.Index(s, "tt"); i >= 0 {
		j := i + 2
		for j < len(s) && s[j] >= '0' && s[j] <= '9' {
			j++
		}
		if j-i > 3 {
			return s[i:j]
		}
	}
	return ""
}

var layouts = []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02T15:04:05", "2006-01-02 15:04", "2006-01-02", "01/02/2006", "2006/01/02", "Jan 2, 2006", "2 Jan 2006"}

func date(s string) time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}
	}
	for _, l := range layouts {
		if t, err := time.Parse(l, s); err == nil {
			return t
		}
	}
	if n, err := strconv.ParseInt(s, 10, 64); err == nil && n > 1e9 {
		if n > 1e12 {
			return time.UnixMilli(n)
		}
		return time.Unix(n, 0)
	}
	return time.Time{}
}
