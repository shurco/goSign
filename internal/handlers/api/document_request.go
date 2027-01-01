package api

import (
	"bytes"
	"cmp"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/gosign/internal/docform"
	"github.com/shurco/gosign/internal/middleware"
	"github.com/shurco/gosign/internal/pdfimport"
	"github.com/shurco/gosign/internal/signing"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

const maxDocumentFiles = 10

// fieldTypes are the types of fields[]: the other ones need options or cells, which a field there has not.
var fieldTypes = []string{
	docform.TypeText, docform.TypeNumber, docform.TypeSignature, docform.TypeInitials, docform.TypeDate,
	docform.TypeImage, docform.TypeFile, docform.TypeCheckbox, docform.TypeStamp, docform.TypePhone,
}

type createDocumentRequest struct {
	documentRequest
	ID      string         `json:"id"` // a UUID that the client has made, for a request that can be repeated
	Send    bool           `json:"send"`
	Name    string         `json:"name"`    // another name of title
	Signers []createSigner `json:"signers"` // in place of the list of documentRequest

	Files  []requestFile  `json:"files"`  // instead of a template or a form
	Fields []requestField `json:"fields"` // of the files

	Values     map[string]any `json:"values"` // by the id or the name of a field
	ExternalID string         `json:"external_id"`
	Metadata   map[string]any `json:"metadata"`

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
	in.Values, in.ExternalID, in.Metadata = r.Values, r.ExternalID, r.Metadata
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
		uploads, err = readCreateForm(c, &request)
	} else {
		uploads, err = readCreateJSON(c, &request)
	}
	switch {
	case request.ExpiresAt == nil:
		request.noDeadline = true
	case request.ExpiresAt.IsZero():
		request.ExpiresAt = nil
	}
	if err == nil && len(uploads) > maxDocumentFiles {
		err = fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("A document has at most %d files", maxDocumentFiles))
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
	var uploads []pdfimport.Upload
	for i, file := range request.Files {
		if len(file.ContentBase64) == 0 {
			return nil, fiber.NewError(fiber.StatusBadRequest, fmt.Sprintf("files[%d].content_base64 is required: a file is not taken from an address", i))
		}
		uploads = append(uploads, func() ([]byte, error) { return file.ContentBase64, nil })
	}
	return uploads, nil
}

// readCreateForm reads a multipart form: the files are the parts named file, the rest is JSON in data.
func readCreateForm(c fiber.Ctx, request *createDocumentRequest) ([]pdfimport.Upload, error) {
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
	request.normalize()
	if err := webutil.ValidateStruct(request); err != nil {
		return nil, fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	if len(request.Files) > 0 {
		return nil, fiber.NewError(fiber.StatusBadRequest, "Send the files of a form as its parts named file")
	}

	var uploads []pdfimport.Upload
	for _, header := range form.File["file"] {
		uploads = append(uploads, func() ([]byte, error) { return readFormFile(header) })
	}
	if len(uploads) == 0 {
		return nil, fiber.NewError(fiber.StatusBadRequest, "Send the PDF file as the form field file")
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
