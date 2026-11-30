import { readonly, ref } from 'vue'

export interface BrandingConfig {
  name: string
  tagline: string
  logo_url: string
  favicon_url: string
  primary_color: string
  primary_dark_color: string
  website_url: string
  hide_powered_by: boolean
}

export const DEFAULT_BRANDING: BrandingConfig = {
  name: 'WhatsMate',
  tagline: 'WhatsApp Business Platform',
  logo_url: '',
  favicon_url: '',
  primary_color: '',
  primary_dark_color: '',
  website_url: 'https://whatsmate.io/',
  hide_powered_by: false,
}

const HEX_COLOR_RE = /^#(?:[0-9a-fA-F]{3}|[0-9a-fA-F]{4}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$/

export function isSafeHexColor(value: string | undefined): value is string {
  return typeof value === 'string' && HEX_COLOR_RE.test(value.trim())
}

export function isSafeAssetUrl(value: string | undefined): value is string {
  if (typeof value !== 'string') return false
  const trimmed = value.trim()
  if (!trimmed) return false
  const lower = trimmed.toLowerCase()
  return lower.startsWith('https://') || lower.startsWith('http://') || trimmed.startsWith('/')
}

export function mergeBranding(raw?: Partial<BrandingConfig> | null): BrandingConfig {
  return {
    name: raw?.name?.trim() || DEFAULT_BRANDING.name,
    tagline: raw?.tagline?.trim() || DEFAULT_BRANDING.tagline,
    logo_url: isSafeAssetUrl(raw?.logo_url) ? raw!.logo_url.trim() : '',
    favicon_url: isSafeAssetUrl(raw?.favicon_url) ? raw!.favicon_url.trim() : '',
    primary_color: isSafeHexColor(raw?.primary_color) ? raw!.primary_color.trim() : '',
    primary_dark_color: isSafeHexColor(raw?.primary_dark_color) ? raw!.primary_dark_color.trim() : '',
    website_url: isSafeAssetUrl(raw?.website_url) ? raw!.website_url.trim() : DEFAULT_BRANDING.website_url,
    hide_powered_by: Boolean(raw?.hide_powered_by),
  }
}

function readInjectedBranding(): Partial<BrandingConfig> | undefined {
  if (typeof window === 'undefined') return undefined
  return (window as unknown as { __BRANDING__?: Partial<BrandingConfig> }).__BRANDING__
}

const brandingState = ref<BrandingConfig>(mergeBranding(readInjectedBranding()))

export function getBranding(): BrandingConfig {
  return brandingState.value
}

export function useBranding() {
  return readonly(brandingState)
}

export function applyBranding(raw?: Partial<BrandingConfig> | null): BrandingConfig {
  const resolved = mergeBranding(raw)
  brandingState.value = resolved

  if (typeof document === 'undefined') {
    return resolved
  }

  document.title = resolved.name

  const metaDesc = document.querySelector('meta[name="description"]')
  if (metaDesc && resolved.tagline) {
    metaDesc.setAttribute('content', `${resolved.name} - ${resolved.tagline}`)
  }

  if (resolved.favicon_url) {
    const iconLink = document.querySelector('link[rel="icon"]')
    if (iconLink) {
      iconLink.setAttribute('href', resolved.favicon_url)
      iconLink.removeAttribute('type')
    }
  }

  const rootStyle = document.documentElement.style
  if (resolved.primary_color || resolved.primary_dark_color) {
    const light = resolved.primary_color || '#137a5a'
    const dark = resolved.primary_dark_color || resolved.primary_color || '#3ccf8e'
    const value = `light-dark(${light}, ${dark})`
    rootStyle.setProperty('--primary', value)
    rootStyle.setProperty('--ring', value)
    rootStyle.setProperty('--rail-signal', value)
    rootStyle.setProperty('--chart-1', value)
    rootStyle.setProperty('--rail-active', `color-mix(in srgb, ${value} 12%, transparent)`)
  }

  return resolved
}

export async function initBranding(): Promise<BrandingConfig> {
  const injected = readInjectedBranding()
  if (injected) {
    return applyBranding(injected)
  }

  applyBranding(DEFAULT_BRANDING)

  try {
    const basePath = ((window as unknown as { __BASE_PATH__?: string }).__BASE_PATH__ ?? '').replace(/\/$/, '')
    const apiBase = import.meta.env.VITE_API_URL || `${basePath}/api`
    const res = await fetch(`${apiBase}/branding`, { credentials: 'include' })
    if (res.ok) {
      const json = await res.json()
      if (json?.data) {
        return applyBranding(json.data)
      }
    }
  } catch {
    // Fall back to default branding when running offline or without backend.
  }

  return brandingState.value
}
