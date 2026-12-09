-- The episode's name on TheTVDB too, for episodes TMDB does not list yet.
-- NULL: not asked since names were kept (asked again once); '': none.
ALTER TABLE tvdb_runtimes ADD COLUMN name TEXT;
