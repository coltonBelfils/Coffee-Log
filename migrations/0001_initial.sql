-- Coffee Log initial schema (v1)
-- Enforces the 3-layer domain model (ADR-0002):
--   Layer 1: Canonical facts (shared catalog, edit history via entity_revisions)
--   Layer 2: Subjective per-user reviews, visits, and lists
--   Layer 3: Strictly private personal reference notes (user_notes; no visibility column)
--
-- Rating scales (ADR-0003):
--   - Binary:  INTEGER NULL CHECK (col IN (0, 1))     -> 0 = Bad/No, NULL = Not yet rated, 1 = Good/Yes
--   - 3-level: INTEGER NULL CHECK (col IN (1, 2, 3))  -> 1 = Bad/Low/Scarce/Quiet, 2 = Medium/Fine/Moderate, 3 = Good/High/Easy/Loud, NULL = Not yet rated
-- No 1-5 or decimal rating scales anywhere in this schema.

-- ============================================================================
-- Auth & Multi-User Foundation
-- ============================================================================

CREATE TABLE users (
    id            TEXT PRIMARY KEY,
    email         TEXT NOT NULL UNIQUE COLLATE NOCASE,
    display_name  TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    role          TEXT NOT NULL CHECK (role IN ('admin', 'member')),
    created_at    TEXT NOT NULL,
    updated_at    TEXT NOT NULL
) STRICT;

CREATE TABLE sessions (
    id           TEXT PRIMARY KEY,
    user_id      TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash   TEXT NOT NULL UNIQUE,
    expires_at   TEXT NOT NULL,
    created_at   TEXT NOT NULL,
    last_seen_at TEXT NOT NULL,
    user_agent   TEXT NOT NULL DEFAULT ''
) STRICT;

CREATE INDEX idx_sessions_user_id ON sessions(user_id);
CREATE INDEX idx_sessions_expires_at ON sessions(expires_at);

CREATE TABLE refresh_tokens (
    id             TEXT PRIMARY KEY,
    user_id        TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    family_id      TEXT NOT NULL,
    token_hash     TEXT NOT NULL UNIQUE,
    expires_at     TEXT NOT NULL,
    revoked_at     TEXT,
    replaced_by_id TEXT,
    created_at     TEXT NOT NULL,
    device_name    TEXT NOT NULL DEFAULT ''
) STRICT;

CREATE INDEX idx_refresh_tokens_user_id ON refresh_tokens(user_id);
CREATE INDEX idx_refresh_tokens_family_id ON refresh_tokens(family_id);

CREATE TABLE invites (
    id         TEXT PRIMARY KEY,
    code_hash  TEXT NOT NULL UNIQUE,
    label      TEXT,
    created_by TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    max_uses   INTEGER NOT NULL DEFAULT 1 CHECK (max_uses >= 1),
    used_count INTEGER NOT NULL DEFAULT 0 CHECK (used_count >= 0),
    expires_at TEXT NOT NULL,
    revoked_at TEXT,
    created_at TEXT NOT NULL
) STRICT;

CREATE INDEX idx_invites_created_by ON invites(created_by);

-- ============================================================================
-- Layer 1: Canonical Facts (Shared Catalog)
-- ============================================================================

CREATE TABLE roasters (
    id           TEXT PRIMARY KEY,
    slug         TEXT NOT NULL UNIQUE,
    name         TEXT NOT NULL,
    city         TEXT,
    region       TEXT,
    country_code TEXT,
    website_url  TEXT,
    description  TEXT NOT NULL DEFAULT '',
    version      INTEGER NOT NULL DEFAULT 1 CHECK (version >= 1),
    created_by   TEXT REFERENCES users(id) ON DELETE SET NULL,
    updated_by   TEXT REFERENCES users(id) ON DELETE SET NULL,
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL
) STRICT;

CREATE INDEX idx_roasters_name ON roasters(name);

