-- Version 8: the titles Trakt and Simkl have, as their own answers say
-- (a live scrobble they took, a check, a send). A title links to a service
-- only when it is here. url is its page there, '' when not known yet.
CREATE TABLE matches (
  sink    TEXT    NOT NULL,             -- trakt | simkl
  kind    TEXT    NOT NULL CHECK (kind IN ('movie', 'episode')),
  ref     TEXT    NOT NULL,             -- TMDB id (of the show, for episodes), or the IMDb one
  season  INTEGER NOT NULL DEFAULT 0,
  episode INTEGER NOT NULL DEFAULT 0,
  url     TEXT    NOT NULL DEFAULT '',
  PRIMARY KEY (sink, kind, ref, season, episode)
);
INSERT OR IGNORE INTO matches(sink, kind, ref, season, episode)
  SELECT d.sink, i.kind, COALESCE(CAST(NULLIF(i.tmdb, 0) AS TEXT), i.imdb), COALESCE(i.season, 0), COALESCE(i.episode, 0)
  FROM deliveries d JOIN items i ON i.id = d.item_id
  WHERE d.status IN ('ready', 'added', 'skipped', 'removed') AND (COALESCE(i.tmdb, 0) <> 0 OR i.imdb <> '');
