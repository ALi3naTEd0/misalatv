-- Sign-in emails sent each day (UTC), to stop before the mail service's
-- daily quota (src/auth.ts). A count only: no addresses.
CREATE TABLE mail_days (
  day TEXT PRIMARY KEY,
  n   INTEGER NOT NULL
);