CREATE TABLE shops (
    id                    TEXT PRIMARY KEY,
    slug                  TEXT NOT NULL UNIQUE,
    name                  TEXT NOT NULL,
    brand_group           TEXT,
    roaster_id            TEXT REFERENCES roasters(id) ON DELETE SET NULL,
    status                TEXT NOT NULL DEFAULT 'open'
                              CHECK (status IN ('open', 'temporarily_closed', 'permanently_closed', 'opening_soon')),
    -- Structural design of the space (replaces subjective vibe tags; ADR-0002).
    stay_format           TEXT
                              CHECK (stay_format IN ('grab_and_go', 'quick_stop', 'extended_stay')),
    address_line1         TEXT,
    address_line2         TEXT,
    neighborhood          TEXT,
    city                  TEXT,
    region                TEXT,
    postal_code           TEXT,
    country_code          TEXT,
    lat                   REAL,
    lng                   REAL,
    timezone              TEXT NOT NULL DEFAULT 'UTC',
    website_url           TEXT,
    instagram_handle      TEXT,
    maps_url              TEXT,
    phone                 TEXT,
    special_hours_note    TEXT,
    -- Strictly observable shop facts (noise, crowdedness, wifi reliability belong in Layer 2).
    has_indoor_seating    INTEGER CHECK (has_indoor_seating IN (0, 1)),
    has_outdoor_seating   INTEGER CHECK (has_outdoor_seating IN (0, 1)),
    seating_types_json    TEXT NOT NULL DEFAULT '[]',
    outlet_access         TEXT CHECK (outlet_access IN ('none', 'limited', 'plentiful', 'unknown')),
    has_wifi              INTEGER CHECK (has_wifi IN (0, 1)),
    laptop_policy         TEXT CHECK (laptop_policy IN ('welcomed', 'zones_only', 'weekdays_only', 'discouraged', 'unknown')),
    has_restroom          INTEGER CHECK (has_restroom IN (0, 1)),
    wheelchair_accessible INTEGER CHECK (wheelchair_accessible IN (0, 1)),
    dog_friendly          INTEGER CHECK (dog_friendly IN (0, 1)),
    drive_thru            INTEGER CHECK (drive_thru IN (0, 1)),
    walk_up_window        INTEGER CHECK (walk_up_window IN (0, 1)),
    parking_info          TEXT,
    transit_info          TEXT,
    payment_methods_json  TEXT NOT NULL DEFAULT '[]',
    price_tier            INTEGER CHECK (price_tier BETWEEN 1 AND 4),
    offerings_json        TEXT NOT NULL DEFAULT '{}',
    equipment_json        TEXT NOT NULL DEFAULT '{}',
    version               INTEGER NOT NULL DEFAULT 1 CHECK (version >= 1),
    created_by            TEXT REFERENCES users(id) ON DELETE SET NULL,
    updated_by            TEXT REFERENCES users(id) ON DELETE SET NULL,
    created_at            TEXT NOT NULL,
    updated_at            TEXT NOT NULL
) STRICT;

CREATE INDEX idx_shops_city ON shops(city);
CREATE INDEX idx_shops_status ON shops(status);
CREATE INDEX idx_shops_stay_format ON shops(stay_format);
CREATE INDEX idx_shops_coords ON shops(lat, lng);
CREATE INDEX idx_shops_roaster_id ON shops(roaster_id);

CREATE TABLE shop_hours (
    id           TEXT PRIMARY KEY,
    shop_id      TEXT NOT NULL REFERENCES shops(id) ON DELETE CASCADE,
    day_of_week  INTEGER NOT NULL CHECK (day_of_week BETWEEN 0 AND 6),
    open_minute  INTEGER NOT NULL CHECK (open_minute BETWEEN 0 AND 1439),
    close_minute INTEGER NOT NULL CHECK (close_minute BETWEEN 1 AND 2880),
    CHECK (close_minute > open_minute)
) STRICT;

CREATE INDEX idx_shop_hours_shop_day ON shop_hours(shop_id, day_of_week);

CREATE TABLE shop_external_refs (
    id                TEXT PRIMARY KEY,
    shop_id           TEXT NOT NULL REFERENCES shops(id) ON DELETE CASCADE,
    provider          TEXT NOT NULL CHECK (provider IN ('nominatim', 'google_places')),
    external_id       TEXT NOT NULL,
    raw_metadata_json TEXT NOT NULL DEFAULT '{}',
    fetched_at        TEXT NOT NULL,
    UNIQUE (provider, external_id),
    UNIQUE (shop_id, provider)
) STRICT;

