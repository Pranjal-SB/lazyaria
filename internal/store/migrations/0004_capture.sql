ALTER TABLE jobs ADD COLUMN capture_token TEXT;
ALTER TABLE jobs ADD COLUMN capture_from TEXT;
CREATE UNIQUE INDEX jobs_capture_token ON jobs(capture_token) WHERE capture_token IS NOT NULL;
