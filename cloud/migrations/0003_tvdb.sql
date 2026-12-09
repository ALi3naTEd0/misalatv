-- Episode lengths from TheTVDB (src/tvdb.ts), kept so each one is asked
-- there once for every MiSalaTV. runtime NULL: TheTVDB had none when
-- checked (asked again after a while).
CREATE TABLE tvdb_runtimes (
  series     INTEGER NOT NULL,
  season     INTEGER NOT NULL,
  episode    INTEGER NOT NULL,
  runtime    INTEGER,
  checked_at INTEGER NOT NULL,
  PRIMARY KEY (series, season, episode)
);
