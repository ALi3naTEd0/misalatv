-- Version 10: the queue: what you decided to watch next, in your order,
-- with where you found it. service is TMDB's name for it ('' = MiSalaTV
-- picks), country where it has the title, how stream | free | buy | plex.
CREATE TABLE queue (
  user_id  INTEGER NOT NULL REFERENCES users(id),
  kind     TEXT    NOT NULL CHECK (kind IN ('movie', 'show')),
  tmdb     INTEGER NOT NULL,
  title    TEXT    NOT NULL DEFAULT '',
  year     INTEGER NOT NULL DEFAULT 0,
  service  TEXT    NOT NULL DEFAULT '',
  country  TEXT    NOT NULL DEFAULT '',
  how      TEXT    NOT NULL DEFAULT '',
  pos      INTEGER NOT NULL,
  added_at INTEGER NOT NULL,
  PRIMARY KEY (user_id, kind, tmdb)
);
