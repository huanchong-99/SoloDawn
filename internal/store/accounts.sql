CREATE TABLE account (
  id          TEXT PRIMARY KEY,
  name        TEXT    NOT NULL,
  avatar      BLOB,
  avatar_type TEXT,
  created     INTEGER NOT NULL,
  seen        INTEGER NOT NULL
) STRICT;

CREATE TABLE identity (
  provider TEXT NOT NULL,
  subject  TEXT NOT NULL,
  account  TEXT NOT NULL,
  handle   TEXT NOT NULL COLLATE NOCASE,
  PRIMARY KEY (provider, subject)
) STRICT;
CREATE UNIQUE INDEX identity_by_account ON identity (account, provider);
CREATE INDEX        identity_by_handle  ON identity (provider, handle);

CREATE TABLE session (
  hash    BLOB PRIMARY KEY,
  account TEXT    NOT NULL,
  device  TEXT,
  expires INTEGER NOT NULL
) STRICT;

CREATE TABLE binding (
  account TEXT PRIMARY KEY,
  user    TEXT NOT NULL UNIQUE,
  claim   TEXT NOT NULL
) STRICT;

CREATE TABLE copy (
  user TEXT    NOT NULL,
  ver  INTEGER NOT NULL,
  env  TEXT    NOT NULL,
  PRIMARY KEY (user, ver)
) STRICT;

CREATE TABLE copy_device (
  device TEXT NOT NULL,
  user   TEXT NOT NULL,
  PRIMARY KEY (device, user)
) STRICT;

CREATE TABLE device_seen (
  device TEXT PRIMARY KEY,
  seen   INTEGER NOT NULL
) STRICT;
