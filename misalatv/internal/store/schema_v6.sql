-- Version 6: history brought in from other apps, and your ratings.
-- imported is what Letterboxd, IMDb, TV Time or a CSV say you watched. It
-- stays here: it is never sent to Trakt or Simkl, and it does not count in
-- hours or insights (there is no session behind it). It tells For you what
-- you like and what you have seen already.
CREATE TABLE imported (
  user_id    INTEGER NOT NULL REFERENCES users(id),
  source     TEXT    NOT NULL, -- letterboxd | imdb | tvtime | csv
  kind       TEXT    NOT NULL CHECK (kind IN ('movie', 'show')),
  tmdb       INTEGER NOT NULL,
  season     INTEGER NOT NULL DEFAULT 0, -- 0, 0: the film, or the show as a whole
  episode    INTEGER NOT NULL DEFAULT 0,
  title      TEXT    NOT NULL DEFAULT '',
  year       INTEGER NOT NULL DEFAULT 0,
  watched_at INTEGER NOT NULL DEFAULT 0, -- ms; 0 = the app did not say when
  PRIMARY KEY (user_id, source, kind, tmdb, season, episode, watched_at)
);
-- ratings: 1–10 (half stars out of five), one per film or show. source ''
-- is a rating you gave in MiSalaTV; an import never overwrites it.
CREATE TABLE ratings (
  user_id  INTEGER NOT NULL REFERENCES users(id),
  kind     TEXT    NOT NULL CHECK (kind IN ('movie', 'show')),
  tmdb     INTEGER NOT NULL,
  rating   INTEGER NOT NULL CHECK (rating BETWEEN 1 AND 10),
  title    TEXT    NOT NULL DEFAULT '',
  year     INTEGER NOT NULL DEFAULT 0,
  source   TEXT    NOT NULL DEFAULT '',
  rated_at INTEGER NOT NULL, -- ms
  PRIMARY KEY (user_id, kind, tmdb)
);
