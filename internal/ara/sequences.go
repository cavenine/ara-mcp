// Copyright (c) 2026 OpenAstro Contributors
// SPDX-License-Identifier: AGPL-3.0-or-later

package ara

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"
)

// SequenceTemplate is a listed Ara template with its opaque body preserved.
type SequenceTemplate struct {
	Name        string         `json:"name"`
	Category    string         `json:"category"`
	Description string         `json:"description,omitempty"`
	IsBuiltIn   bool           `json:"is_built_in"`
	Body        jsontext.Value `json:"body"`
}

// SequenceValidation is Ara's structural sequence-body validation result.
type SequenceValidation struct {
	Valid  bool   `json:"valid"`
	Reason string `json:"reason,omitempty"`
}

// SequenceCreate is the request body for saving a new sequence.
type SequenceCreate struct {
	Name           string         `json:"name"`
	Description    *string        `json:"description,omitempty"`
	TemplateOrigin *string        `json:"template_origin,omitempty"`
	Body           jsontext.Value `json:"body"`
}

// SequenceUpdate is a partial request body for editing a saved sequence.
type SequenceUpdate struct {
	Name        *string         `json:"name,omitempty"`
	Description *string         `json:"description,omitempty"`
	Body        *jsontext.Value `json:"body,omitempty"`
}

// TemplateInstantiation requests that Ara instantiate and save a template.
type TemplateInstantiation struct {
	NewSequenceName string         `json:"new_sequence_name"`
	Parameters      jsontext.Value `json:"parameters,omitempty"`
}

// GetSequenceWithRequestID reads one saved sequence and preserves its opaque body.
func (c *Client) GetSequenceWithRequestID(ctx context.Context, id, requestID string) (jsontext.Value, Result, error) {
	var response jsontext.Value
	result, err := c.do(ctx, request{
		Method: http.MethodGet, Route: "/sequences/{id}",
		PathParams: map[string]string{"id": id}, RequestID: requestID,
	}, &response)
	return response, result, err
}

// GetSequenceStateWithRequestID reads Ara's current in-memory run state.
func (c *Client) GetSequenceStateWithRequestID(ctx context.Context, id, requestID string) (jsontext.Value, Result, error) {
	var response jsontext.Value
	result, err := c.do(ctx, request{
		Method: http.MethodGet, Route: "/sequences/{id}/state",
		PathParams: map[string]string{"id": id}, RequestID: requestID,
	}, &response)
	return response, result, err
}

// DeleteSequenceWithRequestID deletes a saved sequence after its run is terminal.
func (c *Client) DeleteSequenceWithRequestID(ctx context.Context, id, requestID string) (Result, error) {
	return c.do(ctx, request{
		Method: http.MethodDelete, Route: "/sequences/{id}",
		PathParams: map[string]string{"id": id}, RequestID: requestID,
	}, nil)
}

// StartSequenceWithRequestID starts Ara execution with the only verified request
// options. The 202 response is acceptance, not completion.
func (c *Client) StartSequenceWithRequestID(ctx context.Context, id, requestID string) (Result, error) {
	body, err := json.Marshal(struct {
		DryRun                      bool `json:"dry_run"`
		StartFromInstructionIndex   *int `json:"start_from_instruction_index"`
		ContinueOnRecoverableErrors bool `json:"continue_on_recoverable_errors"`
	}{})
	if err != nil {
		return Result{Outcome: OutcomeFailed}, fmt.Errorf("encode Ara sequence start request: %w", err)
	}
	return c.do(ctx, request{
		Method: http.MethodPost, Route: "/sequences/{id}/start",
		PathParams: map[string]string{"id": id}, Body: body, RequestID: requestID,
	}, nil)
}

// PauseSequenceWithRequestID asks Ara to pause the identified sequence run.
func (c *Client) PauseSequenceWithRequestID(ctx context.Context, id, requestID string) (Result, error) {
	return c.sequenceRunControl(ctx, id, "pause", requestID)
}

// ResumeSequenceWithRequestID asks Ara to resume the identified sequence run
// using Ara's defaults; no unverified resume options are exposed.
func (c *Client) ResumeSequenceWithRequestID(ctx context.Context, id, requestID string) (Result, error) {
	body, err := json.Marshal(struct {
		Recenter bool `json:"recenter"`
		Refocus  bool `json:"refocus"`
	}{})
	if err != nil {
		return Result{Outcome: OutcomeFailed}, fmt.Errorf("encode Ara sequence resume request: %w", err)
	}
	return c.do(ctx, request{
		Method: http.MethodPost, Route: "/sequences/{id}/resume",
		PathParams: map[string]string{"id": id}, Body: body, RequestID: requestID,
	}, nil)
}

