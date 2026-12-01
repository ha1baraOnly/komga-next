-- +goose Up
--
-- Komga Next PostgreSQL baseline schema.
--
-- This single migration is the squashed result of the development-era chain
-- 00001..00009 (initial dump, readlist backfill, scan_session, file-delete state,
-- backend HDD fixes / search documents, authors JSON null fix, read_progress_state,
-- task queue backlog, page_hash_thumbnail). Historical data backfills and legacy
-- compatibility branches were intentionally dropped: a fresh database starts empty.
--
-- GIN indexes on the *_search_document tables are NOT created here. They are built
-- by the startup migrator (internal/infrastructure/database/migrator.go) after the
-- resumable search-document backfill, so that large imported libraries never pay for
-- GIN maintenance during the backfill. search_document_activation is activated by the
-- same stage.

SET check_function_bodies = false;

-- ---------------------------------------------------------------------------
-- Extensions
-- ---------------------------------------------------------------------------

CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public;
CREATE EXTENSION IF NOT EXISTS "uuid-ossp" WITH SCHEMA public;
CREATE EXTENSION IF NOT EXISTS unaccent WITH SCHEMA public;

-- ---------------------------------------------------------------------------
-- Core tables
-- ---------------------------------------------------------------------------

CREATE TABLE public.user_api_key
(
    id                 text NOT NULL,
    user_id            text,
    key                text,
    comment            text,
    created_at         timestamp with time zone,
    last_modified_date timestamp with time zone
);

CREATE TABLE public.authentication_activity
(
    id              text NOT NULL,
    user_id         text,
    email           text,
    api_key_id      text,
    api_key_comment text,
    ip              text,
    user_agent      text,
    success         boolean,
    source          text,
    error           text,
    date_time       timestamp with time zone
);

CREATE TABLE public.book_metadata
(
    book_id           text,
    title             text,
    number            text,
    number_sort       numeric,
    summary           text,
    release_date      timestamp with time zone,
    isbn              text,
    title_lock        boolean,
    number_lock       boolean,
    number_sort_lock  boolean,
    summary_lock      boolean,
    release_date_lock boolean,
    authors_lock      boolean,
    tags_lock         boolean,
    isbn_lock         boolean,
    links_lock        boolean,
    authors           bytea,
    tags              bytea,
    links             bytea,
    created_at        timestamp with time zone,
    updated_at        timestamp with time zone
);

CREATE TABLE public.book_metadata_aggregation_author
(
    series_id text,
    name      text,
    role      text
);

CREATE TABLE public.book_metadata_aggregation_tag
(
    series_id text,
    tag       text
);

CREATE TABLE public.book_metadata_aggregation
(
    series_id      text,
    release_date   timestamp with time zone,
    summary        text,
    summary_number text,
    authors        bytea,
    tags           bytea,
    created_at     timestamp with time zone,
    updated_at     timestamp with time zone
);

CREATE TABLE public.book
(
    id                 text NOT NULL,
    series_id          text,
    library_id         text,
    name               text,
    url                text,
    number             numeric,
    file_last_modified timestamp with time zone,
    file_size          bigint,
    file_hash          text,
    file_hash_koreader text,
    deleted_date       timestamp with time zone,
    one_shot           boolean,
    created_at         timestamp with time zone,
    updated_at         timestamp with time zone,
    last_seen_scan_id  text,
    file_delete_status text NOT NULL DEFAULT '',
    file_delete_requested_at timestamp with time zone,
    file_deleted_at    timestamp with time zone,
    file_delete_error  text NOT NULL DEFAULT ''
);

CREATE TABLE public.client_settings_global
(
    key                text,
    value              text,
    allow_unauthorized boolean
);

CREATE TABLE public.client_settings_user
(
    user_id text,
    key     text,
    value   text
);

CREATE TABLE public.historical_event
(
    id          text NOT NULL,
    type        text,
    book_id     text,
    series_id   text,
    properties  bytea,
    "timestamp" timestamp with time zone
);

CREATE TABLE public."user"
(
    id                   text NOT NULL,
    email                text,
    password             text,
    roles                bytea,
    age_restriction      bigint,
    age_condition        text,
    labels_allow         bytea,
    labels_exclude       bytea,
    shared_library_ids   bytea,
    shared_all_libraries boolean,
    created_at           timestamp with time zone,
    updated_at           timestamp with time zone
);

