package api

import (
	"bytes"
	"cmp"
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/internal/middleware"
	"github.com/shurco/firmisto/internal/pdfimport"
	"github.com/shurco/firmisto/internal/signing"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

const maxFiles = 10 // of one document or template

// fieldTypes are the types of fields[]: the other ones need options or cells, which a field there has not.
var fieldTypes = []string{
	docform.TypeText, docform.TypeNumber, docform.TypeSignature, docform.TypeInitials, docform.TypeDate,
	docform.TypeImage, docform.TypeFile, docform.TypeCheckbox, docform.TypeStamp, docform.TypePhone,
}

// documentRequest is a whole draft. signing checks it.
type documentRequest struct {
	TemplateID string        `json:"template_id"`
	Form       *docform.Form `json:"form"` // instead of a template
	Title      string        `json:"title"`
	Message    string        `json:"message"`
	Locale     string        `json:"locale"`
	ExpiresAt  *time.Time    `json:"expires_at"`
	// ReminderDays are the days after an invitation for a reminder, [] for none.
	ReminderDays []int                 `json:"reminder_days"`
	Signers      []signing.SignerInput `json:"signers"`
	// What a program keeps with its document. metadata replaces what was there.
	ExternalID string           `json:"external_id"`
	Metadata   signing.Metadata `json:"metadata"`
}

func (r documentRequest) input() signing.CreateInput {
	return signing.CreateInput{
		TemplateID: r.TemplateID, Form: r.Form, Title: r.Title, Message: r.Message, Locale: r.Locale, ExpiresAt: r.ExpiresAt,
		ReminderDays: r.ReminderDays, Signers: r.Signers, ExternalID: r.ExternalID, Metadata: r.Metadata,
	}
}

// patchOf puts the body of a request over a draft. What the body does not name stays, null clears it,
// and a list of signers replaces the old one.
func patchOf(draft *signing.Document, body []byte) (signing.CreateInput, error) {
	// The own form is not here, or a new one would be mixed with it.
	request := documentRequest{
		TemplateID: draft.TemplateID, Title: draft.Title, Message: draft.Message, Locale: draft.Locale, ExpiresAt: draft.ExpiresAt,
		ReminderDays: draft.ReminderDays, ExternalID: draft.ExternalID, Metadata: draft.Metadata,
	}
	for _, s := range draft.Signers {
		request.Signers = append(request.Signers, signing.SignerInput{
			RoleID: s.RoleID, Name: s.Name, Email: s.Email, Phone: s.Phone, Delivery: s.Delivery, Position: s.Position,
		})
	}
	// Version 2, because version 1 ignores null for a text and mixes new signers with the old ones.
	if err := jsonv2.Unmarshal(body, &request); err != nil {
		return signing.CreateInput{}, fiber.NewError(fiber.StatusBadRequest, "Invalid request body")
	}

	switch {
	case request.Form != nil && request.TemplateID == draft.TemplateID:
		request.TemplateID = "" // the form takes the place of the template
	case request.Form == nil && request.TemplateID == "":
		request.Form = draft.Form
	}
	return request.input(), nil
}

type createDocumentRequest struct {
	documentRequest
	ID      string         `json:"id"` // a UUID that the client has made, for a request that can be repeated
	Send    bool           `json:"send"`
	Name    string         `json:"name"`    // another name of title
	Signers []createSigner `json:"signers"` // in place of the list of documentRequest

	Files  []requestFile  `json:"files"`  // instead of a template or a form
	Fields []requestField `json:"fields"` // of the files
	Import importRequest  `json:"import"` // what of the files becomes fields

	Values map[string]any `json:"values"` // by the id or the name of a field

	noDeadline bool // expires_at is null
}

// createSigner is a signer of a new document, who can also be told with role and order.
type createSigner struct {
	signing.SignerInput
	Role  string `json:"role"`  // another name of role_id
	Order int    `json:"order"` // another name of position
}

type requestFile struct {
	ContentBase64 []byte `json:"content_base64" swaggertype:"string" format:"base64"`
}

// importRequest says what of the files of a request becomes fields. Both do without being named.
type importRequest struct {
	Form *bool `json:"form,omitempty"` // the fields of PDF forms
	Tags *bool `json:"tags,omitempty"` // the tags in the text, see docs/TEXT_TAGS.md
}

func (r importRequest) options() pdfimport.Options {
	return pdfimport.Options{Form: r.Form == nil || *r.Form, Tags: r.Tags == nil || *r.Tags}
}

// requestField is a field with one place on a page of the files. The pages of all files count on from 1,
// and the place is in parts 0..1 of the page from its top left corner.
type requestField struct {
	Type     string  `json:"type"`
	Name     string  `json:"name"`
	Signer   string  `json:"signer"` // the role of a signer
	Page     int     `json:"page"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	W        float64 `json:"w"`
	H        float64 `json:"h"`
	Required bool    `json:"required"`
}

// normalize takes the other names of the signers, before their tags are checked.
func (r *createDocumentRequest) normalize() {
	for i := range r.Signers {
		signer := &r.Signers[i]
		signer.RoleID = cmp.Or(signer.RoleID, signer.Role)
		signer.Position = cmp.Or(signer.Position, signer.Order)
	}
}

func (r createDocumentRequest) input() signing.CreateInput {
	in := r.documentRequest.input()
	in.Title = cmp.Or(in.Title, r.Name)
	for _, signer := range r.Signers {
		in.Signers = append(in.Signers, signer.SignerInput)
	}
	in.Values = r.Values
	in.NoDeadline = r.noDeadline
	return in
}

// readCreate reads the request, which is JSON or a form, and the files that it brings. A body without
// expires_at gets the default deadline, and null means none.
func readCreate(c fiber.Ctx) (createDocumentRequest, []pdfimport.Upload, error) {
	var request createDocumentRequest
	// The body writes over this time: null takes the pointer away, and a body without expires_at leaves it zero.
	var unset time.Time
	request.ExpiresAt = &unset

	var uploads []pdfimport.Upload
	var err error
	if len(c.Request().Header.MultipartFormBoundary()) > 0 {
		uploads, err = readForm(c, &request, &request.Files, request.normalize)
	} else {
		uploads, err = readCreateJSON(c, &request)
	}
	switch {
	case request.ExpiresAt == nil:
		request.noDeadline = true
	case request.ExpiresAt.IsZero():
		request.ExpiresAt = nil
	}
	return request, uploads, err
}

// readCreateJSON reads a JSON body, whose files are in files[].content_base64.
func readCreateJSON(c fiber.Ctx, request *createDocumentRequest) ([]pdfimport.Upload, error) {
	if err := checkDocumentBody(c.Body()); err != nil {
		return nil, err
	}
	if err := webutil.BindJSON(c, request, request.normalize); err != nil {
		return nil, err
	}
	return contentUploads(request.Files)
}

// contentUploads are the files of files[].content_base64.
func contentUploads(files []requestFile) ([]pdfimport.Upload, error) {
	var uploads []pdfimport.Upload
	for i, file := range files {
		if len(file.ContentBase64) == 0 {
			return nil, fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("files[%d].content_base64 is required: a file is not taken from an address", i))
		}
		uploads = append(uploads, func() ([]byte, error) { return file.ContentBase64, nil })
	}
	return checkFileCount(uploads)
}

// readForm reads a multipart form: the files are the parts named file, the rest is JSON in data, which is
// read into request. files is where request keeps files[], which a form must not have.
func readForm(c fiber.Ctx, request any, files *[]requestFile, prepare ...func()) ([]pdfimport.Upload, error) {
	form, err := c.MultipartForm()
	if err != nil {
		return nil, fiber.NewError(fiber.StatusBadRequest, "Invalid request body")
	}
	data, err := dataPart(form)
	if err != nil {
		return nil, err
	}
	// The middleware does not look into forms.
	if middleware.BrokenJSON(data) || json.Unmarshal(data, request) != nil {
		return nil, fiber.NewError(fiber.StatusBadRequest, "Invalid request body")
	}
	for _, f := range prepare {
		f()
	}
	if err := webutil.ValidateStruct(request); err != nil {
		return nil, fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	if len(*files) > 0 {
		return nil, fiber.NewError(fiber.StatusBadRequest, "Send the files of a form as its parts named file")
	}

	var uploads []pdfimport.Upload
	for _, header := range form.File["file"] {
		uploads = append(uploads, func() ([]byte, error) { return readFormFile(header) })
	}
	if len(uploads) == 0 {
		return nil, fiber.NewError(fiber.StatusBadRequest, "Send the PDF file as the form field file")
	}
	return checkFileCount(uploads)
}

func checkFileCount(uploads []pdfimport.Upload) ([]pdfimport.Upload, error) {
	if len(uploads) > maxFiles {
		return nil, fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("A request has at most %d files", maxFiles))
	}
	return uploads, nil
}

// dataPart is the part data, sent as a value or as a file.
func dataPart(form *multipart.Form) ([]byte, error) {
	var data []byte
	if values := form.Value["data"]; len(values) > 0 {
		data = []byte(values[0])
	} else if parts := form.File["data"]; len(parts) > 0 {
		if parts[0].Size > maxFormBody {
			return nil, errBodyTooLarge
		}
		return readFormFile(parts[0])
	} else {
		return nil, fiber.NewError(fiber.StatusBadRequest, "Send the request as JSON in the form field data")
	}
	if len(data) > maxFormBody {
		return nil, errBodyTooLarge
	}
	return data, nil
}

// checkDocumentBody is checkFormBody for a request that can carry files: what is not the content of a
// file stays within the limit of a form. It looks before the body is read into memory as a request,
// where millions of small things would take far more than their bytes.
func checkDocumentBody(body []byte) error {
	if len(body) <= maxFormBody {
		return nil
	}
	rest := len(body)
	decoder := jsontext.NewDecoder(bytes.NewBuffer(body)) // a Buffer is read in place, without a copy
	for {
		before := decoder.InputOffset()
		token, err := decoder.ReadToken()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return errBodyTooLarge
		}
		size := int(decoder.InputOffset() - before)
		if token.Kind() != '"' || size < 64<<10 {
			continue
		}
		pointer := string(decoder.StackPointer())
		if strings.HasPrefix(pointer, "/files/") && strings.HasSuffix(pointer, "/content_base64") {
			rest -= size
		}
	}
	if rest > maxFormBody {
		return errBodyTooLarge
	}
	return nil
}
