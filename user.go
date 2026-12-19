package fatura

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/ugurkorkmaz/fatura/entity"
)

// GetUser, oturum açmış kullanıcının portal bilgilerini döner.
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

// SaveUser, kullanıcı bilgilerini portala kaydeder.
func (c *Client) SaveUser(ctx context.Context, user *entity.User) error {
	if user == nil {
		return errors.New("fatura: user is required")
	}
	if _, err := c.runCommand(ctx, cmdUserSave, user); err != nil {
		return err
	}
	return nil
}

// LookupRecipient, verilen VKN/TCKN için portalda kayıtlı alıcı bilgilerini
// sorgular. Portal kayıt bulamazsa alanları boş bir RecipientInfo döner.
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

// decodeData, dispatch yanıtındaki data alanını hedef tipe çözer.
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