CREATE TABLE beans (
    id                         TEXT PRIMARY KEY,
    roaster_id                 TEXT NOT NULL REFERENCES roasters(id) ON DELETE RESTRICT,
    slug                       TEXT NOT NULL UNIQUE,
    name                       TEXT NOT NULL,
    roast_level                TEXT CHECK (roast_level IN ('light', 'medium_light', 'medium', 'medium_dark', 'dark')),
    roast_style                TEXT CHECK (roast_style IN ('filter', 'espresso', 'omni')),
    processing_method          TEXT CHECK (processing_method IN ('washed', 'natural', 'honey', 'anaerobic', 'co_ferment', 'other')),
    varietal                   TEXT,
    is_blend                   INTEGER NOT NULL DEFAULT 0 CHECK (is_blend IN (0, 1)),
    is_decaf                   INTEGER NOT NULL DEFAULT 0 CHECK (is_decaf IN (0, 1)),
    decaf_method               TEXT,
    roaster_tasting_notes_json TEXT NOT NULL DEFAULT '[]',
    status                     TEXT NOT NULL DEFAULT 'in_stock'
                                   CHECK (status IN ('in_stock', 'seasonal', 'retired')),
    description                TEXT NOT NULL DEFAULT '',
    version                    INTEGER NOT NULL DEFAULT 1 CHECK (version >= 1),
    created_by                 TEXT REFERENCES users(id) ON DELETE SET NULL,
    updated_by                 TEXT REFERENCES users(id) ON DELETE SET NULL,
    created_at                 TEXT NOT NULL,
    updated_at                 TEXT NOT NULL
) STRICT;

CREATE INDEX idx_beans_roaster_id ON beans(roaster_id);
CREATE INDEX idx_beans_roast_level ON beans(roast_level);
CREATE INDEX idx_beans_roast_style ON beans(roast_style);
CREATE INDEX idx_beans_processing_method ON beans(processing_method);
CREATE INDEX idx_beans_status ON beans(status);

CREATE TABLE bean_origins (
    id                   TEXT PRIMARY KEY,
    bean_id              TEXT NOT NULL REFERENCES beans(id) ON DELETE CASCADE,
    country              TEXT NOT NULL,
    region               TEXT,
    farm_or_producer     TEXT,
    elevation_meters_min INTEGER,
    elevation_meters_max INTEGER,
    percentage           INTEGER CHECK (percentage BETWEEN 1 AND 100)
) STRICT;

CREATE INDEX idx_bean_origins_bean_id ON bean_origins(bean_id);
CREATE INDEX idx_bean_origins_country ON bean_origins(country);

CREATE TABLE shop_beans (
    shop_id           TEXT NOT NULL REFERENCES shops(id) ON DELETE CASCADE,
    bean_id           TEXT NOT NULL REFERENCES beans(id) ON DELETE CASCADE,
    availability      TEXT NOT NULL DEFAULT 'retail_bag'
                          CHECK (availability IN ('on_bar', 'retail_bag', 'both', 'past')),
    bag_size_grams    INTEGER CHECK (bag_size_grams > 0),
    bag_price_cents   INTEGER CHECK (bag_price_cents >= 0),
    currency          TEXT,
    last_confirmed_at TEXT,
    updated_by        TEXT REFERENCES users(id) ON DELETE SET NULL,
    updated_at        TEXT NOT NULL,
    PRIMARY KEY (shop_id, bean_id)
) STRICT;

CREATE INDEX idx_shop_beans_bean_id ON shop_beans(bean_id);

CREATE TABLE menu_items (
    id           TEXT PRIMARY KEY,
    shop_id      TEXT NOT NULL REFERENCES shops(id) ON DELETE CASCADE,
    bean_id      TEXT REFERENCES beans(id) ON DELETE SET NULL,
    category     TEXT NOT NULL,
    name         TEXT NOT NULL,
    description  TEXT,
    price_cents  INTEGER CHECK (price_cents >= 0),
    currency     TEXT,
    availability TEXT NOT NULL DEFAULT 'permanent'
                     CHECK (availability IN ('permanent', 'seasonal', 'discontinued')),
    version      INTEGER NOT NULL DEFAULT 1 CHECK (version >= 1),
    created_by   TEXT REFERENCES users(id) ON DELETE SET NULL,
    updated_by   TEXT REFERENCES users(id) ON DELETE SET NULL,
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL
) STRICT;

CREATE INDEX idx_menu_items_shop_id ON menu_items(shop_id);
CREATE INDEX idx_menu_items_bean_id ON menu_items(bean_id);

