package uploads

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jonathanmkosar/keystone/internal/tenant"
)

// This file keeps each image upload's bytes at each size a call asked for,
// in upload_variants (migration 20261129T160000_upload_variants.sql), so
// every turn of a chat sends the same bytes and the start of the call
// stays cached at the provider (P9-06, decision 0985). The rows are in the
// tenant's database, encrypted at rest with it, and go with the last
// upload of their bytes by a trigger.

// Variants is a Source that also keeps the images it was asked for at each
// size. Prepare uses it when its Source has it; a Source without it has
// each image shrunk again at every call, to the same bytes.
type Variants interface {
	// Variant returns an upload's image at a size, and false when it has
	// not been made.
	Variant(id string, size ImageSize) (Sized, bool, error)
	// KeepVariant keeps an upload's image at a size. An unreadable one is
	// not kept, so it is tried again at the next call.
	KeepVariant(id string, size ImageSize, v Sized) error
}

func (c chatSource) Variant(id string, size ImageSize) (Sized, bool, error) {
	return GetVariant(c.ctx, c.s, id, size)
}

func (c chatSource) KeepVariant(id string, size ImageSize, v Sized) error {
	return KeepVariant(c.ctx, c.s, id, size, v)
}

// variantKey is the size's part of a variant's key: the edge asked for, 0
// for the original, and the quality it was written at.
func variantKey(size ImageSize) (edge, quality int) {
	return max(size.MaxEdge, 0), size.quality()
}

// GetVariant returns an upload's image at a size from the tenant's store,
// and false when it has not been made. A row kept as original or small has
// no bytes: the stored ones go.
func GetVariant(ctx context.Context, s *tenant.Store, id string, size ImageSize) (Sized, bool, error) {
	edge, quality := variantKey(size)
	var v Sized
	var data []byte
	err := s.DB().QueryRowContext(ctx, `SELECT media_type, width, height, from_width, from_height, kept, data
		FROM upload_variants WHERE hash = ? AND max_edge = ? AND quality = ?`, id, edge, quality).
		Scan(&v.MediaType, &v.Width, &v.Height, &v.FromWidth, &v.FromHeight, &v.Kept, &data)
	if errors.Is(err, sql.ErrNoRows) {
		return Sized{}, false, nil
	}
	if err != nil {
		return Sized{}, false, err
	}
	if v.Kept == "" {
		v.Data = data
	}
	return v, true, nil
}

// KeepVariant keeps an upload's image at a size in the tenant's store. A
// size already kept is left as it is, so two calls that made it at once
// keep one. An unreadable image is not kept.
func KeepVariant(ctx context.Context, s *tenant.Store, id string, size ImageSize, v Sized) error {
	if v.Kept == KeptUnreadable || !IsID(id) {
		return nil
	}
	edge, quality := variantKey(size)
	data := v.Data
	if v.Kept != "" || data == nil {
		data = []byte{}
	}
	_, err := s.DB().ExecContext(ctx, `INSERT OR IGNORE INTO upload_variants(hash, max_edge, quality, media_type, width, height, from_width, from_height, kept, data, created_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, id, edge, quality, v.MediaType, v.Width, v.Height, v.FromWidth, v.FromHeight, v.Kept, data, stamp())
	return err
}

// sizedFor returns an upload's image at a size: from src's variants when it
// keeps them and has made it, and otherwise shrunk now from the stored
// bytes, and kept. data are the bytes to send and media their type. A
// failure to keep a variant only costs the next call the work again.
func sizedFor(src Source, id, media string, size ImageSize) (data []byte, sent Sized, err error) {
	vs, keeps := src.(Variants)
	if keeps {
		if v, ok, err := vs.Variant(id, size); err == nil && ok {
			if v.Data != nil {
				return v.Data, v, nil
			}
			stored, err := src.Bytes(id)
			return stored, v, err
		}
	}
	stored, err := src.Bytes(id)
	if err != nil {
		return nil, Sized{}, err
	}
	v := Shrink(stored, media, size)
	if keeps {
		vs.KeepVariant(id, size, v)
	}
	if v.Data == nil {
		v.MediaType = media
		return stored, v, nil
	}
	return v.Data, v, nil
}
