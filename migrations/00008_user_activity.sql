-- +goose Up
CREATE TABLE user_activity (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    active_on date NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX user_activity_user_id_active_on_key ON user_activity (user_id, active_on);
CREATE INDEX user_activity_active_on_idx ON user_activity (active_on);

CREATE TRIGGER user_activity_set_updated_at BEFORE UPDATE ON user_activity
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
