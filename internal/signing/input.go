package signing

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// SignerInput is a signer of a draft. The Position is 1, 2, 3 for signers one after another and
// 1, 1, 1 for signers at the same time. Without positions they sign in the order of the list.
type SignerInput struct {
	RoleID   string `json:"role_id" validate:"required"`
	Name     string `json:"name"`
	Email    string `json:"email" validate:"omitempty,email"`
	Phone    string `json:"phone"`
	Delivery string `json:"delivery" validate:"oneof=email link"`
	Position int    `json:"position"`
}

// CreateInput is a whole draft. It has a TemplateID or a Form, and not both.
type CreateInput struct {
	ID         string // chosen by the client, so that a repeated request makes no second document
	TemplateID string
	Form       *docform.Form
	Title      string // of the template or the form if empty
	Message    string
	Locale     string // of the organization if empty
	ExpiresAt  *time.Time
	NoDeadline bool // with a nil ExpiresAt: none, and not the default of the organization
	// ReminderDays are the days after an invitation for a reminder, empty for none. A new document
	// with nil takes those of the organization.
	ReminderDays []int
	Signers      []SignerInput `validate:"dive"`
	Send         bool          // send it at once; if that is refused, nothing is stored
	// Values is where the signing page starts, see docform.Form.Prefill. The document keeps them in a form of
	// its own, so a later change of the template does not matter to it.
	Values map[string]any

	// CopiedFrom is the template that Form was copied from, for CreateIn. The caller has checked that it is
	// of the organization.
	CopiedFrom string

	// What a program keeps with its document.
	ExternalID string         `validate:"max=255"`
	Metadata   map[string]any // at most maxMetadata bytes of JSON
}

// maxMetadata is the longest metadata of a document in bytes of JSON.
const maxMetadata = 16 << 10

func checkMetadata(metadata map[string]any) error {
	if data, err := json.Marshal(metadata); err != nil || len(data) > maxMetadata {
		return fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("metadata is larger than %d KB", maxMetadata>>10))
	}
	return nil
}

var errNoTitle = fiber.NewError(fiber.StatusBadRequest, "Title is required")

// checkInput trims the input and checks what of it does not depend on the form.
func checkInput(in *CreateInput) (signers []Signer, reminderDays []int, err error) {
	in.trim()
	if err := webutil.ValidateStruct(*in); err != nil {
		return nil, nil, fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	if signers, err = newSigners(in.Signers); err != nil {
		return nil, nil, err
	}
	if err := checkMetadata(in.Metadata); err != nil {
		return nil, nil, err
	}
	reminderDays, err = checkReminderDays(in.ReminderDays)
	return signers, reminderDays, err
}

// CheckBeforePages refuses what is wrong in the input of a document from files whatever its pages are,
// so that it can be told before the work on the files. The form of such a document has no title.
func CheckBeforePages(in CreateInput) error {
	if _, _, err := checkInput(&in); err != nil {
		return err
	}
	if in.Title == "" {
		return errNoTitle
	}
	return nil
}

func (in *CreateInput) trim() {
	in.Signers = slices.Clone(in.Signers) // the list belongs to the caller
	texts := []*string{&in.Title, &in.Message, &in.Locale}
	for i := range in.Signers {
		signer := &in.Signers[i]
		texts = append(texts, &signer.Name, &signer.Email, &signer.Phone)
	}
	for _, text := range texts {
		*text = strings.TrimSpace(*text)
	}
}

// newSigners makes positions without gaps: 10, 20, 20 becomes 1, 2, 2.
func newSigners(inputs []SignerInput) ([]Signer, error) {
	var steps []int // the positions, each once
	roles := map[string]bool{}
	for _, in := range inputs {
		if roles[in.RoleID] {
			return nil, fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("Two signers have the role %q", in.RoleID))
		}
		roles[in.RoleID] = true
		steps = append(steps, in.Position)
	}
	slices.Sort(steps)
	steps = slices.Compact(steps)
	byList := len(steps) == 1 && steps[0] == 0
	if len(steps) > 0 && steps[0] < 1 && !byList {
		return nil, fiber.NewError(fiber.StatusBadRequest, "Give every signer a position from 1, or none of them")
	}

	signers := make([]Signer, len(inputs))
	for i, in := range inputs {
		position := i
		if !byList {
			position, _ = slices.BinarySearch(steps, in.Position)
		}
		signers[i] = Signer{
			RoleID: in.RoleID, Position: position + 1, Name: in.Name, Email: in.Email, Phone: in.Phone,
			Status: SignerWaiting, Delivery: in.Delivery,
		}
	}
	return signers, nil
}
