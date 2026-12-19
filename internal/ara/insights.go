// Copyright (c) 2026 OpenAstro Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ara

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"net/http"
)

// Residuals wraps Ara's latest 20 polar alignment residuals.
type Residuals struct {
	Items []jsontext.Value `json:"items"`
}

func (c *Client) GuideResiduals(ctx context.Context, id string) (Residuals, error) {
	var rows Residuals
	_, err := c.do(ctx, request{Method: http.MethodGet, Route: "/equipment/guider/pa-residuals", RequestID: id}, &rows.Items)
	return rows, err
}

// ResolveTarget can use Ara's remote resolver if the local index misses.
func (c *Client) ResolveTarget(ctx context.Context, name, id string) (jsontext.Value, error) {
	var body jsontext.Value
	_, err := c.do(ctx, request{Method: http.MethodGet, Route: "/targets/resolve", Query: map[string][]string{"name": {name}}, RequestID: id}, &body)
	return body, err
}

// StorageCounts deliberately excludes filesystem paths.
type StorageCounts struct {
	Readable  bool   `json:"readable"`
	Frames    *int   `json:"frames"`
	Newest    string `json:"newest_frame_utc,omitempty"`
	NotCopied *int   `json:"frames_not_copied"`
}

// StorageContents asks Ara for counts on one drive.
func (c *Client) StorageContents(ctx context.Context, uuid, id string) (StorageCounts, error) {
	var counts StorageCounts
	_, err := c.do(ctx, request{Method: http.MethodGet, Route: "/storage/contents", Query: map[string][]string{"uuid": {uuid}}, RequestID: id}, &counts)
	if err == nil && counts.Readable && (counts.Frames == nil || counts.NotCopied == nil || *counts.Frames < 0 || *counts.NotCopied < 0) {
		return StorageCounts{}, &RequestError{Class: "decode", Outcome: OutcomeFailed, cause: errors.New("invalid storage counts")}
	}
	return counts, err
}

// GearIdentity limits identity reads to names and observation times.
type GearIdentity struct {
	Devices map[string]struct {
		Name string `json:"name"`
		Seen string `json:"seen_utc"`
	} `json:"devices"`
}

// EquipmentIdentity reads the last connected equipment per profile slot.
func (c *Client) EquipmentIdentity(ctx context.Context, id string) (GearIdentity, error) {
	var gear GearIdentity
	_, err := c.do(ctx, request{Method: http.MethodGet, Route: "/profile/equipment-identity", RequestID: id}, &gear)
	return gear, err
}

// SolverAdvice is a calculation over profile optics. Ara requires POST with a JSON body.
func (c *Client) SolverAdvice(ctx context.Context, id string) (jsontext.Value, Result, error) {
	return c.rigPost(ctx, "/data-manager/solver-recommendation", id, jsontext.Value("{}"), http.StatusOK)
}

// Album selects non-identifying imaging metadata without local paths or profile IDs.
type Album struct {
	Total  *int         `json:"total_lights"`
	Frames []AlbumFrame `json:"frames"`
}

// AlbumFrame preserves optional pointing and scoring measurements.
type AlbumFrame struct {
	ID       string   `json:"frame_id"`
	Target   string   `json:"target_name"`
	RA       *float64 `json:"ra_deg"`
	Dec      *float64 `json:"dec_deg"`
	Captured string   `json:"captured_utc"`
	Updated  *string  `json:"updated_utc"`
	Exposure float64  `json:"exposure_seconds"`
	Filter   *string  `json:"filter_name"`
	Score    *float64 `json:"composite_score"`
}

// AlbumFrames requires a lower bound because Ara has no page cursor on this route.
func (c *Client) AlbumFrames(ctx context.Context, since, id string) (Album, error) {
	var album Album
	_, err := c.do(ctx, request{Method: http.MethodGet, Route: "/stats/album-frames", Query: map[string][]string{"since": {since}}, RequestID: id, MaxResponseBytes: 512 << 10}, &album)
	if err != nil {
		return Album{}, err
	}
	if len(album.Frames) > 500 {
		return Album{}, errors.New("more than 500 frames, use a later since time")
	}
	if album.Frames == nil || album.Total == nil || *album.Total < len(album.Frames) {
		return Album{}, &RequestError{Class: "decode", Outcome: OutcomeFailed, cause: errors.New("invalid album counts")}
	}
	return album, nil
}
