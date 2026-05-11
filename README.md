# PDFSub Go SDK

[![Go Reference](https://pkg.go.dev/badge/github.com/pdfsub/pdfsub-go-sdk.svg)](https://pkg.go.dev/github.com/pdfsub/pdfsub-go-sdk)
[![License: Apache-2.0](https://img.shields.io/badge/License-Apache_2.0-blue.svg)](LICENSE)

Official Go SDK for the [PDFSub API](https://pdfsub.com/api). Idiomatic functional-options, structured errors, zero non-stdlib dependencies.

## Install

```bash
go get github.com/pdfsub/pdfsub-go-sdk
```

Requires Go 1.22+.

## Quickstart

```go
package main

import (
	"context"
	"log"
	"os"

	pdfsub "github.com/pdfsub/pdfsub-go-sdk"
)

func main() {
	client := pdfsub.NewClient(os.Getenv("PDFSUB_API_KEY"))

	pdf, err := client.Convert.PDF(context.Background(), &pdfsub.ConvertPDFParams{
		Source: pdfsub.Source{URL: "https://example.com"},
		Format: "A4",
	})
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile("example.pdf", pdf, 0644); err != nil {
		log.Fatal(err)
	}
}
```

## Endpoints

```go
pdf, _  := client.Convert.PDF(ctx, &pdfsub.ConvertPDFParams{Source: pdfsub.Source{URL: "..."}})
png, _  := client.Convert.Image(ctx, &pdfsub.ConvertImageParams{Source: pdfsub.Source{URL: "..."}, TargetFormat: "png"})
text, _ := client.Convert.Text(ctx, &pdfsub.ConvertTextParams{Source: pdfsub.Source{URL: "..."}})
md, _   := client.Convert.Markdown(ctx, &pdfsub.ConvertMarkdownParams{Source: pdfsub.Source{URL: "..."}})

// Templates
tpl, _ := client.Templates.Create(ctx, &pdfsub.CreateTemplateParams{
    Name: "Invoice",
    Body: "<h1>Invoice for {{ customer.name }}</h1>...",
})

// Async jobs
job, _ := client.Jobs.Wait(ctx, jobID, 0)
```

## Webhook signature verification

```go
if !pdfsub.VerifyWebhook(rawBody, r.Header.Get("X-PDFSub-Signature"), secret) {
    http.Error(w, "invalid signature", http.StatusUnauthorized)
    return
}
// ... handle verified payload
```

## Configuration

```go
client := pdfsub.NewClient(
    apiKey,
    pdfsub.WithBaseURL("https://pdfsub.com/api/v1"),
    pdfsub.WithHTTPClient(httpClient),
    pdfsub.WithMaxRetries(3),
)
```

## Errors

```go
var apiErr *pdfsub.Error
if errors.As(err, &apiErr) {
    fmt.Println(apiErr.Code, apiErr.Status, apiErr.RequestID, apiErr.Message)
}
```

## Docs

- API reference: <https://pdfsub.com/api/docs>
- This SDK's reference page: <https://pdfsub.com/api/docs/sdks/go>
- Pricing: <https://pdfsub.com/pricing#api>

## License

Apache-2.0
