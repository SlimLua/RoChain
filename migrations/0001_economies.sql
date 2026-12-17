CREATE TABLE economies (
    economy_id text PRIMARY KEY CHECK (length(economy_id) BETWEEN 1 AND 64),
    display_name text NOT NULL CHECK (length(display_name) BETWEEN 1 AND 100)
);
