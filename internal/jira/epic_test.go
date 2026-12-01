package jira

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/hsnrzv/jira-mcp/internal/config"
)

const fieldList = `[{"id":"summary","name":"Summary","custom":false,"schema":{"type":"string"}},
{"id":"customfield_10100","name":"Epic Link","custom":true,"schema":{"type":"any","custom":"com.pyxis.greenhopper.jira:gh-epic-link"}}]`

func strPtr(s string) *string { return &s }

func TestEpicLink(t *testing.T) {
	tests := []struct {
		name       string
		cfgField   string
		fieldsJSON string
		call       func(*Client) error
		wantField  string
		wantValue  any
		wantErr    string
	}{
		{
			name:       "create discovers field",
			fieldsJSON: fieldList,
			call: func(c *Client) error {
				req := CreateIssueRequest{Fields: CreateIssueFields{Project: Project{Key: "PLAT"}, Summary: "s", IssueType: Named{Name: "Task"}, EpicKey: "plat-9"}}
				_, err := c.CreateIssue(context.Background(), req)
				return err
			},
			wantField: "customfield_10100", wantValue: "PLAT-9",
		},
		{
			name:     "create uses configured field",
			cfgField: "customfield_42",
			call: func(c *Client) error {
				req := CreateIssueRequest{Fields: CreateIssueFields{Project: Project{Key: "PLAT"}, EpicKey: "PLAT-9"}}
				_, err := c.CreateIssue(context.Background(), req)
				return err
			},
			wantField: "customfield_42", wantValue: "PLAT-9",
		},
		{
			name:       "update sets epic",
			fieldsJSON: fieldList,
			call: func(c *Client) error {
				return c.UpdateIssue(context.Background(), "PLAT-1", UpdateIssueRequest{Fields: map[string]any{}, EpicKey: strPtr("PLAT-9")})
			},
			wantField: "customfield_10100", wantValue: "PLAT-9",
		},
		{
			name:       "update clears epic",
			fieldsJSON: fieldList,
			call: func(c *Client) error {
				return c.UpdateIssue(context.Background(), "PLAT-1", UpdateIssueRequest{EpicKey: strPtr("")})
			},
			wantField: "customfield_10100", wantValue: nil,
		},
		{
			name:       "field not found",
			fieldsJSON: `[{"id":"summary","schema":{"type":"string"}}]`,
			call: func(c *Client) error {
				req := CreateIssueRequest{Fields: CreateIssueFields{Project: Project{Key: "PLAT"}, EpicKey: "PLAT-9"}}
				_, err := c.CreateIssue(context.Background(), req)
				return err
			},
			wantErr: "JIRA_EPIC_LINK_FIELD",
		},
		{
			name: "epic outside allow-list",
			call: func(c *Client) error {
				req := CreateIssueRequest{Fields: CreateIssueFields{Project: Project{Key: "PLAT"}, EpicKey: "SEC-9"}}
				_, err := c.CreateIssue(context.Background(), req)
				return err
			},
			wantErr: "not in the allowed project list",
		},
		{
			name: "invalid epic key",
			call: func(c *Client) error {
				return c.UpdateIssue(context.Background(), "PLAT-1", UpdateIssueRequest{EpicKey: strPtr("../x")})
			},
			wantErr: "invalid issue key",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var payload map[string]any
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.Method == http.MethodGet && r.URL.Path == "/rest/api/2/field":
					_, _ = w.Write([]byte(tt.fieldsJSON))
				case r.Method == http.MethodPost && r.URL.Path == "/rest/api/2/issue",
					r.Method == http.MethodPut && r.URL.Path == "/rest/api/2/issue/PLAT-1":
					_ = json.NewDecoder(r.Body).Decode(&payload)
					if r.Method == http.MethodPost {
						_, _ = w.Write([]byte(`{"id":"1","key":"PLAT-2"}`))
					} else {
						w.WriteHeader(http.StatusNoContent)
					}
				default:
					t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
				}
			}, func(c *config.Config) {
				c.EnableWriteTools = true
				c.AllowedProjects = []string{"PLAT"}
				c.EpicLinkField = tt.cfgField
			})
			err := tt.call(c)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want %q", err, tt.wantErr)
				}
				if payload != nil {
					t.Error("write must not be sent")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			fields, _ := payload["fields"].(map[string]any)
			got, ok := fields[tt.wantField]
			if !ok || got != tt.wantValue {
				t.Errorf("fields = %v, want %s=%v", fields, tt.wantField, tt.wantValue)
			}
		})
	}
}

func TestEpicLinkFieldCached(t *testing.T) {
	calls := 0
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		_, _ = w.Write([]byte(fieldList))
	}, nil)
	for i := 0; i < 3; i++ {
		if f, err := c.epicLinkFieldID(context.Background()); err != nil || f != "customfield_10100" {
			t.Fatalf("%q %v", f, err)
		}
	}
	if calls != 1 {
		t.Errorf("field list fetched %d times", calls)
	}
}
