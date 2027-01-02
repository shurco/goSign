package sealing

import (
	"context"
	"errors"

	"github.com/shurco/firmisto/internal/jobs"
	"github.com/shurco/firmisto/internal/signing"
	"github.com/shurco/firmisto/pkg/logging"
	"github.com/shurco/firmisto/pkg/pdf/engine"
	"github.com/shurco/firmisto/pkg/pdf/overlay"
	"github.com/shurco/firmisto/pkg/pdf/sign"
	"github.com/shurco/firmisto/pkg/pdf/verify"
)

// reasonFailed is for every error that is not in failures. The log and the job have the details.
const reasonFailed = "failed"

// failures are the errors that people can do something about. The reason goes to the journal, where
// nobody can correct it, so it is never the text of an error. Another attempt cannot help a permanent one.
var failures = []struct {
	err       error
	reason    string
	permanent bool
}{
	{errPageChanged, "page_changed", true},
	{errLogoChanged, reasonFailed, true},
	{signing.ErrJournalBroken, "journal_broken", true},
	{ErrKeyExpired, "signing_key_expired", true},
	{sign.ErrTSA, "timestamp_failed", false},
	{engine.ErrTooLarge, "too_large", true},
	{engine.ErrTooManyPages, "too_large", true},
	{verify.ErrTooLarge, "too_large", true},
	{overlay.ErrNoRoom, reasonFailed, true},
}

func explain(err error) (reason string, permanent bool) {
	for _, known := range failures {
		if errors.Is(err, known.err) {
			return known.reason, known.permanent
		}
	}
	return reasonFailed, false
}

// Run is Seal for the queue. After the last attempt the journal says why there is no file.
func (b *Sealer) Run(ctx context.Context, job jobs.Job, p jobs.DocumentSeal) error {
	err := b.Seal(ctx, p.DocumentID)
	if err == nil {
		return nil
	}
	reason, permanent := explain(err)
	if permanent {
		err = jobs.Permanent(err)
	}
	// A worker that stops gives the attempt back.
	stopped := errors.Is(ctx.Err(), context.Canceled) && !permanent
	if stopped || !jobs.IsFinal(job, err) {
		return err
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanUpTimeout) // the time of the job may be over
	defer cancel()
	if unsaved := b.documents.SealFailed(ctx, p.DocumentID, reason); unsaved != nil {
		logging.Log.Err(unsaved).Str("document_id", p.DocumentID).Str("reason", reason).Msg("The journal does not say that the document has no file")
	}
	return err
}

// MarkLost writes document.seal_failed for the documents whose job has died without a word: the handler
// has panicked, the worker was killed, or the journal could not be written. Call it regularly.
func (b *Sealer) MarkLost(ctx context.Context) {
	if err := b.documents.MarkLostFiles(ctx, reasonFailed); err != nil && ctx.Err() == nil {
		logging.Log.Err(err).Msg("Failed to look for documents that wait for a file which nobody makes")
	}
}
