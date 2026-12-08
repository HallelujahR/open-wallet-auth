CREATE UNIQUE INDEX IF NOT EXISTS idx_users_email_normalized ON users (lower(btrim(email)));