// StopSequenceWithRequestID asks Ara to stop the identified sequence run.
func (c *Client) StopSequenceWithRequestID(ctx context.Context, id, requestID string) (Result, error) {
	return c.sequenceRunControl(ctx, id, "stop", requestID)
}

// AbortSequenceWithRequestID asks Ara to abort the identified sequence run.
func (c *Client) AbortSequenceWithRequestID(ctx context.Context, id, requestID string) (Result, error) {
	return c.sequenceRunControl(ctx, id, "abort", requestID)
}

func (c *Client) sequenceRunControl(ctx context.Context, id, action, requestID string) (Result, error) {
	return c.do(ctx, request{
		Method: http.MethodPost, Route: "/sequences/{id}/" + action,
		PathParams: map[string]string{"id": id}, RequestID: requestID,
	}, nil)
}

// ListSequenceTemplatesWithRequestID lists Ara's sequence templates.
func (c *Client) ListSequenceTemplatesWithRequestID(ctx context.Context, requestID string) ([]SequenceTemplate, Result, error) {
	var response []SequenceTemplate
	result, err := c.do(ctx, request{Method: http.MethodGet, Route: "/sequences/templates", RequestID: requestID}, &response)
	return response, result, err
}

// ValidateSequenceWithRequestID asks Ara to structurally validate a raw sequence body.
func (c *Client) ValidateSequenceWithRequestID(ctx context.Context, body jsontext.Value, requestID string) (SequenceValidation, Result, error) {
	requestBody, err := json.Marshal(struct {
		Body jsontext.Value `json:"body"`
	}{body})
	if err != nil {
		return SequenceValidation{}, Result{Outcome: OutcomeFailed}, err
	}
	var response SequenceValidation
	result, err := c.do(ctx, request{Method: http.MethodPost, Route: "/sequences/validate", Body: requestBody, RequestID: requestID}, &response)
	return response, result, err
}

// CreateSequenceWithRequestID saves a sequence, optionally using Ara's create idempotency key.
func (c *Client) CreateSequenceWithRequestID(ctx context.Context, input SequenceCreate, idempotencyKey, requestID string) (jsontext.Value, Result, error) {
	body, err := json.Marshal(input)
	if err != nil {
		return nil, Result{Outcome: OutcomeFailed}, err
	}
	var response jsontext.Value
	result, err := c.do(ctx, request{
		Method: http.MethodPost, Route: "/sequences", Body: body,
		IdempotencyKey: idempotencyKey, RequestID: requestID,
	}, &response)
	return response, result, err
}

// UpdateSequenceWithRequestID applies a partial update to one saved sequence.
func (c *Client) UpdateSequenceWithRequestID(ctx context.Context, id string, input SequenceUpdate, requestID string) (jsontext.Value, Result, error) {
	body, err := json.Marshal(input)
	if err != nil {
		return nil, Result{Outcome: OutcomeFailed}, err
	}
	var response jsontext.Value
	result, err := c.do(ctx, request{
		Method: http.MethodPatch, Route: "/sequences/{id}",
		PathParams: map[string]string{"id": id}, Body: body, RequestID: requestID,
	}, &response)
	return response, result, err
}

// InstantiateSequenceTemplateWithRequestID asks Ara to substitute and save a template.
func (c *Client) InstantiateSequenceTemplateWithRequestID(ctx context.Context, templateName string, input TemplateInstantiation, requestID string) (jsontext.Value, Result, error) {
	body, err := json.Marshal(input)
	if err != nil {
		return nil, Result{Outcome: OutcomeFailed}, err
	}
	var response jsontext.Value
	result, err := c.do(ctx, request{
		Method: http.MethodPost, Route: "/sequences/templates/{name}/instantiate",
		PathParams: map[string]string{"name": templateName}, Body: body, RequestID: requestID,
	}, &response)
	return response, result, err
}

// PauseAfterFrame lets Ara file the current exposure before suspending.
func (c *Client) PauseAfterFrame(ctx context.Context, id, requestID string) (Result, error) {
	return c.do(ctx, request{Method: http.MethodPost, Route: "/sequences/{id}/pause", PathParams: map[string]string{"id": id}, Body: []byte(`{"after_frame":true}`), RequestID: requestID}, nil)
}