CREATE TABLE photos (
    id          TEXT PRIMARY KEY,
    uploaded_by TEXT REFERENCES users(id) ON DELETE SET NULL,
    target_type TEXT NOT NULL CHECK (target_type IN ('shop', 'roaster', 'bean', 'menu_item', 'visit')),
    target_id   TEXT NOT NULL,
    category    TEXT NOT NULL CHECK (category IN ('exterior', 'interior', 'seating', 'drink', 'food', 'menu', 'bean_bag', 'roast', 'equipment')),
    visibility  TEXT NOT NULL DEFAULT 'public' CHECK (visibility IN ('public', 'private')),
    blob_key    TEXT NOT NULL UNIQUE,
    thumb_key   TEXT NOT NULL UNIQUE,
    mime_type   TEXT NOT NULL,
    width       INTEGER CHECK (width > 0),
    height      INTEGER CHECK (height > 0),
    size_bytes  INTEGER NOT NULL CHECK (size_bytes > 0),
    caption     TEXT,
    created_at  TEXT NOT NULL
) STRICT;

CREATE INDEX idx_photos_target ON photos(target_type, target_id);
CREATE INDEX idx_photos_uploaded_by ON photos(uploaded_by);

CREATE TABLE entity_revisions (
    id             TEXT PRIMARY KEY,
    entity_type    TEXT NOT NULL CHECK (entity_type IN ('shop', 'roaster', 'bean', 'menu_item')),
    entity_id      TEXT NOT NULL,
    version        INTEGER NOT NULL CHECK (version >= 1),
    changed_by     TEXT REFERENCES users(id) ON DELETE SET NULL,
    change_summary TEXT,
    snapshot_json  TEXT NOT NULL,
    created_at     TEXT NOT NULL,
    UNIQUE (entity_type, entity_id, version)
) STRICT;

CREATE INDEX idx_entity_revisions_entity ON entity_revisions(entity_type, entity_id, version DESC);

-- ============================================================================
-- Layer 2: Subjective Perspectives (Per-User Reviews, Visits & Lists)
-- ============================================================================

CREATE TABLE shop_reviews (
    id                   TEXT PRIMARY KEY,
    shop_id              TEXT NOT NULL REFERENCES shops(id) ON DELETE CASCADE,
    user_id              TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    visibility           TEXT NOT NULL DEFAULT 'public' CHECK (visibility IN ('public', 'private')),
    -- 3-level coarse ratings (1 = Bad/Low/Scarce/Quiet, 2 = Medium/Fine/Moderate, 3 = Good/High/Easy/Loud, NULL = Not yet rated)
    overall_rating       INTEGER CHECK (overall_rating IN (1, 2, 3)),
    coffee_quality       INTEGER CHECK (coffee_quality IN (1, 2, 3)),
    atmosphere           INTEGER CHECK (atmosphere IN (1, 2, 3)),
    seating_comfort      INTEGER CHECK (seating_comfort IN (1, 2, 3)),
    workability          INTEGER CHECK (workability IN (1, 2, 3)),
    service              INTEGER CHECK (service IN (1, 2, 3)),
    value                INTEGER CHECK (value IN (1, 2, 3)),
    food_and_menu        INTEGER CHECK (food_and_menu IN (1, 2, 3)),
    noise_level          INTEGER CHECK (noise_level IN (1, 2, 3)),
    seating_availability INTEGER CHECK (seating_availability IN (1, 2, 3)),
    wifi_reliability     INTEGER CHECK (wifi_reliability IN (1, 2, 3)),
    -- Binary verdicts (0 = Bad/No, NULL = Not yet rated, 1 = Good/Yes)
    would_return         INTEGER CHECK (would_return IN (0, 1)),
    worth_a_detour       INTEGER CHECK (worth_a_detour IN (0, 1)),
    body                 TEXT,
    pros                 TEXT,
    cons                 TEXT,
    version              INTEGER NOT NULL DEFAULT 1 CHECK (version >= 1),
    created_at           TEXT NOT NULL,
    updated_at           TEXT NOT NULL,
    UNIQUE (shop_id, user_id)
) STRICT;

CREATE INDEX idx_shop_reviews_user_id ON shop_reviews(user_id);
CREATE INDEX idx_shop_reviews_shop_visibility ON shop_reviews(shop_id, visibility);