CREATE TABLE public.library
(
    id                                     text NOT NULL,
    name                                   text,
    root                                   text,
    import_comic_info_book                 boolean,
    import_comic_info_series               boolean,
    import_comic_info_collection           boolean,
    import_comic_info_read_list            boolean,
    import_comic_info_series_append_volume boolean,
    import_epub_book                       boolean,
    import_epub_series                     boolean,
    import_mylar_series                    boolean,
    import_local_artwork                   boolean,
    import_barcode_isbn                    boolean,
    scan_force_modified_time               boolean,
    scan_interval                          text,
    scan_on_startup                        boolean,
    scan_cbx                               boolean,
    scan_pdf                               boolean,
    scan_epub                              boolean,
    scan_directory_exclusions              bytea,
    hash_files                             boolean,
    hash_pages                             boolean,
    hash_koreader                          boolean,
    hash_type                              text,
    repair_extensions                      boolean,
    convert_to_cbz                         boolean,
    empty_trash_after_scan                 boolean,
    analyze_dimensions                     boolean,
    series_cover                           text,
    oneshots_directory                     text,
    unavailable_date                       timestamp with time zone,
    created_at                             timestamp with time zone,
    updated_at                             timestamp with time zone
);

CREATE TABLE public.media
(
    book_id                text PRIMARY KEY,
    status                 text,
    media_type             text,
    page_count             bigint,
    comment                text,
    epub_divina_compatible boolean,
    epub_is_kepub          boolean,
    pages                  bytea,
    files                  bytea,
    extension              bytea,
    created_at             timestamp with time zone,
    updated_at             timestamp with time zone
);

CREATE TABLE public.media_extension_epub
(
    book_id         text,
    toc             bytea,
    landmarks       bytea,
    page_list       bytea,
    is_fixed_layout boolean,
    positions       bytea
);

CREATE TABLE public.page_hash_known
(
    hash       text,
    action     text,
    size       bigint,
    media_type text,
    created_at timestamp with time zone,
    delete_count bigint DEFAULT 0,
    last_modified timestamp with time zone
);

CREATE TABLE public.page_hash_match
(
    id          text NOT NULL,
    hash        text,
    book_id     text,
    page_url    text,
    page_number bigint,
    file_name   text,
    file_size   bigint,
    media_type  text,
    created_at  timestamp with time zone
);

CREATE TABLE public.page_hash_unknown
(
    hash        text,
    media_type  text,
    size        bigint,
    match_count bigint,
    created_at  timestamp with time zone
);

CREATE TABLE public.readlist_book
(
    read_list_id text,
    book_id      text,
    number       bigint
);

CREATE TABLE public.readlist
(
    id         text NOT NULL,
    name       text,
    summary    text,
    ordered    boolean,
    filtered   boolean,
    book_ids   bytea,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);

CREATE TABLE public.read_progress
(
    book_id     text,
    user_id     text,
    page        bigint,
    completed   boolean,
    read_date   timestamp with time zone,
    device_id   text,
    device_name text,
    locator     bytea,
    created_at  timestamp with time zone,
    updated_at  timestamp with time zone
);

CREATE TABLE public.series
(
    id                 text NOT NULL,
    library_id         text,
    name               text,
    url                text,
    file_last_modified timestamp with time zone,
    book_count         bigint,
    deleted_date       timestamp with time zone,
    one_shot           boolean,
    created_at         timestamp with time zone,
    updated_at         timestamp with time zone
);

CREATE TABLE public.collection
(
    id         text NOT NULL,
    name       text,
    ordered    boolean,
    filtered   boolean,
    series_ids bytea,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);

CREATE TABLE public.series_metadata
(
    series_id              text,
    title                  text,
    title_sort             text,
    status                 text,
    reading_direction      text,
    summary                text,
    publisher              text,
    age_rating             bigint,
    language               text,
    total_book_count       bigint,
    title_lock             boolean,
    title_sort_lock        boolean,
    status_lock            boolean,
    reading_direction_lock boolean,
    summary_lock           boolean,
    publisher_lock         boolean,
    age_rating_lock        boolean,
    language_lock          boolean,
    genres_lock            boolean,
    tags_lock              boolean,
    total_book_count_lock  boolean,
    sharing_labels_lock    boolean,
    links_lock             boolean,
    alternate_titles_lock  boolean,
    genres                 bytea,
    tags                   bytea,
    sharing_labels         bytea,
    links                  bytea,
    alternate_titles       bytea,
    created_at             timestamp with time zone,
    updated_at             timestamp with time zone
);

CREATE TABLE public.server_settings
(
    key   text,
    value text
);

CREATE TABLE public.sidecar
(
    url                text,
    parent_url         text,
    last_modified_time timestamp with time zone,
    library_id         text
);

CREATE TABLE public.sync_point_book
(
    sync_point_id               text,
    book_id                     text,
    created_date                timestamp with time zone,
    last_modified_date          timestamp with time zone,
    file_last_modified          timestamp with time zone,
    file_size                   bigint,
    file_hash                   text,
    metadata_last_modified_date timestamp with time zone,
    thumbnail_id                text,
    synced                      boolean
);

CREATE TABLE public.sync_point_readlist_book
(
    sync_point_id text,
    read_list_id  text,
    book_id       text
);

CREATE TABLE public.sync_point_readlist
(
    sync_point_id      text,
    read_list_id       text,
    read_list_name     text,
    created_date       timestamp with time zone,
    last_modified_date timestamp with time zone,
    synced             boolean
);

