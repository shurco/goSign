> Status: not checked end to end yet. See the roadmap in README.

# Embedded signing

You can show the signing page of goSign inside your own site, in a frame. A small script that your goSign server serves at `/embed.js` does the work and has no dependencies. A working page is in [examples/embed](../examples/embed/).

## Allowed sites

A browser shows the signing page in a frame only on the sites that the organization of the document has listed. The list starts empty, so no site can. An owner or an administrator sets it under Settings, Embedding, or through the API:

```bash
curl -sS --fail-with-body -X PUT "$GOSIGN/v1/settings/embed" \
  -H "Authorization: Bearer $ACCESS_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"origins":["https://app.example.com","https://*.example.org","http://localhost:5173"]}'
```

`GOSIGN` is the address of your server and `ACCESS_TOKEN` comes from [signing in](API.md#1-get-an-api-key). `GET` of the same path reads the list. An API key cannot change the list.

An address is a scheme, a host and a port, without a path. It needs `https`; `http` works only for `localhost`. `https://*.example.org` stands for the subdomains of `example.org` and not for `example.org` itself. The list takes up to 20 addresses. It applies to `/embed/<token>` and to `/s/<token>`, and every page above the frame has to be on it.

## The signing address

Every signer has a token of their own. Create the document with `delivery: "link"` for that signer, and take the token from the end of the `signing_url` in the answer, which looks like `https://sign.example.com/s/<token>`. The address for the frame is `https://sign.example.com/embed/<token>`.

The token is the proof of the signer: whoever has it can sign. Give it only to the page that this signer sees.

## Open the page

```html
<div id="signing"></div>
<script src="https://sign.example.com/embed.js"></script>
<script>
  const signing = GoSign.open({
    url: "https://sign.example.com/embed/TOKEN",
    container: document.querySelector("#signing"),
    onEvent: (event) => {
      if (event.type === "signed") {
        // show your own "thank you"
      }
    }
  });
</script>
```

`GoSign.open` takes three options:

| Option      | Meaning                                                               |
| ----------- | --------------------------------------------------------------------- |
| `url`       | `https://<your goSign server>/embed/<token>`. Required.               |
| `container` | The element that receives the frame. Required.                        |
| `onEvent`   | A function that receives every event.                                 |

With the [Quick start](../README.md#quick-start-with-docker) the server is `http://app.localhost`, and a page on `http://localhost` can frame it: put that address where the examples have `https://sign.example.com`. On a public site use `https` for both, because a browser blocks an `http` script or frame on an `https` page.

The frame is as wide as the container. It starts 600 pixels high and then follows the height of its content.

It returns an object with one method. `signing.close()` removes the frame and stops listening. Call it when your own view goes away:

```js
useEffect(() => {
  const signing = window.GoSign.open({ url, container: ref.current, onEvent });
  return () => signing.close();
}, [url]);
```

## Events

An event is an object with a `type`. It tells what happens while the page is open, so a document that was signed last week sends no `signed` when somebody opens its link again. No event carries the value of a field.

| `type`      | When                                                          | Also     |
| ----------- | ------------------------------------------------------------- | -------- |
| `ready`     | The document has loaded.                                      |          |
| `resize`    | The height of the page has changed. The frame already has it. | `height` |
| `signed`    | This signer has signed.                                       |          |
| `completed` | This signature was the last one. Follows `signed`.            |          |
| `declined`  | This signer has declined.                                     |          |
| `expired`   | The deadline of the document has passed.                      |          |
| `error`     | The document did not load.                                    | `code`   |

The `code` of an `error` is the code of the API, for example `rate_limited`, or `network` when the server did not answer. The code `no_answer` comes from the script itself: nothing arrived from the frame in 20 seconds. Either your site is not on the list of allowed sites, or the token in `url` is wrong or no longer exists. A browser then leaves the frame empty and tells no script why, so look into its console.

Somebody can fake an event in the browser. Use it to change what your page shows. Before you act on a signature, confirm it with a [webhook](WEBHOOKS.md) or a request to the [API](API.md#documents) from your server.

## How the messages travel

The script puts the origin of your page into the fragment of the frame address (`#origin=…`), which a browser never sends to a server. The page in the frame posts its messages to that origin only. The script accepts a message only if it comes from its own frame and from the origin in `url`. That is why:

- `url` has to be the address that the server answers on. A redirect to another host loses every event.
- A frame that you make yourself, without the script, shows the page and hears nothing unless you add the fragment.

## Your own security headers

If your site sends a Content Security Policy, allow the goSign server in it:

```text
script-src https://sign.example.com; frame-src https://sign.example.com
```

The goSign server answers a signing page with `Content-Security-Policy: frame-ancestors` and the allowed sites. A token that opens nothing gets `frame-ancestors 'none'`.
