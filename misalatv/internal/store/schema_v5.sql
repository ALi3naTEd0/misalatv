-- Version 5: your list (titles to watch) and where they stream.
-- watchlist is the list kept in MiSalaTV; titles on your Trakt, Simkl or
-- Plex lists are read from there and not copied here.
CREATE TABLE watchlist (
  user_id  INTEGER NOT NULL REFERENCES users(id),
  kind     TEXT    NOT NULL CHECK (kind IN ('movie', 'show')),
  tmdb     INTEGER NOT NULL,
  title    TEXT    NOT NULL DEFAULT '',
  year     INTEGER NOT NULL DEFAULT 0,
  added_at INTEGER NOT NULL, -- ms
  PRIMARY KEY (user_id, kind, tmdb)
);
-- availability: since when a title on your list is on one of your services
-- in your country. service '' marks the first time it was looked at, so
-- what was there from the start is not news.
CREATE TABLE availability (
  user_id    INTEGER NOT NULL REFERENCES users(id),
  kind       TEXT    NOT NULL,
  tmdb       INTEGER NOT NULL,
  service    TEXT    NOT NULL,
  first_seen INTEGER NOT NULL, -- ms
  PRIMARY KEY (user_id, kind, tmdb, service)
);
