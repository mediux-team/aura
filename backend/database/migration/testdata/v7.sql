-- The database of aura v0.9.108 (version 7), with a saved movie and show
CREATE TABLE MediaItems (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    tmdb_id TEXT NOT NULL,
    library_title TEXT NOT NULL,
    edition TEXT NOT NULL DEFAULT '',
    rating_key TEXT NOT NULL,
    type TEXT NOT NULL CHECK (type IN ('movie','show')),
    title TEXT NOT NULL,
    year INTEGER NOT NULL,
    on_server INTEGER NOT NULL DEFAULT 0 CHECK (on_server IN (0,1)),
    UNIQUE (tmdb_id, library_title, edition)
);

CREATE TABLE Movies (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    media_item_id INTEGER NOT NULL UNIQUE,
    path TEXT NOT NULL,
    size INTEGER NOT NULL,
    duration INTEGER NOT NULL,
    FOREIGN KEY (media_item_id) REFERENCES MediaItems(id)
        ON DELETE CASCADE
        ON UPDATE CASCADE
);

CREATE TABLE Series (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    media_item_id INTEGER NOT NULL UNIQUE,
    season_count INTEGER,
    episode_count INTEGER,
    location TEXT,
    FOREIGN KEY (media_item_id) REFERENCES MediaItems(id)
        ON DELETE CASCADE
        ON UPDATE CASCADE
);

CREATE TABLE Seasons (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    series_id INTEGER NOT NULL,
    rating_key TEXT NOT NULL,
    season_number INTEGER NOT NULL,
    episode_count INTEGER,
    FOREIGN KEY (series_id) REFERENCES Series(id)
        ON DELETE CASCADE
        ON UPDATE CASCADE,
    UNIQUE (series_id, season_number)
);

CREATE TABLE Episodes (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    season_id INTEGER NOT NULL,
    rating_key TEXT NOT NULL,
    episode_number INTEGER NOT NULL,
    title TEXT,
    path TEXT NOT NULL,
    size INTEGER NOT NULL,
    duration INTEGER NOT NULL,
    FOREIGN KEY (season_id) REFERENCES Seasons(id)
        ON DELETE CASCADE
        ON UPDATE CASCADE,
    UNIQUE (season_id, episode_number)
);

CREATE TABLE PosterSets (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    set_id TEXT NOT NULL UNIQUE,
    type TEXT NOT NULL CHECK (type IN ('show','movie','collection')),
    title TEXT NOT NULL,
    user TEXT NOT NULL,
    date_created DATETIME,
    date_updated DATETIME
);

CREATE TABLE ImageFiles (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    poster_set_id INTEGER NOT NULL,

    -- Which item inside the set this image belongs to (required for collection sets)
    item_tmdb_id TEXT NOT NULL,

    image_id TEXT NOT NULL,
    image_type TEXT NOT NULL CHECK (image_type IN ('poster','backdrop','season_poster','titlecard')),
    image_last_updated DATETIME NOT NULL,
    image_season_number INTEGER,
    image_episode_number INTEGER,

    FOREIGN KEY (poster_set_id) REFERENCES PosterSets(id)
        ON DELETE CASCADE
        ON UPDATE CASCADE,

    -- Same image_id can exist multiple times in a set if it belongs to different items (e.g., collections)
    UNIQUE (poster_set_id, image_id, item_tmdb_id)
);

CREATE TABLE SavedItems (
    tmdb_id TEXT NOT NULL,
    library_title TEXT NOT NULL,
    edition TEXT NOT NULL DEFAULT '',
    poster_set_id INTEGER NOT NULL,

    -- Per MediaItem/Set toggles
    poster_selected INTEGER NOT NULL DEFAULT 0 CHECK (poster_selected IN (0,1)),
    backdrop_selected INTEGER NOT NULL DEFAULT 0 CHECK (backdrop_selected IN (0,1)),
    season_poster_selected INTEGER NOT NULL DEFAULT 0 CHECK (season_poster_selected IN (0,1)),
    special_season_poster_selected INTEGER NOT NULL DEFAULT 0 CHECK (special_season_poster_selected IN (0,1)),
    titlecard_selected INTEGER NOT NULL DEFAULT 0 CHECK (titlecard_selected IN (0,1)),

    autodownload INTEGER NOT NULL DEFAULT 0 CHECK (autodownload IN (0,1)),
    auto_add_new_collection_items INTEGER NOT NULL DEFAULT 0 CHECK (auto_add_new_collection_items IN (0,1)),
    last_downloaded DATETIME NOT NULL,

    PRIMARY KEY (tmdb_id, library_title, edition, poster_set_id),

    FOREIGN KEY (poster_set_id) REFERENCES PosterSets(id)
        ON DELETE CASCADE
        ON UPDATE CASCADE,

    FOREIGN KEY (tmdb_id, library_title, edition) REFERENCES MediaItems(tmdb_id, library_title, edition)
        ON DELETE CASCADE
        ON UPDATE CASCADE
) WITHOUT ROWID;

