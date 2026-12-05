-- Accounts and the connectors linked to them. Nothing about what anyone
-- watches: that stays in each home.
CREATE TABLE users (
  id         TEXT PRIMARY KEY,
  email      TEXT NOT NULL UNIQUE,
  created_at INTEGER NOT NULL
);

-- passkeys (WebAuthn credentials), several per user
CREATE TABLE passkeys (
  id         TEXT PRIMARY KEY,          -- credential id, base64url
  user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  public_key TEXT NOT NULL,             -- COSE key, base64url
  counter    INTEGER NOT NULL DEFAULT 0,
  name       TEXT NOT NULL DEFAULT '',  -- "iPhone", "Titan"
  created_at INTEGER NOT NULL,
  used_at    INTEGER
);

-- signed-in browsers; only the hash of the cookie is kept
CREATE TABLE sessions (
  hash       TEXT PRIMARY KEY,
  user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  created_at INTEGER NOT NULL,
  expires_at INTEGER NOT NULL
);

-- one-time sign-in links by email; only the hash of the token is kept
CREATE TABLE email_links (
  hash       TEXT PRIMARY KEY,
  email      TEXT NOT NULL,
  expires_at INTEGER NOT NULL
);

-- a home's MiSalaTV, linked to one account
CREATE TABLE connectors (
  id         TEXT PRIMARY KEY,
  user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  name       TEXT NOT NULL,              -- "Titan"
  public_key TEXT NOT NULL,              -- Ed25519, base64url: signs its relay connection
  version    TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL,
  seen_at    INTEGER
);
CREATE INDEX connectors_user ON connectors(user_id);

-- a connector asking to be linked: it shows the code, you type it signed in
CREATE TABLE link_codes (
  code       TEXT PRIMARY KEY,           -- 6 characters, shown by the connector
  poll       TEXT NOT NULL UNIQUE,       -- secret the connector polls with
  name       TEXT NOT NULL,
  public_key TEXT NOT NULL,
  version    TEXT NOT NULL DEFAULT '',
  connector  TEXT,                       -- set once someone links it
  expires_at INTEGER NOT NULL
);
