package models

import "time"

// EmailTemplate is the text of an email in one language.
type EmailTemplate struct {
	Name      string     `json:"name"`              // base, invitation, ... see internal/mail
	Locale    string     `json:"locale"`            // language code (en, ru, es, fr, de, it, pt)
	Subject   string     `json:"subject,omitempty"` // empty for the frame, and if the built-in one is used
	Content   string     `json:"content"`
	Custom    bool       `json:"custom"`               // written by the organization
	Editable  bool       `json:"editable"`             // the organization can write it
	UpdatedAt *time.Time `json:"updated_at,omitempty"` // of a custom one
}

// EmailTemplateRequest is the text that replaces the built-in one.
type EmailTemplateRequest struct {
	Subject string `json:"subject"`
	Content string `json:"content"`
}