CREATE TABLE bean_reviews (
    id                          TEXT PRIMARY KEY,
    bean_id                     TEXT NOT NULL REFERENCES beans(id) ON DELETE CASCADE,
    user_id                     TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    visibility                  TEXT NOT NULL DEFAULT 'public' CHECK (visibility IN ('public', 'private')),
    -- 3-level coarse ratings (1/2/3/NULL)
    overall_rating              INTEGER CHECK (overall_rating IN (1, 2, 3)),
    sensory_acidity             INTEGER CHECK (sensory_acidity IN (1, 2, 3)),
    sensory_sweetness           INTEGER CHECK (sensory_sweetness IN (1, 2, 3)),
    sensory_body                INTEGER CHECK (sensory_body IN (1, 2, 3)),
    sensory_clarity             INTEGER CHECK (sensory_clarity IN (1, 2, 3)),
    -- Binary verdict (0/1/NULL)
    would_buy_again             INTEGER CHECK (would_buy_again IN (0, 1)),
    personal_tasting_notes_json TEXT NOT NULL DEFAULT '[]',
    brew_method                 TEXT,
    recipe_notes                TEXT,
    purchased_at_shop_id        TEXT REFERENCES shops(id) ON DELETE SET NULL,
    roast_date                  TEXT,
    body                        TEXT,
    version                     INTEGER NOT NULL DEFAULT 1 CHECK (version >= 1),
    created_at                  TEXT NOT NULL,
    updated_at                  TEXT NOT NULL,
    UNIQUE (bean_id, user_id)
) STRICT;

CREATE INDEX idx_bean_reviews_user_id ON bean_reviews(user_id);
CREATE INDEX idx_bean_reviews_bean_visibility ON bean_reviews(bean_id, visibility);

CREATE TABLE menu_item_reviews (
    id                TEXT PRIMARY KEY,
    menu_item_id      TEXT NOT NULL REFERENCES menu_items(id) ON DELETE CASCADE,
    user_id           TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    visibility        TEXT NOT NULL DEFAULT 'public' CHECK (visibility IN ('public', 'private')),
    rating            INTEGER CHECK (rating IN (1, 2, 3)),
    would_order_again INTEGER CHECK (would_order_again IN (0, 1)),
    body              TEXT,
    version           INTEGER NOT NULL DEFAULT 1 CHECK (version >= 1),
    created_at        TEXT NOT NULL,
    updated_at        TEXT NOT NULL,
    UNIQUE (menu_item_id, user_id)
) STRICT;

CREATE INDEX idx_menu_item_reviews_user_id ON menu_item_reviews(user_id);

CREATE TABLE visits (
    id                   TEXT PRIMARY KEY,
    shop_id              TEXT NOT NULL REFERENCES shops(id) ON DELETE CASCADE,
    user_id              TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    visited_at           TEXT NOT NULL,
    stay_duration        TEXT CHECK (stay_duration IN ('grab_and_go', 'short', 'extended')),
    what_ordered         TEXT,
    noise_level          INTEGER CHECK (noise_level IN (1, 2, 3)),
    seating_availability INTEGER CHECK (seating_availability IN (1, 2, 3)),
    wifi_reliability     INTEGER CHECK (wifi_reliability IN (1, 2, 3)),
    note                 TEXT,
    visibility           TEXT NOT NULL DEFAULT 'public' CHECK (visibility IN ('public', 'private')),
    created_at           TEXT NOT NULL,
    updated_at           TEXT NOT NULL
) STRICT;

CREATE INDEX idx_visits_shop_visited ON visits(shop_id, visited_at DESC);
CREATE INDEX idx_visits_user_visited ON visits(user_id, visited_at DESC);

CREATE TABLE lists (
    id          TEXT PRIMARY KEY,
    owner_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    slug        TEXT NOT NULL,
    name        TEXT NOT NULL,
    description TEXT,
    is_system   INTEGER NOT NULL DEFAULT 0 CHECK (is_system IN (0, 1)),
    system_kind TEXT CHECK (system_kind IN ('favorites', 'want_to_try', 'visited')),
    visibility  TEXT NOT NULL DEFAULT 'private' CHECK (visibility IN ('public', 'private')),
    created_at  TEXT NOT NULL,
    updated_at  TEXT NOT NULL,
    UNIQUE (owner_id, slug)
) STRICT;

CREATE INDEX idx_lists_owner_id ON lists(owner_id);

