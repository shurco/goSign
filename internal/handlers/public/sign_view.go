package handlers

import (
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/gosign/internal/docform"
	"github.com/shurco/gosign/internal/files"
	"github.com/shurco/gosign/internal/mail"
	"github.com/shurco/gosign/internal/signing"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// signView is the document as the signer sees it. What signing.View leaves empty is not in the JSON.
type signView struct {
	State     string         `json:"state"` // of the document
	Title     string         `json:"title"`
	Sender    signSender     `json:"sender"`
	Me        signMe         `json:"me"`
	Message   string         `json:"message,omitzero"`
	Locale    string         `json:"locale,omitzero"`
	ExpiresAt *time.Time     `json:"expires_at,omitzero"`
	Timezone  string         `json:"timezone,omitzero"`
	Signers   []signStep     `json:"signers,omitzero"` // all of them, in the order of signing
	Form      *docform.Form  `json:"form,omitzero"`
	Answers   map[string]any `json:"answers,omitzero"` // of the signers before
	Draft     map[string]any `json:"draft,omitzero"`
	Pages     []signPicture  `json:"pages,omitzero"`
	Consent   *signConsent   `json:"consent,omitzero"`
	// MailReady tells that the finished PDF can go to the email of the signer
	MailReady bool `json:"mail_ready,omitzero"`
}

type signSender struct {
	Name         string `json:"name"` // empty if an API key has sent the document
	Organization string `json:"organization"`
}

// signStep is a signer as the others see them.
type signStep struct {
	Name  string `json:"name"`
	State string `json:"state"`
	Me    bool   `json:"me,omitzero"`
}

// signPicture is the picture of a page. Its address holds for one to two hours.
type signPicture struct {
	ID         string  `json:"id"`    // of the page in the form
	Width      float64 `json:"width"` // of the page in points
	Height     float64 `json:"height"`
	PreviewURL string  `json:"preview_url"`
}

// signConsent is the text to agree to in the language of the document, and in all others for a signer who
// reads the page in another one.
type signConsent struct {
	signing.ConsentTexts
	Locale string `json:"locale"`
	Text   string `json:"text"`
}

type signMe struct {
	State      string     `json:"state"`
	ID         string     `json:"id,omitzero"`
	RoleID     string     `json:"role_id,omitzero"`
	Name       string     `json:"name,omitzero"`
	Email      string     `json:"email,omitzero"`
	SignedAt   *time.Time `json:"signed_at,omitzero"`
	DeclinedAt *time.Time `json:"declined_at,omitzero"`
}

// Get returns the document
// @Summary Get the document to sign
// @Description Returns what the signer may see. Before their turn: state, title, sender and me.state. After they have signed, or once the document is closed: also their name and the time. In their turn: everything. Changes nothing, also not the state "invited": the page sends /open.
// @Tags sign
// @Produce json
// @Param token path string true "Token of the link"
// @Success 200 {object} signView
// @Failure 404 {object} map[string]any
// @Router /v1/sign/{token} [get]
func (h *SignHandler) Get(c fiber.Ctx) error {
	view, err := h.view(c)
	if err != nil {
		return err
	}
	me := view.Signer
	answer := signView{
		State: view.Status, Title: view.Title, Sender: signSender{Name: view.SenderName, Organization: view.Sender},
		Me: signMe{
			State: me.Status, ID: me.ID, RoleID: me.RoleID, Name: me.Name, Email: me.Email,
			SignedAt: me.SignedAt, DeclinedAt: me.DeclinedAt,
		},
		Message: view.Message, Locale: view.Locale, ExpiresAt: view.ExpiresAt, Timezone: view.Timezone,
		Form: view.Form, Answers: view.Answers, Draft: view.Draft,
	}
	if me.Email != "" {
		// The same rule as for the message itself: settings that cannot be read now are read again later
		ready, err := mail.Ready(c.Context())
		answer.MailReady = ready || err != nil
	}
	for _, signer := range view.Signers {
		answer.Signers = append(answer.Signers, signStep{Name: signer.Name, State: signer.Status, Me: signer.ID == me.ID})
	}
	if view.Form != nil {
		for _, page := range view.Form.Pages {
			size := view.Pages[page.ID]
			answer.Pages = append(answer.Pages, signPicture{
				ID: page.ID, Width: size.W, Height: size.H, PreviewURL: h.files.URL(page.FileID, files.KindPreview),
			})
		}
	}
	if view.Consent != nil {
		locale := view.Locale
		if view.Consent.Texts[locale] == "" {
			locale = "en"
		}
		answer.Consent = &signConsent{ConsentTexts: *view.Consent, Locale: locale, Text: view.Consent.Texts[locale]}
	}
	return webutil.Response(c, fiber.StatusOK, "document", answer)
}
