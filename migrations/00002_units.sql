-- +goose Up
-- An organisation defines its own business units and, for each, the ordered phases its projects move through.
CREATE TABLE units (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    name text NOT NULL,
    name_ar text,
    archived_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT units_name_check CHECK (char_length(btrim(name)) BETWEEN 1 AND 120),
    CONSTRAINT units_name_ar_check CHECK (char_length(btrim(name_ar)) BETWEEN 1 AND 120)
);

CREATE UNIQUE INDEX units_name_key ON units (lower(name)) WHERE archived_at IS NULL;

CREATE TRIGGER units_set_updated_at BEFORE UPDATE ON units
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE unit_phases (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    unit_id uuid NOT NULL REFERENCES units (id) ON DELETE RESTRICT,
    position bigint NOT NULL,
    name text NOT NULL,
    name_ar text,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT unit_phases_position_check CHECK (position >= 1),
    CONSTRAINT unit_phases_name_check CHECK (char_length(btrim(name)) BETWEEN 1 AND 120),
    CONSTRAINT unit_phases_name_ar_check CHECK (char_length(btrim(name_ar)) BETWEEN 1 AND 120),
    -- Lets a project's foreign key tie its phase to its unit.
    CONSTRAINT unit_phases_id_unit_id_key UNIQUE (id, unit_id),
    -- Deferred so a reorder can renumber rows within one transaction.
    CONSTRAINT unit_phases_unit_id_position_key UNIQUE (unit_id, position) DEFERRABLE INITIALLY DEFERRED
);

CREATE UNIQUE INDEX unit_phases_unit_id_name_key ON unit_phases (unit_id, lower(name));

CREATE TRIGGER unit_phases_set_updated_at BEFORE UPDATE ON unit_phases
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
