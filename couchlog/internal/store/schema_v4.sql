-- Version 4: the audio format of a session (the codec the device sends to
-- the TV, and from Plex the channels and bitrate of the file).
ALTER TABLE sessions ADD COLUMN audio_codec TEXT NOT NULL DEFAULT '';
ALTER TABLE sessions ADD COLUMN audio_channels INTEGER NOT NULL DEFAULT 0;
ALTER TABLE sessions ADD COLUMN audio_kbps INTEGER NOT NULL DEFAULT 0;
