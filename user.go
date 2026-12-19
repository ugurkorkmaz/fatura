package fatura

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/ugurkorkmaz/fatura/entity"
)

// GetUser returns the portal information of the logged-in user.
func (c *Client) GetUser(ctx context.Context) (*entity.User, error) {
	data, err := c.runCommand(ctx, cmdUserGet, struct{}{})
	if err != nil {
		return nil, err
	}
	var user entity.User
	if err := decodeData("GetUser", cmdUserGet, data, &user); err != nil {
		return nil, err
	}
	return &user, nil
}

// SaveUser saves the complete user information to the portal. The portal
// replaces the stored record with the submitted model; passing a partially
// populated entity.User can clear existing fields. Prefer UpdateUser for
// safe partial updates.
func (c *Client) SaveUser(ctx context.Context, user *entity.User) error {
	if user == nil {
		return errors.New("fatura: user is required")
	}
	if _, err := c.runCommand(ctx, cmdUserSave, user); err != nil {
		return err
	}
	return nil
}

// UpdateUser performs a safe read-merge-write update: it reads the current
// user from the portal, passes a copy to mutate, preserves the read-only
// VknTckn value from the current record, and saves the merged model. Fields
// not touched by mutate keep their portal values; fields explicitly set to an
// empty string are cleared.
func (c *Client) UpdateUser(ctx context.Context, mutate func(*entity.User)) (*entity.User, error) {
	current, err := c.GetUser(ctx)
	if err != nil {
		return nil, err
	}
	merged := *current
	if mutate != nil {
		mutate(&merged)
	}
	// VknTckn is read-only on the portal and must never be overwritten by a
	// merged payload.
	merged.VknTckn = current.VknTckn
	if err := c.SaveUser(ctx, &merged); err != nil {
		return nil, err
	}
	return &merged, nil
}

// LookupRecipient queries the recipient information registered in the portal
// for the given VKN/TCKN. If the portal cannot find a record, it returns a
// RecipientInfo with empty fields.
func (c *Client) LookupRecipient(ctx context.Context, vknTckn string) (*entity.RecipientInfo, error) {
	vknTckn = strings.TrimSpace(vknTckn)
	if vknTckn == "" {
		return nil, errors.New("fatura: vknTckn is required")
	}
	payload := struct {
		VknTckn string `json:"vknTcknn"`
	}{VknTckn: vknTckn}
	data, err := c.runCommand(ctx, cmdRecipientLookup, payload)
	if err != nil {
		return nil, err
	}
	var info entity.RecipientInfo
	if err := decodeData("LookupRecipient", cmdRecipientLookup, data, &info); err != nil {
		return nil, err
	}
	return &info, nil
}

// decodeData decodes the data field in the dispatch response into the target
// type.
func decodeData(op string, cmd gibCommand, data json.RawMessage, out any) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return &APIError{
			Op:       op,
			Command:  cmd.Name,
			PageName: cmd.Page,
			Message:  "portal response did not contain data",
		}
	}
	if err := json.Unmarshal(trimmed, out); err != nil {
		return &APIError{
			Op:       op,
			Command:  cmd.Name,
			PageName: cmd.Page,
			Body:     truncateText(string(trimmed), 2048),
			Err:      err,
		}
	}
	return nil
}
