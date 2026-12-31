-- Copies of a history its owner chose to keep here (src/copies.ts), sealed on
-- their computer with a code this site never gets. What is known of each: whose
-- it is, which computer made it, when and how big.
-- No reference to connectors: a copy outlives the computer it came from.
CREATE TABLE copies (
  id           TEXT PRIMARY KEY,
  user_id      TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  connector_id TEXT NOT NULL,
  name         TEXT NOT NULL,             -- the computer's, as it was called then
  size         INTEGER NOT NULL,          -- bytes, sealed
  created_at   INTEGER NOT NULL
);
CREATE INDEX copies_user ON copies(user_id);

-- its bytes as base64, in pieces (a row holds 2 MB at most)
CREATE TABLE copy_parts (
  copy_id TEXT NOT NULL REFERENCES copies(id) ON DELETE CASCADE,
  n       INTEGER NOT NULL,
  data    TEXT NOT NULL,
  PRIMARY KEY (copy_id, n)
);
