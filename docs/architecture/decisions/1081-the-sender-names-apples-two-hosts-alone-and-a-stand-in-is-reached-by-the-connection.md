# 1081. The sender names Apple's two hosts alone, and a stand-in is reached by the connection

December 20, 2026 · core lane, P22-04

## The question

The item says the sender reaches only `api.push.apple.com`, `api.sandbox.push.apple.com` or the test stand-in. A setting for the address would let any address in. How is the stand-in reached without one?

## The decision

- The address of every request is made in one place from one of two constants, chosen by the phone's `environment` (`production` or `development`), and a request whose host is not one of them is refused before it is made. There is no setting and no field for an address. The client follows no redirect and asks no proxy from the environment.
- A check's stand-in (`internal/notify/apnstest`, an `httptest` HTTP/2 TLS server) is reached by the connection: `notify.Reach` gives the dial, the stand-in's certificate and the name it is checked for. The request still names Apple's host, which the stand-in sees and the checks assert.
- The `notices` check in `tools/verify` reads the package's source: no address but `https://` joined to the two hosts, no other host name, no log line given the key, a token or a notice's words; and only the stand-in, the app's pass-through and the checks give a `Reach`, which the server ships without.

## What it costs

A `Reach` could point a connection anywhere. It is not a setting, the shipped server has none, and the standing check fails if any other code gives one.

## What would change it

Apple adding a host, or a second sender with hosts of its own.
