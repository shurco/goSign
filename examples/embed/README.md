# Embedded signing example

One page on its own port that shows the signing page of Firmisto in a frame and lists the events it receives.

1. Run Firmisto with the web app built into it. The page below expects it at `http://localhost:8088`.
2. Sign in as an owner or an administrator and add `http://localhost:5173` under Settings, Embedding.
3. Serve this folder on that port, for example with `python3 -m http.server 5173 --directory examples/embed`.
4. Create a document with a signer whose `delivery` is `link`, as in [docs/API.md](../../docs/API.md#2-create-and-send-a-document). Take the token from the end of that signer's `signing_url` (`/s/TOKEN`).
5. Open `http://localhost:5173`, enter `http://localhost:8088/embed/TOKEN` and press Open.

You should see `ready` and `resize` at once, then `signed` after the signature. If that signer was the last one, `completed` follows.

An `error` with the code `no_answer` means that the page in the frame stayed silent: check the address and the list of allowed sites. [Embedded signing](../../docs/EMBEDDED_SIGNING.md) has the rest.
