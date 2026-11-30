// @vitest-environment happy-dom
import { describe, it, expect, beforeEach } from 'vitest'
import {
  DEFAULT_BRANDING,
  applyBranding,
  isSafeAssetUrl,
  isSafeHexColor,
  mergeBranding,
} from './branding'

describe('branding', () => {
  beforeEach(() => {
    document.head.innerHTML = `
      <link rel="icon" type="image/svg+xml" href="/favicon.svg">
      <meta name="description" content="WhatsMate - WhatsApp Business Platform">
      <title>WhatsMate</title>
    `
    document.documentElement.removeAttribute('style')
  })

  it('falls back to WhatsMate defaults when config is empty', () => {
    const resolved = mergeBranding({})
    expect(resolved).toEqual(DEFAULT_BRANDING)
  })

  it('validates hex colors and asset URLs safely', () => {
    expect(isSafeHexColor('#137a5a')).toBe(true)
    expect(isSafeHexColor('#fff')).toBe(true)
    expect(isSafeHexColor('red; background: url(evil)')).toBe(false)

    expect(isSafeAssetUrl('https://whatsmate.io/logo.png')).toBe(true)
    expect(isSafeAssetUrl('/assets/logo.svg')).toBe(true)
    expect(isSafeAssetUrl('javascript:alert(1)')).toBe(false)
  })

  it('applies document title, meta description, favicon, and primary color tokens', () => {
    applyBranding({
      name: 'Acme Chat',
      tagline: 'Support Platform',
      favicon_url: 'https://acme.example.com/favicon.png',
      primary_color: '#128c7e',
      primary_dark_color: '#25d366',
      hide_powered_by: true,
    })

    expect(document.title).toBe('Acme Chat')
    expect(document.querySelector('meta[name="description"]')?.getAttribute('content')).toBe(
      'Acme Chat - Support Platform',
    )
    expect(document.querySelector('link[rel="icon"]')?.getAttribute('href')).toBe(
      'https://acme.example.com/favicon.png',
    )
    expect(document.documentElement.style.getPropertyValue('--primary')).toBe(
      'light-dark(#128c7e, #25d366)',
    )
  })
})
