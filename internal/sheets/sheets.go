package sheets

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"google.golang.org/api/option"
	sheetsapi "google.golang.org/api/sheets/v4"
)

type Client struct {
	InventoryID   string
	InventoryName string
	RequestsID    string
	RequestsName  string
	Svc           *sheetsapi.Service
}

func New(ctx context.Context, credsJSON string, invID, invName, reqID, reqName string) (*Client, error) {
	var opts []option.ClientOption

	if b64 := os.Getenv("GOOGLE_CREDENTIALS_JSON_BASE64"); b64 != "" {
		dec, err := base64.StdEncoding.DecodeString(b64)
		if err != nil {
			return nil, fmt.Errorf("decode GOOGLE_CREDENTIALS_JSON_BASE64: %w", err)
		}
		opts = append(opts, option.WithCredentialsJSON(dec))
	} else if credsJSON != "" {
		opts = append(opts, option.WithCredentialsJSON([]byte(credsJSON)))
	} else if path := os.Getenv("GOOGLE_APPLICATION_CREDENTIALS"); path != "" {
		// fallback: ใช้ path ไปที่ไฟล์ JSON (วิธี C)
		opts = append(opts, option.WithCredentialsFile(path))
	} else {
		return nil, fmt.Errorf("no credentials found: set one of GOOGLE_CREDENTIALS_JSON_BASE64, GOOGLE_CREDENTIALS_JSON, or GOOGLE_APPLICATION_CREDENTIALS")
	}

	svc, err := sheetsapi.NewService(ctx, opts...)
	if err != nil {
		return nil, err
	}

	return &Client{
		InventoryID:   invID,
		InventoryName: invName,
		RequestsID:    reqID,
		RequestsName:  reqName,
		Svc:           svc,
	}, nil
}

func (c *Client) ReadAll(ctx context.Context, spreadsheetID, sheetName string) ([][]string, error) {
	resp, err := c.Svc.Spreadsheets.Values.Get(spreadsheetID, sheetName+"!A:ZZ").Context(ctx).Do()
	if err != nil {
		return nil, err
	}
	rows := make([][]string, 0, len(resp.Values))
	for _, r := range resp.Values {
		row := make([]string, len(r))
		for i, v := range r {
			row[i] = toString(v)
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func (c *Client) UpdateCell(ctx context.Context, spreadsheetID, sheetName string, row, col int, value string) error {
	// row/col เป็น 1-based index
	rangeA1 := fmt.Sprintf("%s!%s%d", sheetName, colToLetters(col), row)
	req := &sheetsapi.BatchUpdateValuesRequest{
		Data: []*sheetsapi.ValueRange{
			{
				Range:  rangeA1,
				Values: [][]interface{}{{value}},
			},
		},
		ValueInputOption: "USER_ENTERED",
	}
	_, err := c.Svc.Spreadsheets.Values.BatchUpdate(spreadsheetID, req).Context(ctx).Do()
	return err
}

func (c *Client) AppendRow(ctx context.Context, spreadsheetID, sheetName string, values []interface{}) error {
	rangeA1 := sheetName + "!A:ZZ"
	vr := &sheetsapi.ValueRange{Values: [][]interface{}{values}}
	_, err := c.Svc.Spreadsheets.Values.
		Append(spreadsheetID, rangeA1, vr).
		ValueInputOption("USER_ENTERED").
		InsertDataOption("INSERT_ROWS").
		Context(ctx).
		Do()
	return err
}

func toString(v interface{}) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	default:
		b, _ := json.Marshal(t)
		return strings.Trim(string(b), "\"")
	}
}

func colToLetters(col int) string { // 1->A, 27->AA
	res := ""
	for col > 0 {
		col--
		res = string('A'+(col%26)) + res
		col /= 26
	}
	return res
}
