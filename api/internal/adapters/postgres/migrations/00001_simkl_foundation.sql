-- +goose Up
CREATE TABLE public.milo_schema (
    singleton BOOLEAN PRIMARY KEY DEFAULT TRUE CHECK (singleton),
    schema_name TEXT NOT NULL CHECK (schema_name = 'simkl'),
    schema_version INTEGER NOT NULL CHECK (schema_version = 1)
);

INSERT INTO public.milo_schema (singleton, schema_name, schema_version)
VALUES (TRUE, 'simkl', 1);

-- +goose Down
DROP TABLE public.milo_schema;
