-- Each phone's FCM token belongs to the first MiSalaTV that sends to it:
-- another connector holding a copy of the token cannot send that phone
-- notices. Only a hash of the token is kept. A binding unused for 60 days,
-- or of a connector removed, is free again (a phone linked to another
-- MiSalaTV).
CREATE TABLE push_tokens (
  hash         TEXT PRIMARY KEY,
  connector_id TEXT NOT NULL REFERENCES connectors(id) ON DELETE CASCADE,
  used_at      INTEGER NOT NULL
);
CREATE INDEX push_tokens_connector ON push_tokens(connector_id);