CREATE TABLE list_items (
    list_id     TEXT NOT NULL REFERENCES lists(id) ON DELETE CASCADE,
    target_type TEXT NOT NULL CHECK (target_type IN ('shop', 'roaster', 'bean', 'menu_item')),
    target_id   TEXT NOT NULL,
    position    INTEGER NOT NULL DEFAULT 0,
    note        TEXT,
    added_at    TEXT NOT NULL,
    PRIMARY KEY (list_id, target_type, target_id)
) STRICT;

-- ============================================================================
-- Layer 3: Strictly Private Personal Reference Notes (NO visibility column)
-- ============================================================================

CREATE TABLE user_notes (
    id          TEXT PRIMARY KEY,
    user_id     TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    target_type TEXT NOT NULL CHECK (target_type IN ('shop', 'roaster', 'bean', 'menu_item')),
    target_id   TEXT NOT NULL,
    body        TEXT NOT NULL DEFAULT '',
    version     INTEGER NOT NULL DEFAULT 1 CHECK (version >= 1),
    created_at  TEXT NOT NULL,
    updated_at  TEXT NOT NULL,
    UNIQUE (user_id, target_type, target_id)
) STRICT;

CREATE INDEX idx_user_notes_user_target ON user_notes(user_id, target_type, target_id);

-- ============================================================================
-- FTS5 Full-Text Search Virtual Tables & Sync Triggers
-- Note: FTS5 virtual tables cannot use STRICT.
-- Privacy invariant: user_notes is NEVER indexed; reviews_fts indexes ONLY
-- visibility = 'public' reviews and immediately drops rows made private.
-- ============================================================================

CREATE VIRTUAL TABLE shops_fts USING fts5(
    shop_id UNINDEXED,
    name,
    brand_group,
    neighborhood,
    city,
    region,
    address_line1,
    tokenize='unicode61'
);

CREATE TRIGGER shops_fts_ai AFTER INSERT ON shops BEGIN
    INSERT INTO shops_fts (shop_id, name, brand_group, neighborhood, city, region, address_line1)
    VALUES (
        NEW.id,
        NEW.name,
        COALESCE(NEW.brand_group, ''),
        COALESCE(NEW.neighborhood, ''),
        COALESCE(NEW.city, ''),
        COALESCE(NEW.region, ''),
        COALESCE(NEW.address_line1, '')
    );
END;

CREATE TRIGGER shops_fts_ad AFTER DELETE ON shops BEGIN
    DELETE FROM shops_fts WHERE shop_id = OLD.id;
END;

CREATE TRIGGER shops_fts_au AFTER UPDATE ON shops BEGIN
    DELETE FROM shops_fts WHERE shop_id = OLD.id;
    INSERT INTO shops_fts (shop_id, name, brand_group, neighborhood, city, region, address_line1)
    VALUES (
        NEW.id,
        NEW.name,
        COALESCE(NEW.brand_group, ''),
        COALESCE(NEW.neighborhood, ''),
        COALESCE(NEW.city, ''),
        COALESCE(NEW.region, ''),
        COALESCE(NEW.address_line1, '')
    );
END;

CREATE VIRTUAL TABLE roasters_fts USING fts5(
    roaster_id UNINDEXED,
    name,
    city,
    country_code,
    description,
    tokenize='unicode61'
);

CREATE TRIGGER roasters_fts_ai AFTER INSERT ON roasters BEGIN
    INSERT INTO roasters_fts (roaster_id, name, city, country_code, description)
    VALUES (
        NEW.id,
        NEW.name,
        COALESCE(NEW.city, ''),
        COALESCE(NEW.country_code, ''),
        COALESCE(NEW.description, '')
    );
END;

CREATE TRIGGER roasters_fts_ad AFTER DELETE ON roasters BEGIN
    DELETE FROM roasters_fts WHERE roaster_id = OLD.id;
END;

CREATE TRIGGER roasters_fts_au AFTER UPDATE ON roasters BEGIN
    DELETE FROM roasters_fts WHERE roaster_id = OLD.id;
    INSERT INTO roasters_fts (roaster_id, name, city, country_code, description)
    VALUES (
        NEW.id,
        NEW.name,
        COALESCE(NEW.city, ''),
        COALESCE(NEW.country_code, ''),
        COALESCE(NEW.description, '')
    );
END;

