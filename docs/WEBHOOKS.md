# Webhooks

Firmisto tells your server about documents and signers with a `POST` request. The format and the signature follow [Standard Webhooks](https://github.com/standard-webhooks/standard-webhooks/blob/main/spec/standard-webhooks.md), so its libraries work. This page also has receivers in Go, Node and Python that use no library. CI runs them, and every `bash` block here, in order, after the blocks of [API.md](API.md).

The [worker](../README.md#what-needs-the-worker) sends webhooks. Owners, administrators and API keys with the role `admin` manage them, under `/settings/webhooks` or through the API.

## Events

| Event | When |
| --- | --- |
| `document.created` | A document is made |
| `document.sent` | It is sent |
| `document.completed` | The last signature. The PDF is not there yet |
| `document.sealed` | The signed PDF can be downloaded |
| `document.declined`, `document.expired`, `document.voided` | It is over without all signatures |
| `signer.opened`, `signer.signed`, `signer.declined` | A signer did something |
| `ping` | You asked for a test. Nobody subscribes to it |

A webhook takes a list of these names, or `*` for all.

```json
{"id": "5f0c…:7", "type": "signer.signed", "timestamp": "2027-01-01T10:00:00Z",
 "data": {"document_id": "5f0c…", "signer_id": "91ab…", "status": "signed", "external_id": "order-1001", "metadata": {"customer": "42"}, "seq": 7}}
```

`status` is the new state of the signer, or of the document in an event without `signer_id`. `external_id` is `""` and `metadata` is `null` if you set none. `data` of `ping` is `{}`. The body has no names, addresses or answers: read the document with [`GET /v1/documents/:id`](API.md#documents).

## Delivery

- The request has `webhook-id` (the `id` of the body), `webhook-timestamp` (the time of this attempt in Unix seconds) and `webhook-signature`.
- Answer with a 2xx status within 15 seconds. Redirects are not followed.
- After any other answer, or none, Firmisto tries again after 5 seconds, 5 minutes, 30 minutes, then 2, 5, 10, 14, 20 and 24 hours, each with up to 10% added. That is ten attempts in about 75 hours.
- The same event can arrive twice. Remember the `webhook-id` values that you have processed.
- The order is not promised. Compare `data.seq`, the number of the event in the journal of its document.
- `410` switches the webhook off at once. It is also switched off if all ten attempts of an event fail and nothing else reaches it in that time. Owners and administrators then get an email, and `disabled_reason` is `gone` or `failing`. `PUT` the webhook with `"enabled": true` to switch it on again.
- The address must be public `http` or `https`. Internal networks need [`FIRMISTO_ALLOWED_PRIVATE_NETS`](../README.md#configuration).

## Check the signature

The signature is `v1,` and the base64 of HMAC-SHA256 over `webhook-id.webhook-timestamp.body`, with the body exactly as it arrived. A secret starts with `whsec_`, and the key of the HMAC is the base64 that follows. A secret of your own without that prefix is the key as it is; give these receivers `whsec_` and the base64 of your secret. The header can have several signatures separated by spaces, so accept any of them. Compare in constant time and refuse an old timestamp.

The receivers read `WEBHOOK_SECRET`, `PORT` (default 9000) and `WEBHOOK_TOLERANCE` (default 300 seconds). They answer `204` if the signature is right and `401` if not.

### Go

Save as `receive.go`.

```go
package main

import (
	"cmp"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

// verify tells whether the request is signed with the secret and is fresh.
func verify(secret string, header http.Header, body []byte, tolerance time.Duration) bool {
	key, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(secret, "whsec_"))
	if err != nil || len(key) == 0 {
		return false
	}
	id, timestamp := header.Get("webhook-id"), header.Get("webhook-timestamp")
	seconds, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil || time.Since(time.Unix(seconds, 0)).Abs() > tolerance {
		return false
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(id + "." + timestamp + "."))
	mac.Write(body)
	want := []byte("v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil)))
	for _, signature := range strings.Fields(header.Get("webhook-signature")) {
		if hmac.Equal([]byte(signature), want) {
			return true
		}
	}
	return false
}

func main() {
	secret := os.Getenv("WEBHOOK_SECRET")
	tolerance, err := strconv.Atoi(cmp.Or(os.Getenv("WEBHOOK_TOLERANCE"), "300"))
	if err != nil {
		log.Fatal(err)
	}
	server := &http.Server{
		Addr:              "127.0.0.1:" + cmp.Or(os.Getenv("PORT"), "9000"),
		ReadHeaderTimeout: 10 * time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
			if err != nil || !verify(secret, r.Header, body, time.Duration(tolerance)*time.Second) {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			log.Printf("%s", body) // queue your work here and answer at once
			w.WriteHeader(http.StatusNoContent)
		}),
	}
	log.Fatal(server.ListenAndServe())
}
```

### Node

Save as `receive.mjs`.

```js
import { createHmac, timingSafeEqual } from "node:crypto";
import { createServer } from "node:http";

const secret = process.env.WEBHOOK_SECRET ?? "";
const tolerance = Number(process.env.WEBHOOK_TOLERANCE ?? 300);

// verify tells whether the request is signed with the secret and is fresh.
function verify(headers, body) {
  const key = Buffer.from(secret.replace(/^whsec_/, ""), "base64");
  const id = headers["webhook-id"];
  const timestamp = headers["webhook-timestamp"];
  const age = Math.abs(Date.now() / 1000 - Number(timestamp));
  if (key.length === 0 || !id || !(age <= tolerance)) return false;

  const mac = createHmac("sha256", key).update(`${id}.${timestamp}.`).update(body);
  const want = Buffer.from(`v1,${mac.digest("base64")}`);
  return String(headers["webhook-signature"] ?? "")
    .split(" ")
    .some((signature) => {
      const got = Buffer.from(signature);
      return got.length === want.length && timingSafeEqual(got, want);
    });
}

createServer((request, response) => {
  const chunks = [];
  request.on("data", (chunk) => chunks.push(chunk));
  request.on("end", () => {
    const body = Buffer.concat(chunks);
    if (!verify(request.headers, body)) {
      response.writeHead(401).end();
      return;
    }
    console.log(body.toString()); // queue your work here and answer at once
    response.writeHead(204).end();
  });
}).listen(Number(process.env.PORT ?? 9000), "127.0.0.1");
```

### Python

Save as `receive.py`.

```python
import base64
import hashlib
import hmac
import os
import time
from http.server import BaseHTTPRequestHandler, HTTPServer

SECRET = os.environ.get("WEBHOOK_SECRET", "")
TOLERANCE = int(os.environ.get("WEBHOOK_TOLERANCE", "300"))


def verify(headers, body):
    """Tells whether the request is signed with the secret and is fresh."""
    try:
        key = base64.b64decode(SECRET.removeprefix("whsec_"), validate=True)
        timestamp = int(headers["webhook-timestamp"])
    except (ValueError, TypeError):
        return False
    message_id = headers["webhook-id"]
    if not key or not message_id or abs(time.time() - timestamp) > TOLERANCE:
        return False

    signed = f"{message_id}.{timestamp}.".encode() + body
    want = b"v1," + base64.b64encode(hmac.new(key, signed, hashlib.sha256).digest())
    signatures = headers.get("webhook-signature", "").split()
    return any(hmac.compare_digest(s.encode("latin-1"), want) for s in signatures)


class Receiver(BaseHTTPRequestHandler):
    def do_POST(self):
        length = min(int(self.headers.get("content-length", 0)), 1 << 20)
        body = self.rfile.read(length)
        if not verify(self.headers, body):
            self.send_response(401)
        else:
            print(body.decode(), flush=True)  # queue your work here and answer at once
            self.send_response(204)
        self.end_headers()


HTTPServer(("127.0.0.1", int(os.environ.get("PORT", "9000"))), Receiver).serve_forever()
```

### Test a receiver

This sends the [test vector of the specification](https://github.com/standard-webhooks/standard-webhooks/blob/main/libraries/go/webhook_test.go) to each receiver. Its timestamp is old, so the tolerance is raised for the test only. The right body must get `204`, a changed one `401`.

```bash
go build -o receive-go receive.go

for program in ./receive-go "node receive.mjs" "python3 receive.py"; do
  WEBHOOK_SECRET=whsec_MfKQ9r8GKYqrTwjUPD8ILPZIo2LaLaSw WEBHOOK_TOLERANCE=1000000000 PORT=9001 $program &
  RECEIVER=$!
  HEADERS=(-H "webhook-id: msg_p5jXN8AQM9LWM0D4loKWxJek" -H "webhook-timestamp: 1614265330"
    -H "webhook-signature: v1,g0hM9SsE+OTPJTGt/tmIKtSyZlE3uFJELVlNIOLJ1OE=")

  curl -sS --fail-with-body --retry 60 --retry-connrefused --retry-delay 1 \
    "${HEADERS[@]}" --data-binary '{"test": 2432232314}' http://127.0.0.1:9001/
  STATUS=$(curl -sS -o /dev/null -w '%{http_code}' "${HEADERS[@]}" --data-binary '{"test": 1}' http://127.0.0.1:9001/)
  test "$STATUS" = 401

  kill "$RECEIVER"
  wait "$RECEIVER" || true
done
```

## Manage webhooks

Create one. Firmisto makes the secret and shows it in this answer only. To try it with a receiver on the same machine, start the server and the worker with `FIRMISTO_ALLOWED_PRIVATE_NETS=127.0.0.1`.

In the compose stack of the [Quick start](../README.md#quick-start-with-docker), `127.0.0.1` is the worker's own container, so a webhook to it is saved but not delivered. Use `host.docker.internal` instead:

1. On Linux Docker Engine, first give the worker that name in `compose.override.yaml` and run `docker compose up -d`. Docker Desktop and OrbStack have it already.

   ```yaml
   services:
     worker:
       extra_hosts:
         - "host.docker.internal:host-gateway"
   ```

2. Run `docker compose exec worker getent hosts host.docker.internal`. It prints the address behind the name.
3. Put that address into `.env` as `FIRMISTO_ALLOWED_PRIVATE_NETS`, then run `docker compose up -d`.
4. Run `export RECEIVER_URL=http://host.docker.internal:9000/` before the blocks below.

On Linux a container cannot reach a receiver that listens on `127.0.0.1` only, as the ones above do. Make it listen on the address from step 2.

```bash
WEBHOOK=$(curl -sS --fail-with-body "$FIRMISTO/v1/settings/webhooks" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d "{\"url\": \"${RECEIVER_URL:-http://127.0.0.1:9000/}\", \"events\": [\"document.completed\", \"document.sealed\", \"signer.signed\"]}")
WEBHOOK_ID=$(echo "$WEBHOOK" | jq -r .data.id)

WEBHOOK_SECRET=$(echo "$WEBHOOK" | jq -r .data.secret) python3 receive.py &
RECEIVER=$!
```

Send `ping` and read what came of it. A delivery is `pending`, `delivered` or `failed`.

```bash
DELIVERY_ID=$(curl -sS --fail-with-body -X POST "$FIRMISTO/v1/settings/webhooks/$WEBHOOK_ID/test" \
  -H "X-API-Key: $API_KEY" | jq -r .data.delivery_id)

for attempt in $(seq 60); do
  DELIVERY=$(curl -sS --fail-with-body "$FIRMISTO/v1/settings/webhooks/$WEBHOOK_ID/deliveries/$DELIVERY_ID" -H "X-API-Key: $API_KEY")
  if [ "$(echo "$DELIVERY" | jq -r .data.state)" = delivered ]; then break; fi
  sleep 2
done
echo "$DELIVERY" | jq '.data | {state, attempts: [.attempts[] | {status, error}]}'
test "$(echo "$DELIVERY" | jq -r .data.state)" = delivered
```

`payload` of a delivery is the body as it was sent, and `attempts` has the code, the time and the first 1 KB of the answer of the last ten tries. The list of deliveries has neither: read one delivery for them. If the server may send webhooks into an internal network (`FIRMISTO_ALLOWED_PRIVATE_NETS` is set), answers are not kept. The log is kept for 30 days.

Change the secret without losing events: for 24 hours each delivery carries both signatures. The receiver still has the old secret here, and the delivery passes.

```bash
curl -sS --fail-with-body -X POST "$FIRMISTO/v1/settings/webhooks/$WEBHOOK_ID/rotate-secret" -H "X-API-Key: $API_KEY"

ROTATED_ID=$(curl -sS --fail-with-body -X POST "$FIRMISTO/v1/settings/webhooks/$WEBHOOK_ID/test" \
  -H "X-API-Key: $API_KEY" | jq -r .data.delivery_id)

for attempt in $(seq 60); do
  STATE=$(curl -sS --fail-with-body "$FIRMISTO/v1/settings/webhooks/$WEBHOOK_ID/deliveries/$ROTATED_ID" -H "X-API-Key: $API_KEY" | jq -r .data.state)
  if [ "$STATE" = delivered ]; then break; fi
  sleep 2
done
test "$STATE" = delivered
```

Send again: one delivery, or every failed one since a time. A replay keeps its `webhook-id`.

```bash
curl -sS --fail-with-body -X POST "$FIRMISTO/v1/settings/webhooks/$WEBHOOK_ID/deliveries/$DELIVERY_ID/replay" -H "X-API-Key: $API_KEY"

curl -sS --fail-with-body "$FIRMISTO/v1/settings/webhooks/$WEBHOOK_ID/replay" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"since": "2027-01-01T00:00:00Z"}'

curl -sS --fail-with-body "$FIRMISTO/v1/settings/webhooks/$WEBHOOK_ID/deliveries?limit=20" -H "X-API-Key: $API_KEY"
```

Read, change and delete. `PUT` takes `url` and `events` every time. Without `secret` the stored one stays, and a typed one also ends the 24 hours of the secret before.

```bash
curl -sS --fail-with-body "$FIRMISTO/v1/settings/webhooks" -H "X-API-Key: $API_KEY"
curl -sS --fail-with-body "$FIRMISTO/v1/settings/webhooks/$WEBHOOK_ID" -H "X-API-Key: $API_KEY"

curl -sS --fail-with-body -X PUT "$FIRMISTO/v1/settings/webhooks/$WEBHOOK_ID" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d "{\"url\": \"${RECEIVER_URL:-http://127.0.0.1:9000/}\", \"events\": [\"*\"], \"enabled\": false}"

curl -sS --fail-with-body -X DELETE "$FIRMISTO/v1/settings/webhooks/$WEBHOOK_ID" -H "X-API-Key: $API_KEY"

kill "$RECEIVER"
```

A switched-off webhook answers `409` `webhook_disabled` to `test` and `replay`.