// StopAfterFrame requests a stop once the current frame is filed.
func (c *Client) StopAfterFrame(ctx context.Context, id, requestID string) (Result, error) {
	return c.sequenceRunControl(ctx, id, "stop-after-frame", requestID)
}

// SequencePlan reads the live tree or the saved plan before its first run.
func (c *Client) SequencePlan(ctx context.Context, id, requestID string) (jsontext.Value, error) {
	var body jsontext.Value
	_, err := c.do(ctx, request{Method: http.MethodGet, Route: "/sequences/{id}/plan", PathParams: map[string]string{"id": id}, RequestID: requestID}, &body)
	if err != nil {
		return nil, err
	}
	var plan struct {
		SequenceID string           `json:"sequence_id"`
		Targets    []jsontext.Value `json:"targets"`
	}
	if json.Unmarshal(body, &plan) != nil || plan.SequenceID != id || plan.Targets == nil {
		return nil, errors.New("invalid Ara plan")
	}
	return body, nil
}

// SkipTarget requests advancement past the active target.
func (c *Client) SkipTarget(ctx context.Context, id, requestID string) (Result, error) {
	return c.sequenceRunControl(ctx, id, "skip-target", requestID)
}

// RunFieldChange addresses a setting on an Ara sequence node.
type RunFieldChange struct {
	Path   []int32        `json:"path"`
	Target string         `json:"target"`
	Key    string         `json:"key"`
	Value  jsontext.Value `json:"value"`
}

// RunEdit requires a saved revision to guard against concurrent plan changes.
type RunEdit struct {
	Changes         []RunFieldChange `json:"changes,omitempty"`
	BaseModifiedUTC string           `json:"base_modified_utc,omitempty"`
}

// EditRun applies changes to the live tree and persists them through Ara.
func (c *Client) EditRun(ctx context.Context, id string, edit RunEdit, requestID string) (jsontext.Value, Result, error) {
	body, err := json.Marshal(edit)
	if err != nil {
		return nil, Result{Outcome: OutcomeFailed}, err
	}
	var response jsontext.Value
	result, err := c.do(ctx, request{Method: http.MethodPost, Route: "/sequences/{id}/run/fields", PathParams: map[string]string{"id": id}, Body: body, RequestID: requestID}, &response)
	if err != nil {
		return nil, result, err
	}
	var saved struct {
		Body     editedItem `json:"body"`
		Modified time.Time  `json:"modified_utc"`
		ID       string     `json:"id"`
	}
	if result.Status != 200 || json.Unmarshal(response, &saved) != nil || saved.ID != id || saved.Body.Version != "openastroara-sequence-v1" || saved.Body.Type == "" || !saved.Body.matches(edit.Changes) || saved.Modified.IsZero() {
		result.Outcome = OutcomeUnknown
		return nil, result, &RequestError{Class: "decode", Outcome: OutcomeUnknown, cause: errors.New("invalid edited sequence receipt")}
	}
	return response, result, nil
}

// Project only live-editable settings. Ara adds serializer metadata to Binning.
type editedItem struct {
	Version string `json:"schemaVersion"`
	Type    string `json:"$type"`
	Items   struct {
		Values []editedItem `json:"$values"`
	} `json:"Items"`
	ExposureTime *float64
	Gain, Offset *int
	Binning      *struct{ X, Y int }
	ImageType    *string
}

func (root *editedItem) matches(changes []RunFieldChange) bool {
	for i, change := range changes {
		// Only the last write to a setting is visible in the saved tree.
		if slices.ContainsFunc(changes[i+1:], func(other RunFieldChange) bool {
			return other.Key == change.Key && slices.Equal(other.Path, change.Path)
		}) {
			continue
		}
		item := root
		for _, index := range change.Path {
			if index < 0 || int(index) >= len(item.Items.Values) {
				return false
			}
			item = &item.Items.Values[index]
		}
		if item.Type == "" || !item.matchesField(change) {
			return false
		}
	}
	return true
}

func (item *editedItem) matchesField(change RunFieldChange) bool {
	switch change.Key {
	case "ExposureTime":
		return matchesSetting(item.ExposureTime, change.Value)
	case "Gain":
		return matchesSetting(item.Gain, change.Value)
	case "Offset":
		return matchesSetting(item.Offset, change.Value)
	case "Binning":
		return matchesSetting(item.Binning, change.Value)
	case "ImageType":
		return matchesSetting(item.ImageType, change.Value)
	}
	return false
}

func matchesSetting[T comparable](saved *T, raw jsontext.Value) bool {
	var want T
	return saved != nil && json.Unmarshal(raw, &want) == nil && *saved == want
}
