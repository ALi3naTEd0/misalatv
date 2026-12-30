package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/identify"
	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/release"
)

// replayFiles identifies video files by their names and compares with what
// they are: a tab-separated list of movie|tv, TMDB id, season, episode,
// length in ms, path and title, as a media library knows them.
func replayFiles(ctx context.Context, id *identify.Identifier, list string, stdout io.Writer) error {
	f, err := os.Open(list)
	if err != nil {
		return err
	}
	defer f.Close()
	var rows [][]string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if r := strings.Split(sc.Text(), "\t"); len(r) == 7 {
			rows = append(rows, r)
		}
	}
	if err := sc.Err(); err != nil {
		return err
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	count := map[string]int{}
	next := make(chan []string)
	for range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for r := range next {
				num := func(i int) int { n, _ := strconv.Atoi(r[i]); return n }
				n := release.Parse(r[5])
				it, err := id.File(ctx, 0, "", n, time.Duration(num(4))*time.Millisecond)
				verdict, got := "none", ""
				switch {
				case err != nil:
					verdict, got = "error", err.Error()
				case it != nil:
					got = fmt.Sprintf("%s %d S%dE%d", it.Title, it.TMDB, it.Season, it.Episode)
					verdict = "WRONG"
					if it.TMDB == num(1) && (it.Kind == model.KindMovie) == (r[0] == "movie") && it.Season == num(2) && it.Episode == num(3) {
						verdict = "ok"
					}
				}
				mu.Lock()
				count[r[0]+" "+verdict]++
				if verdict != "ok" {
					fmt.Fprintf(stdout, "%-5s %s\n      read %q %v, is %s %s S%sE%s, got %s\n", verdict, r[5], n.Hint(), n.Tries, r[6], r[1], r[2], r[3], got)
				}
				mu.Unlock()
			}
		}()
	}
	for _, r := range rows {
		next <- r
	}
	close(next)
	wg.Wait()
	fmt.Fprintln(stdout, count)
	return nil
}
