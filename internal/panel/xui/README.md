# 3x-ui adapter

This package implements `panel.Panel` for 3x-ui 3.x using the Bearer-token Clients API.

## Configuration

```toml
[panel]
url = "https://panel.example.com"
token = "YOUR_3X_UI_API_TOKEN"
inbound_id = 1
```

`url` is the panel URL as opened in a browser (including a custom URI prefix, if configured), `token` is created in **Settings → Security → API Token**, and `inbound_id` is the inbound to which every newly-created device is attached.

## Construction

```go
xuiPanel, err := xui.New(xui.Config{
    BaseURL:   cfg.Panel.URL,
    Token:     cfg.Panel.Token,
    InboundID: cfg.Panel.InboundID,
})
if err != nil {
    return err
}

var p panel.Panel = xuiPanel
```

The `panel.CreateRequest.Name` field is used as the unique 3x-ui client email. The returned `panel.Client.ID` is that email; 3x-ui uses email as the client lookup key. The panel generates protocol-specific credentials and the adapter returns the first available share link.

## Behavior and safety

- One reusable `http.Client` is held by the adapter; the default timeout is 15 seconds. Supply `Config.HTTPClient` to customize it.
- Every API call sends `Authorization: Bearer ...` and checks both HTTP status and the JSON `success` field.
- Create, expiry update, and delete operations are verified by reading the client back. A lost mutation response is not blindly retried: the observed panel state is checked first.
- `DeleteClient` treats an already-absent client as success. Other transport, authorization, server, and malformed-response errors are not interpreted as absence.
- `GetClient` reads client metadata, traffic, online status, and HWID devices. A 404 from optional online/HWID endpoints is treated as unsupported by that panel version; other errors are returned.
- `Status` maps Xray state, panel version, network counters, and uptime. `Logs` returns the panel's own log, not the Xray process log.

The adapter requires a 3x-ui build exposing `/panel/api/clients/*` and a Bearer API token. It does not implement legacy cookie login for 2.x panels.
