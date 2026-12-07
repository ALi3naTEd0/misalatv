-- Version 7: the director and actors a page names with a film (a browser
-- extension report), one per line: a translated title TMDB does not know
-- is found by them and its year.
ALTER TABLE sessions ADD COLUMN hint_people TEXT NOT NULL DEFAULT '';
