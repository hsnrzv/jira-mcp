package jira

import (
	"context"
	"fmt"
	"net/url"
	"strings"
)

func (c *Client) checkWriteProject(key string) error {
	if !c.cfg.EnableWriteTools {
		return ErrWriteDisabled
	}
	if !c.cfg.IsProjectAllowed(key) {
		return fmt.Errorf("project %s is not in the allowed project list", strings.ToUpper(key))
	}
	return nil
}

func (c *Client) checkWriteIssue(issueKey string) error {
	if !c.cfg.EnableWriteTools {
		return ErrWriteDisabled
	}
	p, err := projectOfIssueKey(issueKey)
	if err != nil {
		return err
	}
	return c.checkWriteProject(p)
}

func (c *Client) CreateIssue(ctx context.Context, req CreateIssueRequest) (*CreateIssueResponse, error) {
	if err := c.checkWriteProject(req.Fields.Project.Key); err != nil {
		return nil, err
	}
	var body any = req
	if req.Fields.EpicKey != "" {
		epic, err := c.checkEpicKey(req.Fields.EpicKey)
		if err != nil {
			return nil, err
		}
		field, err := c.epicLinkFieldID(ctx)
		if err != nil {
			return nil, err
		}
		fields, err := withCustomField(req.Fields, field, epic)
		if err != nil {
			return nil, err
		}
		body = map[string]any{"fields": fields}
	}
	var out CreateIssueResponse
	if err := c.doWrite(ctx, "POST", "/rest/api/2/issue", body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) UpdateIssue(ctx context.Context, issueKey string, req UpdateIssueRequest) error {
	if err := c.checkWriteIssue(issueKey); err != nil {
		return err
	}
	if req.EpicKey != nil {
		var epic any // nil clears the Epic Link
		if strings.TrimSpace(*req.EpicKey) != "" {
			key, err := c.checkEpicKey(*req.EpicKey)
			if err != nil {
				return err
			}
			epic = key
		}
		field, err := c.epicLinkFieldID(ctx)
		if err != nil {
			return err
		}
		fields := make(map[string]any, len(req.Fields)+1)
		for k, v := range req.Fields {
			fields[k] = v
		}
		fields[field] = epic
		req.Fields = fields
	}
	return c.doWrite(ctx, "PUT", "/rest/api/2/issue/"+url.PathEscape(strings.TrimSpace(issueKey)), req, nil)
}

func (c *Client) AddComment(ctx context.Context, issueKey, body string) (*Comment, error) {
	if err := c.checkWriteIssue(issueKey); err != nil {
		return nil, err
	}
	var out Comment
	path := "/rest/api/2/issue/" + url.PathEscape(strings.TrimSpace(issueKey)) + "/comment"
	if err := c.doWrite(ctx, "POST", path, AddCommentRequest{Body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) TransitionIssue(ctx context.Context, issueKey, transitionID, comment string) error {
	if err := c.checkWriteIssue(issueKey); err != nil {
		return err
	}
	req := TransitionIssueRequest{Transition: TransitionRef{ID: transitionID}}
	if comment != "" {
		req.Update = map[string][]CommentAdd{"comment": {{Add: CommentBody{Body: comment}}}}
	}
	path := "/rest/api/2/issue/" + url.PathEscape(strings.TrimSpace(issueKey)) + "/transitions"
	return c.doWrite(ctx, "POST", path, req, nil)
}
