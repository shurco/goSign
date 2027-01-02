// Package handlers runs the jobs of the queue: emails, SMS, webhooks, and the deadlines, the reminders and the finished
// files of documents.
//
// Between the request and the job the world goes on. Every handler reads the current state first,
// and a message that nobody needs any more ends the job without an error.
package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/shurco/firmisto/internal/config"
	"github.com/shurco/firmisto/internal/export"
	"github.com/shurco/firmisto/internal/files"
	"github.com/shurco/firmisto/internal/jobs"
	"github.com/shurco/firmisto/internal/mail"
	"github.com/shurco/firmisto/internal/sealing"
	"github.com/shurco/firmisto/internal/sms"
	"github.com/shurco/firmisto/internal/webhooks"
	"github.com/shurco/firmisto/pkg/netguard"
)

// Deps are what the handlers cannot make for each job.
type Deps struct {
	Sealer   *sealing.Sealer
	Exporter *export.Service
	Files    *files.Store // has the logos that go into emails
}

// Register tells the queue who runs these jobs. Call it after config.Load and queries.New and before
// jobs.Run.
func Register(d Deps) {
	jobs.Register(jobs.KindVerifyEmail, handle(verifyEmail))
	jobs.Register(jobs.KindPasswordReset, handle(passwordReset))
	jobs.Register(jobs.KindChangeEmail, handle(changeEmail))
	jobs.Register(jobs.KindEmailChanged, handle(emailChanged))
	jobs.Register(jobs.KindSecurityNotice, handle(securityNotice))
	jobs.Register(jobs.KindInvite, handle(invite))
	jobs.Register(jobs.KindWebhookEvent, handle(webhookEvent))
	jobs.Register(jobs.KindWebhookDisabled, handle(webhookDisabled))
	jobs.Register(jobs.KindDocumentExpire, handle(documentExpire))
	jobs.Register(jobs.KindSignerRemind, handle(signerRemind))
	jobs.Register(jobs.KindSigningNotify, handle(signingNotify(d.Files)))
	jobs.Register(jobs.KindDocumentSeal, handle(d.Sealer.Run))
	jobs.Register(jobs.KindBatchRow, handle(batchRow))
	jobs.Register(jobs.KindExportBuild, handle(d.Exporter.Run))
	jobs.Register(jobs.KindExportReady, handle(exportReady))
	private := config.Data().AllowedPrivateNets
	receivers := netguard.Client(netguard.Public.Allow(private...), webhooks.Timeout)
	jobs.Register(jobs.KindWebhookDeliver, handle(deliverWebhook(receivers, len(private) > 0)))
}

// handle makes a handler for the queue. It reads the payload and tells the queue when another
// attempt cannot help.
func handle[P any](run func(ctx context.Context, job jobs.Job, payload P) error) jobs.Handler {
	return func(ctx context.Context, job jobs.Job) error {
		var payload P
		if err := json.Unmarshal(job.Payload, &payload); err != nil {
			return jobs.Permanent(fmt.Errorf("read the payload: %w", err))
		}
		err := run(ctx, job, payload)
		if failure, ok := errors.AsType[*mail.Error](err); ok && failure.Permanent {
			return jobs.Permanent(err)
		}
		if failure, ok := errors.AsType[*sms.Error](err); ok && failure.Permanent {
			return jobs.Permanent(err)
		}
		return err
	}
}