CREATE TABLE IgnoredItems (
    tmdb_id TEXT NOT NULL,
    library_title TEXT NOT NULL,
    edition TEXT NOT NULL DEFAULT '',

    -- 'always' = persist until user un-ignores
    -- 'until-set-available'   = cleared by cron job when a set becomes available
    -- 'until-new-set-available' = never cleared by cron job, but user notified when a new set becomes available and given the option to clear the ignore manually
    mode TEXT NOT NULL CHECK (mode IN ('always','until-set-available','until-new-set-available')),

    -- Sets that currently available for this item (array stored as JSON string)
    current_sets TEXT NOT NULL DEFAULT '[]',

    PRIMARY KEY (tmdb_id, library_title, edition)
) WITHOUT ROWID;

CREATE TABLE DownloadQueueJobs (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    tmdb_id TEXT NOT NULL,
    library_title TEXT NOT NULL,
    edition TEXT NOT NULL DEFAULT '',
    media_item_title TEXT NOT NULL,
    payload TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending','processing','success','warning','error')),
    result_message TEXT NOT NULL DEFAULT '',
    result_errors TEXT NOT NULL DEFAULT '[]',
    result_warnings TEXT NOT NULL DEFAULT '[]',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    started_at DATETIME,
    finished_at DATETIME,
    worker_id TEXT NOT NULL DEFAULT ''
);
CREATE INDEX idx_downloadqueuejobs_status ON DownloadQueueJobs(status, created_at);
CREATE INDEX idx_downloadqueuejobs_item ON DownloadQueueJobs(tmdb_id, library_title, edition);

CREATE TABLE DownloadHistory (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    tmdb_id TEXT NOT NULL,
    library_title TEXT NOT NULL,
    edition TEXT NOT NULL DEFAULT '',
    media_item_title TEXT NOT NULL,
    media_item_year INTEGER NOT NULL,
    set_id TEXT NOT NULL,
    set_title TEXT NOT NULL,
    images_succeeded INTEGER NOT NULL DEFAULT 0,
    images_failed INTEGER NOT NULL DEFAULT 0,
    status TEXT NOT NULL CHECK (status IN ('success','warning','error')),
    failed_images TEXT NOT NULL DEFAULT '[]',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_downloadhistory_status_created ON DownloadHistory(status, created_at);

CREATE INDEX idx_seasons_series_id ON Seasons(series_id);
CREATE INDEX idx_episodes_season_id ON Episodes(season_id);

CREATE INDEX idx_imagefiles_poster_set_id ON ImageFiles(poster_set_id);
CREATE INDEX idx_imagefiles_set_type ON ImageFiles(poster_set_id, image_type);
CREATE INDEX idx_imagefiles_item_tmdb_id ON ImageFiles(item_tmdb_id);
CREATE INDEX idx_imagefiles_item_tmdb_type ON ImageFiles(item_tmdb_id, image_type);

CREATE INDEX idx_saveditems_poster_set_id ON SavedItems(poster_set_id);
CREATE INDEX idx_saveditems_item ON SavedItems(tmdb_id, library_title);

CREATE INDEX idx_ignoreditems_mode ON IgnoredItems(mode);

CREATE TABLE VERSION (version INTEGER NOT NULL);
INSERT INTO VERSION (version) VALUES (7);

INSERT INTO MediaItems (id, tmdb_id, library_title, edition, rating_key, type, title, year, on_server) VALUES
    (1, '1', 'Movies', '', 'm1', 'movie', 'Movie', 2020, 1),
    (2, '2', 'Series', '', 's2', 'show', 'Show', 2020, 1);
INSERT INTO Movies (media_item_id, path, size, duration) VALUES (1, '/movies/Movie.mkv', 10, 20);
INSERT INTO Series (id, media_item_id, season_count, episode_count, location) VALUES (1, 2, 1, 1, '/series/Show');
INSERT INTO Seasons (id, series_id, rating_key, season_number, episode_count) VALUES (1, 1, 's2-1', 1, 1);
INSERT INTO Episodes (season_id, rating_key, episode_number, title, path, size, duration) VALUES
    (1, 's2-1-1', 1, 'Pilot', '/series/Show/S01E01.mkv', 1, 1);

INSERT INTO PosterSets (id, set_id, type, title, user, date_created, date_updated) VALUES
    (1, '100', 'movie', 'Movie Set', 'creator', '2026-01-01 00:00:00+00:00', '2026-01-02 00:00:00+00:00'),
    (2, '200', 'show', 'Show Set', 'other', '2026-01-01 00:00:00+00:00', '2026-01-02 00:00:00+00:00');
INSERT INTO ImageFiles (poster_set_id, item_tmdb_id, image_id, image_type, image_last_updated, image_season_number, image_episode_number) VALUES
    (1, '1', 'mp', 'poster', '2026-01-02 00:00:00+00:00', NULL, NULL),
    (2, '2', 'sp', 'poster', '2026-01-02 00:00:00+00:00', NULL, NULL),
    (2, '2', 'st', 'titlecard', '2026-01-02 00:00:00+00:00', 1, 1);
INSERT INTO SavedItems (tmdb_id, library_title, edition, poster_set_id, poster_selected, titlecard_selected, autodownload, last_downloaded) VALUES
    ('1', 'Movies', '', 1, 1, 0, 1, '2026-03-01 12:00:00+00:00'),
    ('2', 'Series', '', 2, 1, 1, 0, '2026-03-02 12:00:00+00:00');
