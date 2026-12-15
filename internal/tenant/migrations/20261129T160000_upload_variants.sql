-- Photo size (P9-06): an image upload's bytes at each size a call asked
-- for, so every turn of a chat sends the same bytes and a provider's prompt
-- cache holds. See docs/architecture/uploads.md. internal/uploads owns this
-- table.

-- One row for each upload's hash at one size: the long edge asked for
-- (0 is the original) and the JPEG quality. data are the bytes sent, and
-- empty when the stored bytes go as they are; kept then says why (original
-- or small). width and height are the size sent, from_width and
-- from_height the size stored, both as the image is seen. An image that
-- could not be read has no row, so it is tried again at the next call.
CREATE TABLE upload_variants (
    hash        TEXT NOT NULL CHECK (length(hash) = 64),
    max_edge    INTEGER NOT NULL CHECK (max_edge >= 0),
    quality     INTEGER NOT NULL,
    media_type  TEXT NOT NULL,
    width       INTEGER NOT NULL,
    height      INTEGER NOT NULL,
    from_width  INTEGER NOT NULL,
    from_height INTEGER NOT NULL,
    kept        TEXT NOT NULL DEFAULT '' CHECK (kept IN ('', 'original', 'small')),
    data        BLOB NOT NULL,
    created_at  TEXT NOT NULL,
    PRIMARY KEY (hash, max_edge, quality)
) STRICT, WITHOUT ROWID;

-- The sizes go with the last upload of their bytes: removed by a person,
-- or with its chat, whose deletion reaches uploads by its cascade.
CREATE TRIGGER upload_variants_go_with_their_upload
AFTER DELETE ON uploads
WHEN NOT EXISTS (SELECT 1 FROM uploads WHERE hash = OLD.hash)
BEGIN
    DELETE FROM upload_variants WHERE hash = OLD.hash;
END;
