-- one-time WebAuthn challenges, for creating or using a passkey (5 minutes)
CREATE TABLE challenges (
  id         TEXT PRIMARY KEY,
  challenge  TEXT NOT NULL,             -- base64url
  kind       TEXT NOT NULL,             -- register | login
  user_id    TEXT,                      -- adding a passkey to a signed-in account
  email      TEXT,                      -- creating an account
  expires_at INTEGER NOT NULL
);

-- the email is confirmed once a sign-in link sent there is opened
ALTER TABLE users ADD COLUMN email_verified INTEGER NOT NULL DEFAULT 0;
