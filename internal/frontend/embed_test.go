package frontend

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInjectHTMLBranding(t *testing.T) {
	sample := `<!DOCTYPE html>
<html lang="en">
  <head>
    <link rel="icon" type="image/svg+xml" href="/favicon.svg">
    <meta name="description" content="WhatsMate - WhatsApp Business Platform">
    <title>WhatsMate</title>
  </head>
  <body></body>
</html>`

	out, err := injectHTMLBranding(sample, "/chat", Branding{
		Name:          "Acme & Co",
		Tagline:       "Customer Messaging",
		LogoURL:       "https://acme.example.com/logo.png",
		FaviconURL:    "https://acme.example.com/fav.png",
		PrimaryColor:  "#128c7e",
		WebsiteURL:    "https://acme.example.com/",
		HidePoweredBy: true,
	})
	require.NoError(t, err)

	assert.Contains(t, out, `<base href="/chat/">`)
	assert.Contains(t, out, `<title>Acme &amp; Co</title>`)
	assert.Contains(t, out, `<meta name="description" content="Acme &amp; Co - Customer Messaging">`)
	assert.Contains(t, out, `<link rel="icon" href="https://acme.example.com/fav.png">`)
	assert.Contains(t, out, `window.__BASE_PATH__ = "/chat";`)
	assert.Contains(t, out, `"hide_powered_by":true`)
}

func TestInjectHTMLBranding_RejectsUnsafeFaviconURL(t *testing.T) {
	sample := `<head><link rel="icon" type="image/svg+xml" href="/favicon.svg"><title>WhatsMate</title></head>`
	out, err := injectHTMLBranding(sample, "", Branding{
		Name:       "WhatsMate",
		FaviconURL: "javascript:alert(1)",
	})
	require.NoError(t, err)
	assert.Contains(t, out, `href="/favicon.svg"`)
	assert.NotContains(t, out, `href="javascript:alert(1)"`)
}
