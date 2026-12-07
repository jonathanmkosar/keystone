# 1025. A connector can trust a certificate authority of its own

December 7, 2026 · decided while connecting the owner's message bridge

## The question

The owner runs a bridge on a computer at home that speaks MCP over HTTPS with a certificate its own authority signed, and gives that authority's certificate to whoever connects. Keystone checked an https connector against the computer's list only, so it could reach the bridge only by turning the check off, which it must not do. The bridge's name also resolves to the IPv6 address the internet provider gave that computer, which is public, and a connector marked local refused any name with a public address.

## The decision

**An http connector may carry a certificate authority**, `ca`: the PEM text of one or more certificates, each an authority's. Its server is then checked against those, in place of the computer's list, for that connector only. It is for an `https` address only, at most 64 KB; anything in it that is not a certificate, a private key above all, is refused, and so is a certificate that is not an authority's. The certificate is public, so it is kept in the connectors table and shown in the row, not in the vault. Changing it lets go of what the connector listed, as changing its address does.

**A connector marked local connects to the home addresses of its name and leaves a public one out** (`web.DialSome`), where before it refused the name. Each address is still checked as it connects. `web_fetch`, the browser and a connector not marked local keep refusing a name with an address of the other kind.

## Why

- Certificate checking stays on: a bridge with its own authority is trusted for that bridge, and not for anything else Keystone reaches.
- A home computer with IPv6 nearly always has a public address beside its private one. The person marked the server as theirs; the address that is not at home is the one to leave out, not the server.

## What it costs

- A person who pastes the wrong authority sees a certificate error, in the connector's problem line.
- An admin's shared connectors have no authority of their own yet.
