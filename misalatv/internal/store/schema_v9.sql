-- Version 9: the name you give a device ("Work", "Laptop"), shown instead of
-- the one it was linked as; '' = none. name stays what identifies it.
ALTER TABLE devices ADD COLUMN label TEXT NOT NULL DEFAULT '';
