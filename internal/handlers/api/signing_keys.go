package api

import (
	"io"
	"mime/multipart"
	"strings"
	"unicode/utf8"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/sealing"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

const (
	// The library copies both several times, and a file with huge keys takes long to check.
	maxKeyFile     = 64 << 10
	maxKeyPassword = 1024 // bytes
	maxKeyName     = 100  // characters
)

// SigningKeyHandler handles the keys that seal the documents of an organization. No answer has a
// private key.
type SigningKeyHandler struct {
	keys *sealing.Keys
}

// NewSigningKeyHandler creates a handler of signing keys.
func NewSigningKeyHandler(keys *sealing.Keys) *SigningKeyHandler {
	return &SigningKeyHandler{keys: keys}
}

// RegisterRoutes registers the routes of signing keys.
func (h *SigningKeyHandler) RegisterRoutes(router fiber.Router) {
	manage := authz.Require(authz.SigningKeyManage)
	router.Get("/", manage, h.List)
	router.Post("/generate", manage, h.Generate)
	router.Post("/import", manage, h.Import)
	router.Post("/:id/activate", manage, h.Activate)
	router.Get("/:id/certificate", manage, h.Certificate)
}

// List returns the keys of the organization
// @Summary List signing keys
// @Description The keys that seal or have sealed the documents of the organization, the newest first
// @Tags signing-keys
// @Produce json
// @Success 200 {array} sealing.KeyInfo
// @Router /v1/settings/signing-keys [get]
func (h *SigningKeyHandler) List(c fiber.Ctx) error {
	keys, err := h.keys.List(c.Context(), authz.From(c).OrgID)
	if err != nil {
		return err
	}
	return webutil.Response(c, fiber.StatusOK, "signing_keys", keys)
}

// Generate makes a key
// @Summary Make a signing key
// @Description Makes a key with a self-signed certificate. It seals the documents from now on
// @Tags signing-keys
// @Produce json
// @Success 201 {object} sealing.KeyInfo
// @Router /v1/settings/signing-keys/generate [post]
func (h *SigningKeyHandler) Generate(c fiber.Ctx) error {
	key, err := h.keys.Generate(c.Context(), authz.From(c))
	if err != nil {
		return err
	}
	return webutil.Response(c, fiber.StatusCreated, "signing_key", key)
}

// Import loads a key
// @Summary Load a signing key
// @Description Reads a PKCS#12 file with a key, its certificate and the issuers. It seals the documents from now on. The password is not stored. A file that does not fit answers 422 with key_file_invalid, key_password_wrong, key_missing, certificate_expired, certificate_not_yet_valid, certificate_not_for_signing or key_too_weak
// @Tags signing-keys
// @Accept multipart/form-data
// @Produce json
// @Param file formData file true "PKCS#12 file, at most 64 KB"
// @Param password formData string false "Password of the file, at most 1024 bytes"
// @Param name formData string false "Name for the list of keys"
// @Success 201 {object} sealing.KeyInfo
// @Failure 422 {object} map[string]any
// @Router /v1/settings/signing-keys/import [post]
func (h *SigningKeyHandler) Import(c fiber.Ctx) error {
	header, err := c.FormFile("file")
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "Send the PKCS#12 file as the form field file")
	}
	if header.Size > maxKeyFile {
		return webutil.NewError(fiber.StatusUnprocessableEntity, webutil.CodeKeyFileInvalid, "The file is too large: a key file has at most 64 KB")
	}
	password := c.FormValue("password")
	if len(password) > maxKeyPassword {
		return fiber.NewError(fiber.StatusBadRequest, "The password must have at most 1024 bytes")
	}
	name := strings.TrimSpace(c.FormValue("name"))
	if !utf8.ValidString(name) || strings.ContainsRune(name, 0) || utf8.RuneCountInString(name) > maxKeyName {
		return fiber.NewError(fiber.StatusBadRequest, "The name must be a text of at most 100 characters")
	}
	p12, err := readFormFile(header)
	if err != nil {
		return err
	}

	key, err := h.keys.Import(c.Context(), authz.From(c), p12, password, name)
	if err != nil {
		return err
	}
	return webutil.Response(c, fiber.StatusCreated, "signing_key", key)
}

func readFormFile(header *multipart.FileHeader) ([]byte, error) {
	file, err := header.Open()
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data := make([]byte, header.Size) // io.ReadAll would take twice as much
	_, err = io.ReadFull(file, data)
	return data, err
}

// Activate goes back to an older key
// @Summary Activate a signing key
// @Description The key seals the documents from now on. 422 signing_key_expired if its certificate has expired
// @Tags signing-keys
// @Produce json
// @Param id path string true "Key ID"
// @Success 200 {object} sealing.KeyInfo
// @Failure 404 {object} map[string]any
// @Failure 422 {object} map[string]any
// @Router /v1/settings/signing-keys/{id}/activate [post]
func (h *SigningKeyHandler) Activate(c fiber.Ctx) error {
	id, err := webutil.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	key, err := h.keys.Activate(c.Context(), authz.From(c), id)
	if err != nil {
		return err
	}
	return webutil.Response(c, fiber.StatusOK, "signing_key", key)
}

// Certificate returns the certificate of a key
// @Summary Download the certificate of a signing key
// @Description The certificate and its issuers in PEM, for whoever checks the signatures
// @Tags signing-keys
// @Produce application/x-pem-file
// @Param id path string true "Key ID"
// @Success 200 {file} binary
// @Failure 404 {object} map[string]any
// @Router /v1/settings/signing-keys/{id}/certificate [get]
func (h *SigningKeyHandler) Certificate(c fiber.Ctx) error {
	id, err := webutil.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	certificate, err := h.keys.Certificate(c.Context(), authz.From(c).OrgID, id)
	if err != nil {
		return err
	}
	c.Attachment("certificate.pem")
	c.Set(fiber.HeaderContentType, "application/x-pem-file")
	return c.Send(certificate)
}
