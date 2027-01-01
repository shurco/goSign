package server

import (
	"net/http"
	"strings"
	"testing"

	"github.com/shurco/firmisto/internal/testutil"
)

// What an answer means for the delivery and for the webhook.
func TestWebhook_Answers(t *testing.T) {
	for name, tt := range map[string]struct {
		answer, tries, failures int // before the try
		want                    deliveryState
	}{
		"500":                  {500, 0, 0, deliveryState{State: "pending", LastError: "the receiver answered 500", Tries: 1, Enabled: true}},
		"404":                  {404, 0, 0, deliveryState{State: "pending", LastError: "the receiver answered 404", Tries: 1, Enabled: true}},
		"gone":                 {410, 0, 0, deliveryState{State: "failed", LastError: "the receiver answered 410", Tries: 1, Failures: 1, Reason: "gone"}},
		"last try":             {500, 9, 3, deliveryState{State: "failed", LastError: "the receiver answered 500", Tries: 10, Failures: 4, Reason: "failing"}},
		"success after others": {200, 9, 5, deliveryState{State: "delivered", Tries: 10, Enabled: true}},
	} {
		t.Run(name, func(t *testing.T) {
			receiver, app := useReceiver(t), newAccessApp(t)
			log := testutil.CaptureLog(t)
			hook := app.addWebhook(t, testutil.User1.OrganizationID, receiver.URL+"/token-in-the-path")
			app.finishDocument(t)
			app.runJobs(t) // the event and the file only
			app.exec(t, `UPDATE webhook SET failure_count = $1, updated_at = now() - interval '80 hours'`, tt.failures)
			if tt.tries > 0 { // the first of them 75 hours ago
				app.exec(t, `
					UPDATE webhook_delivery SET tries = $1,
						attempts = (SELECT jsonb_agg(jsonb_build_object('at', now() - interval '75 hours')) FROM generate_series(1, $1))
				`, tt.tries)
				app.exec(t, `UPDATE job SET payload = jsonb_set(payload, '{try}', to_jsonb($1::int)) WHERE kind = 'webhook.deliver'`, tt.tries+1)
			}
			receiver.answer("/token-in-the-path", tt.answer)

			app.runJobs(t)
			receiver.assertPaths(t, name, "/token-in-the-path")
			if got := app.deliveryState(t, hook); got != tt.want {
				t.Errorf("delivery = %+v, want %+v", got, tt.want)
			}
			for _, secret := range []string{"words of the receiver", "token-in-the-path", hookSecret} {
				if strings.Contains(log.String(), secret) {
					t.Errorf("%q is in the log %s", secret, log)
				}
			}
		})
	}
}

func TestDeliver_RedirectNotFollowed(t *testing.T) {
	receiver, app := useReceiver(t), newAccessApp(t)
	hook := app.addWebhook(t, testutil.User1.OrganizationID, receiver.URL+"/a")
	receiver.answer("/a", http.StatusFound) // to /elsewhere
	app.finishDocument(t)
	app.runWebhooks(t, 0)

	receiver.assertPaths(t, "redirect", "/a")
	want := deliveryState{State: "pending", LastError: "the receiver answered 302", Tries: 1, Enabled: true}
	if got := app.deliveryState(t, hook); got != want {
		t.Errorf("delivery = %+v, want %+v", got, want)
	}
}

func TestWebhook_NoConnection(t *testing.T) {
	receiver, app := useReceiver(t), newAccessApp(t)
	receiver.Close()
	closed := app.addWebhook(t, testutil.User1.OrganizationID, receiver.URL+"/a")
	unknown := app.addWebhook(t, testutil.User1.OrganizationID, "https://unknown.example/a")
	app.finishDocument(t)
	app.runWebhooks(t, 0)

	for id, want := range map[string]string{
		closed:  "the connection failed",
		unknown: "the name of the host cannot be resolved",
	} {
		if s := app.deliveryState(t, id); s.State != "pending" || s.LastError != want {
			t.Errorf("delivery = %+v, want it to wait with %q", s, want)
		}
	}
}