CREATE TABLE public.sync_point
(
    id           text NOT NULL,
    user_id      text,
    api_key_id   text,
    created_date timestamp with time zone
);

CREATE TABLE public.task
(
    id             text NOT NULL,
    type           text,
    unique_id      text NOT NULL DEFAULT '',
    priority       bigint,
    group_id       text,
    status         text,
    data           bytea,
    message        text NOT NULL DEFAULT '',
    created_at     timestamp with time zone,
    started_at     timestamp with time zone,
    completed_at   timestamp with time zone,
    owner_id       text NOT NULL DEFAULT '',
    last_heartbeat timestamp with time zone,
    lease_generation bigint NOT NULL DEFAULT 0
);

CREATE TABLE public.thumbnail_book
(
    id         text NOT NULL,
    book_id    text,
    thumbnail  bytea,
    url        text,
    selected   boolean,
    type       text,
    media_type text,
    file_size  bigint,
    dimension  bytea,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);

CREATE TABLE public.thumbnail_collection
(
    id            text NOT NULL,
    collection_id text,
    thumbnail     bytea,
    url           text,
    selected      boolean,
    type          text,
    media_type    text,
    file_size     bigint,
    dimension     bytea,
    created_at    timestamp with time zone,
    updated_at    timestamp with time zone
);

CREATE TABLE public.thumbnail_readlist
(
    id           text NOT NULL,
    read_list_id text,
    thumbnail    bytea,
    url          text,
    selected     boolean,
    type         text,
    media_type   text,
    file_size    bigint,
    dimension    bytea,
    created_at   timestamp with time zone,
    updated_at   timestamp with time zone
);

CREATE TABLE public.thumbnail_series
(
    id         text NOT NULL,
    series_id  text,
    thumbnail  bytea,
    url        text,
    selected   boolean,
    type       text,
    media_type text,
    file_size  bigint,
    dimension  bytea,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);

ALTER TABLE ONLY public.user_api_key
    ADD CONSTRAINT user_api_key_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.authentication_activity
    ADD CONSTRAINT authentication_activity_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.book
    ADD CONSTRAINT book_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.historical_event
    ADD CONSTRAINT historical_event_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public."user"
    ADD CONSTRAINT user_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.library
    ADD CONSTRAINT library_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.page_hash_match
    ADD CONSTRAINT page_hash_match_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.readlist
    ADD CONSTRAINT readlist_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.collection
    ADD CONSTRAINT collection_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.series
    ADD CONSTRAINT series_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.sync_point
    ADD CONSTRAINT sync_point_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.task
    ADD CONSTRAINT task_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.thumbnail_book
    ADD CONSTRAINT thumbnail_book_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.thumbnail_collection
    ADD CONSTRAINT thumbnail_collection_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.thumbnail_readlist
    ADD CONSTRAINT thumbnail_readlist_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.thumbnail_series
    ADD CONSTRAINT thumbnail_series_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.book_metadata
    ADD CONSTRAINT book_metadata_pkey PRIMARY KEY (book_id);

ALTER TABLE ONLY public.book_metadata_aggregation
    ADD CONSTRAINT book_metadata_aggregation_pkey PRIMARY KEY (series_id);

ALTER TABLE ONLY public.series_metadata
    ADD CONSTRAINT series_metadata_pkey PRIMARY KEY (series_id);

ALTER TABLE ONLY public.read_progress
    ADD CONSTRAINT read_progress_book_user_unique UNIQUE (book_id, user_id);

ALTER TABLE ONLY public.book
    ADD CONSTRAINT fk_books_library FOREIGN KEY (library_id) REFERENCES public.library(id);

ALTER TABLE ONLY public.media
    ADD CONSTRAINT fk_books_media FOREIGN KEY (book_id) REFERENCES public.book(id);

ALTER TABLE ONLY public.book_metadata
    ADD CONSTRAINT fk_books_metadata FOREIGN KEY (book_id) REFERENCES public.book(id);

ALTER TABLE ONLY public.read_progress
    ADD CONSTRAINT fk_read_progresses_book FOREIGN KEY (book_id) REFERENCES public.book(id);

ALTER TABLE ONLY public.read_progress
    ADD CONSTRAINT fk_read_progresses_user FOREIGN KEY (user_id) REFERENCES public."user"(id);

ALTER TABLE ONLY public.book
    ADD CONSTRAINT fk_series_books FOREIGN KEY (series_id) REFERENCES public.series(id);

ALTER TABLE ONLY public.series
    ADD CONSTRAINT fk_series_library FOREIGN KEY (library_id) REFERENCES public.library(id);

ALTER TABLE ONLY public.series_metadata
    ADD CONSTRAINT fk_series_metadata FOREIGN KEY (series_id) REFERENCES public.series(id);

--

-- ---------------------------------------------------------------------------
-- Indexes on core tables
-- ---------------------------------------------------------------------------

CREATE UNIQUE INDEX idx_server_settings_key_unique ON public.server_settings (key);

CREATE INDEX idx_book_last_seen_scan_id ON public.book (last_seen_scan_id);

