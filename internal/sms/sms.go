// Package sms sends text messages with Twilio.
package sms

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/utils"
)

const maxAnswer = 64 << 10

// client reaches one public address that is written below, so it needs no guard against private
// networks, and it can use the proxy of the environment.
var client = &http.Client{Timeout: 30 * time.Second}

// badNumbers are the codes of Twilio for a recipient who can never get the message: not a phone
// number, not a mobile one, or somebody who has answered STOP.
var badNumbers = []int{21211, 21614, 21610}

// ErrNotConfigured means that SMS is off or that a field of the settings is empty.
var ErrNotConfigured = errors.New("sms: not configured")

// Config is an account of Twilio and the number of the sender.
type Config struct {
	Enabled    bool
	AccountSID string
	AuthToken  string
	FromNumber string
}

// Error is a refusal of Twilio. Its text is for logs and has no words of the answer: they can
// quote the message, and the message has a link that lets people in.
type Error struct {
	Status, Code int
	// Answer is what Twilio said. It is only for the administrator who tests the settings.
	Answer string
	// Permanent means that another attempt gives the same result. A fault of the settings is not
	// permanent: each attempt reads them again.
	Permanent bool
}

func (e *Error) Error() string {
	return fmt.Sprintf("sms: twilio answered %d with the code %d", e.Status, e.Code)
}

// load reads the settings for every message: another process may have changed them. If the token
// cannot be read, the other fields come together with queries.ErrSecretUnreadable.
func load(ctx context.Context) (Config, error) {
	setting, err := queries.DB.GetGlobalSetting(ctx, "sms")
	if errors.Is(err, pgx.ErrNoRows) {
		return Config{}, nil
	}
	if err != nil {
		err = fmt.Errorf("sms: %w", err)
	}
	return Config{
		Enabled:    utils.GetBoolFromMap(setting, "twilio_enabled", false),
		AccountSID: utils.GetStringFromMap(setting, "twilio_account_sid", ""),
		AuthToken:  utils.GetStringFromMap(setting, "twilio_auth_token", ""),
		FromNumber: utils.GetStringFromMap(setting, "twilio_from_number", ""),
	}, err
}

// Ready tells whether messages can be sent. An error means that nobody knows: the settings could
// not be read. For the token of an account that is in use it is queries.ErrSecretUnreadable.
func Ready(ctx context.Context) (bool, error) {
	config, err := load(ctx)
	if errors.Is(err, queries.ErrSecretUnreadable) && !config.Enabled {
		return false, nil
	}
	return err == nil && config.complete(), err
}

func (c Config) complete() bool {
	return c.Enabled && c.AccountSID != "" && c.AuthToken != "" && c.FromNumber != ""
}

// Send gives the message to Twilio with the saved settings. It gives ErrNotConfigured, an *Error
// if Twilio refuses the message, or the error of the connection.
func Send(ctx context.Context, to, text string) error {
	config, err := load(ctx)
	if err != nil {
		return err
	}
	if !config.complete() {
		return ErrNotConfigured
	}

	form := url.Values{"From": {config.FromNumber}, "To": {to}, "Body": {text}}
	address := "https://api.twilio.com/2010-04-01/Accounts/" + url.PathEscape(config.AccountSID) + "/Messages.json"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("sms: %w", err)
	}
	req.SetBasicAuth(config.AccountSID, config.AuthToken)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := client.Do(req)
	if failure, ok := errors.AsType[*url.Error](err); ok {
		err = failure.Err // without the address, which has the account
	}
	if err != nil {
		return fmt.Errorf("sms: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode/100 == 2 {
		return nil
	}

	var answer struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, maxAnswer)).Decode(&answer) // a proxy answers without JSON
	return &Error{
		Status: resp.StatusCode, Code: answer.Code,
		Answer:    cmp.Or(answer.Message, http.StatusText(resp.StatusCode)),
		Permanent: slices.Contains(badNumbers, answer.Code),
	}
}
