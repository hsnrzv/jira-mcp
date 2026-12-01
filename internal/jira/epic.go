package jira

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// epicLinkSchema is the custom field type Jira Software uses for "Epic Link" on Data Center.
const epicLinkSchema = "com.pyxis.greenhopper.jira:gh-epic-link"

var errEpicFieldNotFound = errors.New("epic link field not found on this Jira instance (set JIRA_EPIC_LINK_FIELD, e.g. customfield_10014)")

// Field is an entry of GET /rest/api/2/field.
type Field struct {
	ID     string      `json:"id"`
	Name   string      `json:"name"`
	Custom bool        `json:"custom"`
	Schema FieldSchema `json:"schema"`
}

type FieldSchema struct {
	Type   string `json:"type"`
	Custom string `json:"custom,omitempty"`
}

// epicLinkFieldID returns the configured epic link field or discovers it once via the field list.
func (c *Client) epicLinkFieldID(ctx context.Context) (string, error) {
	if c.cfg.EpicLinkField != "" {
		return c.cfg.EpicLinkField, nil
	}
	c.epicMu.Lock()
	defer c.epicMu.Unlock()
	if c.epicField != "" {
		return c.epicField, nil
	}
	var fields []Field
	if err := c.get(ctx, "/rest/api/2/field", nil, &fields); err != nil {
		return "", fmt.Errorf("discover epic link field: %w", err)
	}
	for _, f := range fields {
		if f.Schema.Custom == epicLinkSchema {
			c.epicField = f.ID
			return f.ID, nil
		}
	}
	return "", errEpicFieldNotFound
}

// checkEpicKey validates an epic key and enforces the project allow-list on it.
func (c *Client) checkEpicKey(epicKey string) (string, error) {
	key := strings.ToUpper(strings.TrimSpace(epicKey))
	p, err := projectOfIssueKey(key)
	if err != nil {
		return "", fmt.Errorf("epic: %w", err)
	}
	if !c.cfg.IsProjectAllowed(p) {
		return "", fmt.Errorf("epic project %s is not in the allowed project list", p)
	}
	return key, nil
}

// withCustomField encodes v and adds one extra top-level field to the resulting JSON object.
func withCustomField(v any, field string, value any) (map[string]any, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("encode fields: %w", err)
	}
	m := map[string]any{}
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("encode fields: %w", err)
	}
	m[field] = value
	return m, nil
}
