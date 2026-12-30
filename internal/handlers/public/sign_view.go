package handlers

import (
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/gosign/internal/docform"
	"github.com/shurco/gosign/internal/signing"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

// signView is the document as the signer sees it. What signing.View leaves empty is not in the JSON.
type signView struct {
	State     string                `json:"state"` // of the document
	Title     string                `json:"title"`
	Sender    signSender            `json:"sender"`
	Me        signMe                `json:"me"`
	Message   string                `json:"message,omitzero"`
	Locale    string                `json:"locale,omitzero"`
	ExpiresAt *time.Time            `json:"expires_at,omitzero"`
	Form      *docform.Form         `json:"form,omitzero"`
	Answers   map[string]any        `json:"answers,omitzero"` // of the signers before
	Draft     map[string]any        `json:"draft,omitzero"`
	Consent   *signing.ConsentTexts `json:"consent,omitzero"`
}

type signSender struct {
	Organization string `json:"organization"`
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
	return webutil.Response(c, fiber.StatusOK, "document", signView{
		State: view.Status, Title: view.Title, Sender: signSender{Organization: view.Sender},
		Me: signMe{
			State: me.Status, ID: me.ID, RoleID: me.RoleID, Name: me.Name, Email: me.Email,
			SignedAt: me.SignedAt, DeclinedAt: me.DeclinedAt,
		},
		Message: view.Message, Locale: view.Locale, ExpiresAt: view.ExpiresAt,
		Form: view.Form, Answers: view.Answers, Draft: view.Draft, Consent: view.Consent,
	})
}
