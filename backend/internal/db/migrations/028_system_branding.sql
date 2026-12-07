-- Per-installation public branding source (AF-04, issue #174).
CREATE TABLE IF NOT EXISTS system_branding (
    id INTEGER PRIMARY KEY,
    name TEXT NOT NULL,
    app_name TEXT NOT NULL,
    theme_color TEXT NOT NULL DEFAULT '',
    logo_url TEXT NOT NULL DEFAULT '',
    active INTEGER NOT NULL DEFAULT 1
);

INSERT INTO system_branding (name, app_name, active)
SELECT 'default', 'AbsenKilat', 1
WHERE NOT EXISTS (
    SELECT 1 FROM system_branding WHERE name = 'default'
);