CREATE INDEX idx_book_library_last_seen_active
    ON public.book (library_id, last_seen_scan_id)
    WHERE deleted_date IS NULL;

CREATE INDEX idx_book_file_delete_pending
    ON public.book (file_delete_status, file_delete_requested_at)
    WHERE deleted_date IS NOT NULL
      AND file_delete_status IN ('PENDING', 'FAILED');

-- Task queue: claim ordering and pending-task uniqueness lookups. The latter is a
-- full index so it stays usable under pgx generic parameterized plans.
CREATE INDEX idx_task_claim_order
    ON public.task (status, priority DESC, created_at ASC);

CREATE INDEX idx_task_type_status_unique_id
    ON public.task (type, status, unique_id);

-- ---------------------------------------------------------------------------
-- Auxiliary tables
-- ---------------------------------------------------------------------------

CREATE TABLE public.book_random_cycle
(
    user_id    text                     NOT NULL,
    library_id text                     NOT NULL,
    pool       text                     NOT NULL,
    seed       bigint                   NOT NULL,
    cursor     bigint                   NOT NULL DEFAULT 0,
    updated_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (user_id, library_id, pool)
);

CREATE TABLE public.readlist_request
(
    id          text PRIMARY KEY,
    name        text,
    readlist_id text,
    match_count bigint                   DEFAULT 0,
    error_count bigint                   DEFAULT 0,
    created_at  timestamp with time zone DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_readlist_request_readlist_id ON public.readlist_request (readlist_id);
CREATE INDEX idx_readlist_request_created_at ON public.readlist_request (created_at DESC);

CREATE TABLE public.scan_session
(
    id               text PRIMARY KEY,
    library_id       text                     NOT NULL REFERENCES public.library (id),
    root             text                     NOT NULL,
    status           text                     NOT NULL,
    phase            text                     NOT NULL DEFAULT '',
    started_at       timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP,
    completed_at     timestamp with time zone,
    error_message    text                     NOT NULL DEFAULT '',
    visited_dirs     bigint                   NOT NULL DEFAULT 0,
    visited_files    bigint                   NOT NULL DEFAULT 0,
    accepted_books   bigint                   NOT NULL DEFAULT 0,
    created_books    bigint                   NOT NULL DEFAULT 0,
    updated_books    bigint                   NOT NULL DEFAULT 0,
    unchanged_books  bigint                   NOT NULL DEFAULT 0,
    missing_books    bigint                   NOT NULL DEFAULT 0,
    soft_deleted_books bigint                 NOT NULL DEFAULT 0,
    current_path     text                     NOT NULL DEFAULT '',
    successful       boolean                  NOT NULL DEFAULT false,
    created_at       timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at       timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_scan_session_library_started
    ON public.scan_session (library_id, started_at DESC);

-- Server-side CAS state for read progress. Rows are initialized on demand by the
-- repository (a missing row is revision 0 when a read_progress row already exists).
CREATE TABLE public.read_progress_state
(
    book_id             text NOT NULL REFERENCES public.book (id) ON DELETE CASCADE,
    user_id             text NOT NULL REFERENCES public."user" (id) ON DELETE CASCADE,
    revision            bigint NOT NULL DEFAULT 0 CHECK (revision >= 0),
    last_operation_id   text,
    last_operation_hash text,
    last_base_revision  bigint,
    modified_at         timestamp with time zone,
    PRIMARY KEY (book_id, user_id)
);

CREATE TABLE public.page_hash_thumbnail
(
    hash      text PRIMARY KEY,
    thumbnail bytea NOT NULL
);

-- ---------------------------------------------------------------------------
-- Series metadata refresh intents (durable, generation-fenced)
-- ---------------------------------------------------------------------------

CREATE TABLE public.series_metadata_refresh_intent
(
    series_id          text PRIMARY KEY REFERENCES public.series (id) ON DELETE CASCADE,
    desired_generation bigint                   NOT NULL DEFAULT 1,
    applied_generation bigint                   NOT NULL DEFAULT 0,
    retry_count        integer                  NOT NULL DEFAULT 0,
    first_requested_at timestamp with time zone NOT NULL DEFAULT clock_timestamp(),
    requested_at       timestamp with time zone NOT NULL DEFAULT clock_timestamp(),
    next_attempt_at    timestamp with time zone NOT NULL DEFAULT clock_timestamp(),
    applied_at         timestamp with time zone,
    last_error         text                     NOT NULL DEFAULT '',
    CONSTRAINT series_refresh_generation_check CHECK (desired_generation >= 1 AND applied_generation >= 0 AND applied_generation <= desired_generation),
    CONSTRAINT series_refresh_retry_count_check CHECK (retry_count >= 0)
);

CREATE INDEX series_refresh_due_idx
    ON public.series_metadata_refresh_intent (next_attempt_at, series_id)
    WHERE desired_generation > applied_generation;

CREATE UNIQUE INDEX task_active_series_refresh_unique_id_idx
    ON public.task (unique_id)
    WHERE type = 'REFRESH_SERIES_METADATA'
      AND status IN ('PENDING', 'RUNNING')
      AND unique_id IS NOT NULL AND unique_id <> '';

-- Source-write triggers mark the owning series dirty in the writer's transaction;
-- EventBus notifications only wake the reconciler.
-- +goose StatementBegin
CREATE FUNCTION public.mark_series_metadata_refresh_dirty(p_series_id text)
RETURNS bigint
LANGUAGE plpgsql
AS $$
DECLARE
    marked_generation bigint;
BEGIN
    INSERT INTO public.series_metadata_refresh_intent (
        series_id, desired_generation, applied_generation, retry_count,
        first_requested_at, requested_at, next_attempt_at
    )
    SELECT s.id, 1, 0, 0, clock_timestamp(), clock_timestamp(), clock_timestamp() + interval '2 seconds'
    FROM public.series AS s
    WHERE s.id = p_series_id
    ON CONFLICT (series_id) DO UPDATE SET
        desired_generation = series_metadata_refresh_intent.desired_generation + 1,
        first_requested_at = CASE
            WHEN series_metadata_refresh_intent.desired_generation = series_metadata_refresh_intent.applied_generation
                THEN EXCLUDED.first_requested_at
            ELSE series_metadata_refresh_intent.first_requested_at
        END,
        requested_at = EXCLUDED.requested_at,
        next_attempt_at = LEAST(
            CASE
                WHEN series_metadata_refresh_intent.desired_generation = series_metadata_refresh_intent.applied_generation
                    THEN EXCLUDED.first_requested_at + interval '30 seconds'
                ELSE series_metadata_refresh_intent.first_requested_at + interval '30 seconds'
            END,
            EXCLUDED.requested_at + interval '2 seconds'
        )
    RETURNING desired_generation INTO marked_generation;
    RETURN marked_generation;
END;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION public.mark_library_series_metadata_refresh_dirty(p_library_id text)
RETURNS bigint
LANGUAGE plpgsql
AS $$
DECLARE
    target record;
    marked_count bigint := 0;
BEGIN
    FOR target IN SELECT id FROM public.series WHERE library_id = p_library_id ORDER BY id LOOP
        PERFORM public.mark_series_metadata_refresh_dirty(target.id);
        marked_count := marked_count + 1;
    END LOOP;
    RETURN marked_count;
END;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION public.series_refresh_book_changed()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF TG_OP = 'INSERT' THEN
        PERFORM public.mark_series_metadata_refresh_dirty(NEW.series_id);
    ELSIF TG_OP = 'DELETE' THEN
        PERFORM public.mark_series_metadata_refresh_dirty(OLD.series_id);
    ELSIF ROW(OLD.series_id, OLD.library_id, OLD.name, OLD.url, OLD.number,
              OLD.file_last_modified, OLD.file_size, OLD.file_hash,
              OLD.deleted_date, OLD.one_shot)
          IS DISTINCT FROM
          ROW(NEW.series_id, NEW.library_id, NEW.name, NEW.url, NEW.number,
              NEW.file_last_modified, NEW.file_size, NEW.file_hash,
              NEW.deleted_date, NEW.one_shot) THEN
        PERFORM public.mark_series_metadata_refresh_dirty(OLD.series_id);
        IF NEW.series_id IS DISTINCT FROM OLD.series_id THEN
            PERFORM public.mark_series_metadata_refresh_dirty(NEW.series_id);
        END IF;
    END IF;
    RETURN NULL;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER series_refresh_book_source
AFTER INSERT OR UPDATE OR DELETE ON public.book
FOR EACH ROW EXECUTE FUNCTION public.series_refresh_book_changed();

-- +goose StatementBegin
CREATE FUNCTION public.series_refresh_book_metadata_changed()
RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
    source_book_id text;
    source_series_id text;
BEGIN
    IF TG_OP = 'UPDATE' AND
       ROW(OLD.book_id, OLD.title, OLD.number, OLD.number_sort, OLD.summary,
           OLD.release_date, OLD.isbn, OLD.title_lock, OLD.number_lock,
           OLD.number_sort_lock, OLD.summary_lock, OLD.release_date_lock,
           OLD.authors_lock, OLD.tags_lock, OLD.isbn_lock, OLD.links_lock,
           OLD.authors, OLD.tags, OLD.links)
       IS NOT DISTINCT FROM
       ROW(NEW.book_id, NEW.title, NEW.number, NEW.number_sort, NEW.summary,
           NEW.release_date, NEW.isbn, NEW.title_lock, NEW.number_lock,
           NEW.number_sort_lock, NEW.summary_lock, NEW.release_date_lock,
           NEW.authors_lock, NEW.tags_lock, NEW.isbn_lock, NEW.links_lock,
           NEW.authors, NEW.tags, NEW.links) THEN
        RETURN NULL;
    END IF;
    IF TG_OP <> 'INSERT' THEN
        source_book_id := OLD.book_id;
        SELECT series_id INTO source_series_id FROM public.book WHERE id = source_book_id;
        PERFORM public.mark_series_metadata_refresh_dirty(source_series_id);
    END IF;
    IF TG_OP <> 'DELETE' THEN
        source_book_id := NEW.book_id;
        IF TG_OP <> 'UPDATE' OR source_book_id IS DISTINCT FROM OLD.book_id THEN
            SELECT series_id INTO source_series_id FROM public.book WHERE id = source_book_id;
            PERFORM public.mark_series_metadata_refresh_dirty(source_series_id);
        END IF;
    END IF;
    RETURN NULL;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER series_refresh_book_metadata_source
AFTER INSERT OR UPDATE OR DELETE ON public.book_metadata
FOR EACH ROW EXECUTE FUNCTION public.series_refresh_book_metadata_changed();

-- +goose StatementBegin
CREATE FUNCTION public.series_refresh_media_changed()
RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
    source_book_id text;
    source_series_id text;
BEGIN
    IF TG_OP = 'UPDATE' AND
       ROW(OLD.book_id, OLD.status, OLD.media_type)
       IS NOT DISTINCT FROM ROW(NEW.book_id, NEW.status, NEW.media_type) THEN
        RETURN NULL;
    END IF;
    IF TG_OP <> 'INSERT' THEN
        source_book_id := OLD.book_id;
        SELECT series_id INTO source_series_id FROM public.book WHERE id = source_book_id;
        PERFORM public.mark_series_metadata_refresh_dirty(source_series_id);
    END IF;
    IF TG_OP <> 'DELETE' THEN
        source_book_id := NEW.book_id;
        IF TG_OP <> 'UPDATE' OR source_book_id IS DISTINCT FROM OLD.book_id THEN
            SELECT series_id INTO source_series_id FROM public.book WHERE id = source_book_id;
            PERFORM public.mark_series_metadata_refresh_dirty(source_series_id);
        END IF;
    END IF;
    RETURN NULL;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER series_refresh_media_source
AFTER INSERT OR UPDATE OR DELETE ON public.media
FOR EACH ROW EXECUTE FUNCTION public.series_refresh_media_changed();

-- +goose StatementBegin
CREATE FUNCTION public.series_refresh_series_changed()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF TG_OP = 'INSERT' THEN
        PERFORM public.mark_series_metadata_refresh_dirty(NEW.id);
    ELSIF ROW(OLD.library_id, OLD.name, OLD.url, OLD.file_last_modified, OLD.deleted_date, OLD.one_shot)
       IS DISTINCT FROM
       ROW(NEW.library_id, NEW.name, NEW.url, NEW.file_last_modified, NEW.deleted_date, NEW.one_shot) THEN
        PERFORM public.mark_series_metadata_refresh_dirty(NEW.id);
    END IF;
    RETURN NULL;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER series_refresh_series_source
AFTER INSERT OR UPDATE ON public.series
FOR EACH ROW EXECUTE FUNCTION public.series_refresh_series_changed();

-- +goose StatementBegin
CREATE FUNCTION public.series_refresh_library_changed()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF ROW(OLD.import_comic_info_book, OLD.import_comic_info_series,
           OLD.import_comic_info_collection, OLD.import_comic_info_series_append_volume,
           OLD.import_epub_book, OLD.import_epub_series, OLD.import_mylar_series)
       IS DISTINCT FROM
       ROW(NEW.import_comic_info_book, NEW.import_comic_info_series,
           NEW.import_comic_info_collection, NEW.import_comic_info_series_append_volume,
           NEW.import_epub_book, NEW.import_epub_series, NEW.import_mylar_series) THEN
        PERFORM public.mark_library_series_metadata_refresh_dirty(NEW.id);
    END IF;
    RETURN NULL;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER series_refresh_library_source
AFTER UPDATE ON public.library
FOR EACH ROW EXECUTE FUNCTION public.series_refresh_library_changed();

-- ---------------------------------------------------------------------------
-- Search documents (tsvector). Computed by PL/pgSQL, maintained by triggers.
-- ---------------------------------------------------------------------------

CREATE TABLE public.book_search_document (
    book_id text PRIMARY KEY REFERENCES public.book(id) ON DELETE CASCADE,
    document tsvector NOT NULL
);

CREATE TABLE public.series_search_document (
    series_id text PRIMARY KEY REFERENCES public.series(id) ON DELETE CASCADE,
    document tsvector NOT NULL
);

CREATE TABLE public.search_document_activation (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    activated_at timestamp with time zone NOT NULL DEFAULT clock_timestamp()
);

-- +goose StatementBegin
CREATE FUNCTION public.search_book_author_names(p_book_id text, p_authors bytea)
RETURNS text
LANGUAGE plpgsql STABLE
AS $$
DECLARE
    parsed jsonb;
BEGIN
    IF p_authors IS NULL THEN
        RETURN '';
    END IF;

    BEGIN
        parsed := convert_from(p_authors, 'UTF8')::jsonb;
    EXCEPTION WHEN OTHERS THEN
        RAISE EXCEPTION 'invalid authors JSON for book %: %', p_book_id, SQLERRM
            USING ERRCODE = '22023';
    END;

    -- Go decodes JSON null as an empty Authors slice; preserve that meaning
    -- for older rows while constructing search documents.
    IF jsonb_typeof(parsed) = 'null' THEN
        RETURN '';
    END IF;

    IF jsonb_typeof(parsed) IS DISTINCT FROM 'array' THEN
        RAISE EXCEPTION 'invalid authors JSON for book %: expected an array', p_book_id
            USING ERRCODE = '22023';
    END IF;

    RETURN COALESCE((
        SELECT string_agg(author_item.value ->> 'name', ' ' ORDER BY author_item.ordinality)
        FROM jsonb_array_elements(parsed) WITH ORDINALITY AS author_item(value, ordinality)
    ), '');
END;
$$;
-- +goose StatementEnd


-- +goose StatementBegin
CREATE FUNCTION public.compute_book_search_document(p_book_id text)
RETURNS tsvector
LANGUAGE sql STABLE
AS $$
    SELECT to_tsvector('simple',
        COALESCE(bm.title, '') || ' ' || COALESCE(bm.summary, '') || ' ' ||
        COALESCE(b.name, '') || ' ' || public.search_book_author_names(b.id, bm.authors))
    FROM public.book AS b
    LEFT JOIN public.book_metadata AS bm ON bm.book_id = b.id
    WHERE b.id = p_book_id;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION public.compute_series_search_document(p_series_id text)
RETURNS tsvector
LANGUAGE sql STABLE
AS $$
    SELECT to_tsvector('simple',
        COALESCE(sm.title, '') || ' ' || COALESCE(sm.summary, '') || ' ' ||
        COALESCE(s.name, '') || ' ' || COALESCE((
            SELECT string_agg(bmaa.name, ' ' ORDER BY bmaa.name, bmaa.role)
            FROM public.book_metadata_aggregation_author AS bmaa
            WHERE bmaa.series_id = s.id
        ), ''))
    FROM public.series AS s
    LEFT JOIN public.series_metadata AS sm ON sm.series_id = s.id
    WHERE s.id = p_series_id;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION public.search_documents_active()
RETURNS boolean
LANGUAGE sql STABLE
AS $$
    SELECT EXISTS (SELECT 1 FROM public.search_document_activation);
$$;
-- +goose StatementEnd

-- Lock the document row before calculating it in a later statement. A waiter
-- must read source rows after the previous writer commits at READ COMMITTED.
-- +goose StatementBegin
CREATE FUNCTION public.refresh_book_search_document(p_book_id text)
RETURNS void
LANGUAGE plpgsql
AS $$
DECLARE
    fresh_document tsvector;
BEGIN
    PERFORM 1 FROM public.book_search_document WHERE book_id = p_book_id FOR UPDATE;
    IF NOT FOUND THEN
        IF public.search_documents_active() AND
           EXISTS (SELECT 1 FROM public.book WHERE id = p_book_id) THEN
            RAISE EXCEPTION 'missing search document for book %', p_book_id;
        END IF;
        RETURN;
    END IF;

    SELECT public.compute_book_search_document(p_book_id) INTO fresh_document;
    IF fresh_document IS NULL THEN
        RAISE EXCEPTION 'cannot compute search document for book %', p_book_id;
    END IF;
    UPDATE public.book_search_document
    SET document = fresh_document
    WHERE book_id = p_book_id AND document IS DISTINCT FROM fresh_document;
END;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION public.refresh_series_search_document(p_series_id text)
RETURNS void
LANGUAGE plpgsql
AS $$
DECLARE
    fresh_document tsvector;
BEGIN
    PERFORM 1 FROM public.series_search_document WHERE series_id = p_series_id FOR UPDATE;
    IF NOT FOUND THEN
        IF public.search_documents_active() AND
           EXISTS (SELECT 1 FROM public.series WHERE id = p_series_id) THEN
            RAISE EXCEPTION 'missing search document for series %', p_series_id;
        END IF;
        RETURN;
    END IF;

    SELECT public.compute_series_search_document(p_series_id) INTO fresh_document;
    IF fresh_document IS NULL THEN
        RAISE EXCEPTION 'cannot compute search document for series %', p_series_id;
    END IF;
    UPDATE public.series_search_document
    SET document = fresh_document
    WHERE series_id = p_series_id AND document IS DISTINCT FROM fresh_document;
END;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION public.search_book_source_changed()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF TG_OP = 'INSERT' THEN
        INSERT INTO public.book_search_document(book_id, document)
        VALUES (NEW.id, public.compute_book_search_document(NEW.id));
    ELSIF OLD.name IS DISTINCT FROM NEW.name THEN
        PERFORM public.refresh_book_search_document(NEW.id);
    END IF;
    RETURN NULL;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER search_book_source
AFTER INSERT OR UPDATE ON public.book
FOR EACH ROW EXECUTE FUNCTION public.search_book_source_changed();

-- +goose StatementBegin
CREATE FUNCTION public.search_series_source_changed()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF TG_OP = 'INSERT' THEN
        INSERT INTO public.series_search_document(series_id, document)
        VALUES (NEW.id, public.compute_series_search_document(NEW.id));
    ELSIF OLD.name IS DISTINCT FROM NEW.name THEN
        PERFORM public.refresh_series_search_document(NEW.id);
    END IF;
    RETURN NULL;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER search_series_source
AFTER INSERT OR UPDATE ON public.series
FOR EACH ROW EXECUTE FUNCTION public.search_series_source_changed();

-- +goose StatementBegin
CREATE FUNCTION public.search_book_metadata_source_changed()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF TG_OP = 'UPDATE' THEN
        IF ROW(OLD.book_id, OLD.title, OLD.summary, OLD.authors)
           IS NOT DISTINCT FROM ROW(NEW.book_id, NEW.title, NEW.summary, NEW.authors) THEN
            RETURN NULL;
        END IF;
        IF OLD.book_id IS DISTINCT FROM NEW.book_id THEN
            IF OLD.book_id < NEW.book_id THEN
                PERFORM public.refresh_book_search_document(OLD.book_id);
                PERFORM public.refresh_book_search_document(NEW.book_id);
            ELSE
                PERFORM public.refresh_book_search_document(NEW.book_id);
                PERFORM public.refresh_book_search_document(OLD.book_id);
            END IF;
            RETURN NULL;
        END IF;
    END IF;

    IF TG_OP = 'DELETE' THEN
        PERFORM public.refresh_book_search_document(OLD.book_id);
    ELSE
        PERFORM public.refresh_book_search_document(NEW.book_id);
    END IF;
    RETURN NULL;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER search_book_metadata_source
AFTER INSERT OR UPDATE OR DELETE ON public.book_metadata
FOR EACH ROW EXECUTE FUNCTION public.search_book_metadata_source_changed();

-- +goose StatementBegin
CREATE FUNCTION public.search_series_metadata_source_changed()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF TG_OP = 'UPDATE' THEN
        IF ROW(OLD.series_id, OLD.title, OLD.summary)
           IS NOT DISTINCT FROM ROW(NEW.series_id, NEW.title, NEW.summary) THEN
            RETURN NULL;
        END IF;
        IF OLD.series_id IS DISTINCT FROM NEW.series_id THEN
            IF OLD.series_id < NEW.series_id THEN
                PERFORM public.refresh_series_search_document(OLD.series_id);
                PERFORM public.refresh_series_search_document(NEW.series_id);
            ELSE
                PERFORM public.refresh_series_search_document(NEW.series_id);
                PERFORM public.refresh_series_search_document(OLD.series_id);
            END IF;
            RETURN NULL;
        END IF;
    END IF;

    IF TG_OP = 'DELETE' THEN
        PERFORM public.refresh_series_search_document(OLD.series_id);
    ELSE
        PERFORM public.refresh_series_search_document(NEW.series_id);
    END IF;
    RETURN NULL;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER search_series_metadata_source
AFTER INSERT OR UPDATE OR DELETE ON public.series_metadata
FOR EACH ROW EXECUTE FUNCTION public.search_series_metadata_source_changed();

-- +goose StatementBegin
CREATE FUNCTION public.search_series_author_source_changed()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF TG_OP = 'UPDATE' THEN
        IF ROW(OLD.series_id, OLD.name) IS NOT DISTINCT FROM ROW(NEW.series_id, NEW.name) THEN
            RETURN NULL;
        END IF;
        IF OLD.series_id IS DISTINCT FROM NEW.series_id THEN
            IF OLD.series_id < NEW.series_id THEN
                PERFORM public.refresh_series_search_document(OLD.series_id);
                PERFORM public.refresh_series_search_document(NEW.series_id);
            ELSE
                PERFORM public.refresh_series_search_document(NEW.series_id);
                PERFORM public.refresh_series_search_document(OLD.series_id);
            END IF;
            RETURN NULL;
        END IF;
    END IF;

    IF TG_OP = 'DELETE' THEN
        PERFORM public.refresh_series_search_document(OLD.series_id);
    ELSE
        PERFORM public.refresh_series_search_document(NEW.series_id);
    END IF;
    RETURN NULL;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER search_series_author_source
AFTER INSERT OR UPDATE OR DELETE ON public.book_metadata_aggregation_author
FOR EACH ROW EXECUTE FUNCTION public.search_series_author_source_changed();

-- +goose Down
-- The baseline is not reversible in place; drop and recreate the database instead.
-- +goose StatementBegin
DO $$
BEGIN
    RAISE EXCEPTION 'baseline migration 00001 cannot be rolled back; recreate the database';
END;
$$;
-- +goose StatementEnd
