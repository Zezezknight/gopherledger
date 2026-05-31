-- +goose Up
CREATE TABLE IF NOT EXISTS User_identities (
    id SERIAL PRIMARY KEY,
    user_id INTEGER NOT NULL,
    provider VARCHAR(50) NOT NULL,
    provider_user_id VARCHAR(255) NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    FOREIGN KEY (user_id) REFERENCES Users(id) ON DELETE CASCADE,
    CONSTRAINT unique_provider_user UNIQUE (provider, provider_user_id)
    );

ALTER TABLE Users ALTER COLUMN login DROP NOT NULL;
ALTER TABLE Users ALTER COLUMN password DROP NOT NULL;


-- +goose Down
ALTER TABLE Users ALTER COLUMN login SET NOT NULL;
ALTER TABLE Users ALTER COLUMN password SET NOT NULL;

DROP TABLE IF EXISTS User_identities;