CREATE VIRTUAL TABLE beans_fts USING fts5(
    bean_id UNINDEXED,
    name,
    processing_method,
    varietal,
    roaster_tasting_notes,
    description,
    tokenize='unicode61'
);

CREATE TRIGGER beans_fts_ai AFTER INSERT ON beans BEGIN
    INSERT INTO beans_fts (bean_id, name, processing_method, varietal, roaster_tasting_notes, description)
    VALUES (
        NEW.id,
        NEW.name,
        COALESCE(NEW.processing_method, ''),
        COALESCE(NEW.varietal, ''),
        COALESCE(NEW.roaster_tasting_notes_json, ''),
        COALESCE(NEW.description, '')
    );
END;

CREATE TRIGGER beans_fts_ad AFTER DELETE ON beans BEGIN
    DELETE FROM beans_fts WHERE bean_id = OLD.id;
END;

CREATE TRIGGER beans_fts_au AFTER UPDATE ON beans BEGIN
    DELETE FROM beans_fts WHERE bean_id = OLD.id;
    INSERT INTO beans_fts (bean_id, name, processing_method, varietal, roaster_tasting_notes, description)
    VALUES (
        NEW.id,
        NEW.name,
        COALESCE(NEW.processing_method, ''),
        COALESCE(NEW.varietal, ''),
        COALESCE(NEW.roaster_tasting_notes_json, ''),
        COALESCE(NEW.description, '')
    );
END;

CREATE VIRTUAL TABLE reviews_fts USING fts5(
    review_id UNINDEXED,
    target_type UNINDEXED,
    target_id UNINDEXED,
    body,
    extra,
    tokenize='unicode61'
);

CREATE TRIGGER shop_reviews_fts_ai AFTER INSERT ON shop_reviews
WHEN NEW.visibility = 'public' BEGIN
    INSERT INTO reviews_fts (review_id, target_type, target_id, body, extra)
    VALUES (
        NEW.id,
        'shop',
        NEW.shop_id,
        COALESCE(NEW.body, ''),
        TRIM(COALESCE(NEW.pros, '') || ' ' || COALESCE(NEW.cons, ''))
    );
END;

CREATE TRIGGER shop_reviews_fts_ad AFTER DELETE ON shop_reviews BEGIN
    DELETE FROM reviews_fts WHERE review_id = OLD.id AND target_type = 'shop';
END;

CREATE TRIGGER shop_reviews_fts_au AFTER UPDATE ON shop_reviews BEGIN
    DELETE FROM reviews_fts WHERE review_id = OLD.id AND target_type = 'shop';
    INSERT INTO reviews_fts (review_id, target_type, target_id, body, extra)
    SELECT
        NEW.id,
        'shop',
        NEW.shop_id,
        COALESCE(NEW.body, ''),
        TRIM(COALESCE(NEW.pros, '') || ' ' || COALESCE(NEW.cons, ''))
    WHERE NEW.visibility = 'public';
END;

CREATE TRIGGER bean_reviews_fts_ai AFTER INSERT ON bean_reviews
WHEN NEW.visibility = 'public' BEGIN
    INSERT INTO reviews_fts (review_id, target_type, target_id, body, extra)
    VALUES (
        NEW.id,
        'bean',
        NEW.bean_id,
        COALESCE(NEW.body, ''),
        TRIM(COALESCE(NEW.personal_tasting_notes_json, '') || ' ' || COALESCE(NEW.brew_method, '') || ' ' || COALESCE(NEW.recipe_notes, ''))
    );
END;

CREATE TRIGGER bean_reviews_fts_ad AFTER DELETE ON bean_reviews BEGIN
    DELETE FROM reviews_fts WHERE review_id = OLD.id AND target_type = 'bean';
END;

CREATE TRIGGER bean_reviews_fts_au AFTER UPDATE ON bean_reviews BEGIN
    DELETE FROM reviews_fts WHERE review_id = OLD.id AND target_type = 'bean';
    INSERT INTO reviews_fts (review_id, target_type, target_id, body, extra)
    SELECT
        NEW.id,
        'bean',
        NEW.bean_id,
        COALESCE(NEW.body, ''),
        TRIM(COALESCE(NEW.personal_tasting_notes_json, '') || ' ' || COALESCE(NEW.brew_method, '') || ' ' || COALESCE(NEW.recipe_notes, ''))
    WHERE NEW.visibility = 'public';
END;
