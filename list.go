package fatura

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/ugurkorkmaz/fatura/entity"
	"github.com/ugurkorkmaz/fatura/entity/enum/document"
)

// ListOption customizes document listing requests.
type ListOption func(*listOptions)

type listOptions struct {
	hangiTip     string
	documentType string
}

// WithHangiTip selects the set of documents to list. The default
// HangiTipEArsiv ("5000/30000") returns only interactive invoices;
// HangiTipBuyuk ("Buyuk") is the superset that returns invoices and both
// receipt types together.
func WithHangiTip(hangiTip string) ListOption {
	return func(o *listOptions) {
		if hangiTip != "" {
			o.hangiTip = hangiTip
		}
	}
}

// WithDocumentType filters the returned rows by the portal's document type.
// It is especially useful for separating receipts in a HangiTipBuyuk list.
func WithDocumentType(docType document.Type) ListOption {
	return func(o *listOptions) {
		if value := docType.String(); value != "" {
			o.documentType = value
		}
	}
}

type draftListPayload struct {
	Baslangic string `json:"baslangic"`
	Bitis     string `json:"bitis"`
	HangiTip  string `json:"hangiTip"`
}

type incomingListPayload struct {
	Baslangic            string `json:"baslangic"`
	Bitis                string `json:"bitis"`
	HourlySearchInterval string `json:"hourlySearchInterval"`
}

// ListDrafts lists draft documents in the given date range. Because the portal
// accepts a range of at most 7 days, the range is automatically split into
// chunks. Dates are compared on a day basis.
func (c *Client) ListDrafts(ctx context.Context, start, end time.Time, opts ...ListOption) ([]entity.Document, error) {
	options := listOptions{hangiTip: HangiTipEArsiv}
	for _, opt := range opts {
		if opt != nil {
			opt(&options)
		}
	}
	cmd := cmdDraftList
	if options.hangiTip == HangiTipBuyuk {
		cmd = cmdDraftListStandard
	}
	s, e, err := normalizeDateRange(start, end)
	if err != nil {
		return nil, err
	}

	documents := make([]entity.Document, 0)
	for cursor := s; !cursor.After(e); {
		chunkEnd := cursor.AddDate(0, 0, 6)
		if chunkEnd.After(e) {
			chunkEnd = e
		}
		payload := draftListPayload{
			Baslangic: cursor.Format("02/01/2006"),
			Bitis:     chunkEnd.Format("02/01/2006"),
			HangiTip:  options.hangiTip,
		}
		data, err := c.runCommand(ctx, cmd, payload)
		if err != nil {
			return nil, err
		}
		items, err := c.decodeDocumentList(cmd, data)
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			if options.documentType != "" && item.DocumentType != options.documentType {
				continue
			}
			documents = append(documents, item)
		}
		cursor = chunkEnd.AddDate(0, 0, 1)
	}
	return documents, nil
}

// ListIncomingDocuments lists documents issued in your name (documents visible
// on the recipient side) in the given date range. The range is automatically
// split into 7-day chunks. The portal expects hourlySearchInterval:"NONE" for
// this command.
func (c *Client) ListIncomingDocuments(ctx context.Context, start, end time.Time, opts ...ListOption) ([]entity.Document, error) {
	options := listOptions{}
	for _, opt := range opts {
		if opt != nil {
			opt(&options)
		}
	}
	s, e, err := normalizeDateRange(start, end)
	if err != nil {
		return nil, err
	}

	documents := make([]entity.Document, 0)
	for cursor := s; !cursor.After(e); {
		chunkEnd := cursor.AddDate(0, 0, 6)
		if chunkEnd.After(e) {
			chunkEnd = e
		}
		payload := incomingListPayload{
			Baslangic:            cursor.Format("02/01/2006"),
			Bitis:                chunkEnd.Format("02/01/2006"),
			HourlySearchInterval: "NONE",
		}
		data, err := c.runCommand(ctx, cmdIncomingList, payload)
		if err != nil {
			return nil, err
		}
		items, err := c.decodeDocumentList(cmdIncomingList, data)
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			if options.documentType != "" && item.DocumentType != options.documentType {
				continue
			}
			documents = append(documents, item)
		}
		cursor = chunkEnd.AddDate(0, 0, 1)
	}
	return documents, nil
}

func normalizeDateRange(start, end time.Time) (time.Time, time.Time, error) {
	if start.IsZero() || end.IsZero() {
		return time.Time{}, time.Time{}, errors.New("fatura: start and end dates are required")
	}
	s := time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, start.Location())
	e := time.Date(end.Year(), end.Month(), end.Day(), 0, 0, 0, 0, end.Location())
	if e.Before(s) {
		return time.Time{}, time.Time{}, errors.New("fatura: end date must not be before start date")
	}
	return s, e, nil
}

func (c *Client) decodeDocumentList(cmd gibCommand, data json.RawMessage) ([]entity.Document, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return []entity.Document{}, nil
	}
	if trimmed[0] == '[' {
		var rows []json.RawMessage
		if err := json.Unmarshal(trimmed, &rows); err != nil {
			return nil, &APIError{
				Op:       cmd.Name,
				Command:  cmd.Name,
				PageName: cmd.Page,
				Body:     truncateText(string(trimmed), 2048),
				Err:      fmt.Errorf("decode document list: %w", err),
			}
		}
		docs := make([]entity.Document, 0, len(rows))
		for _, row := range rows {
			if msg := rowErrorText(row); msg != "" {
				if isSessionErrorText(msg) {
					c.clearToken()
				}
				return nil, commandMessageError(cmd, trimmed, msg)
			}
			var doc entity.Document
			if err := json.Unmarshal(row, &doc); err != nil {
				return nil, &APIError{
					Op:       cmd.Name,
					Command:  cmd.Name,
					PageName: cmd.Page,
					Body:     truncateText(string(row), 2048),
					Err:      fmt.Errorf("decode document: %w", err),
				}
			}
			docs = append(docs, doc)
		}
		return docs, nil
	}
	if trimmed[0] == '"' {
		var inner string
		if err := json.Unmarshal(trimmed, &inner); err == nil {
			return c.decodeDocumentList(cmd, json.RawMessage(inner))
		}
	}
	if trimmed[0] == '{' {
		var wrapper struct {
			Content json.RawMessage `json:"content"`
			List    json.RawMessage `json:"list"`
			Items   json.RawMessage `json:"items"`
		}
		if err := json.Unmarshal(trimmed, &wrapper); err == nil {
			for _, candidate := range []json.RawMessage{wrapper.Content, wrapper.List, wrapper.Items} {
				if len(bytes.TrimSpace(candidate)) > 0 {
					return c.decodeDocumentList(cmd, candidate)
				}
			}
		}
	}
	return nil, &APIError{
		Op:       cmd.Name,
		Command:  cmd.Name,
		PageName: cmd.Page,
		Message:  "unexpected document list response",
		Body:     truncateText(string(trimmed), 2048),
	}
}
