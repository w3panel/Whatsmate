import { describe, it, expect } from 'vitest'
import { encodeQRCode } from './qrcode'

describe('encodeQRCode', () => {
  it('encodes short payloads into a valid version 1 matrix with finder patterns', () => {
    const qr = encodeQRCode('HELLO')
    expect(qr.size).toBe(21)
    expect(qr.viewBox).toBe('0 0 29 29')
    expect(qr.path.length).toBeGreaterThan(0)

    // Top-left finder pattern outer border and center 3x3 block
    expect(qr.modules[0][0]).toBe(true)
    expect(qr.modules[0][6]).toBe(true)
    expect(qr.modules[6][0]).toBe(true)
    expect(qr.modules[3][3]).toBe(true)
    expect(qr.modules[1][1]).toBe(false)
  })

  it('scales cleanly to larger WhatsApp-style pairing payloads', () => {
    const payload = '2@' + 'A'.repeat(160) + ',B'.repeat(20)
    const qr = encodeQRCode(payload)
    expect(qr.size).toBeGreaterThan(40)
    expect(qr.modules.length).toBe(qr.size)
    expect(qr.path).toContain('M4,4h1v1h-1z')
  })

  it('throws on oversized payloads beyond version 16 capacity', () => {
    expect(() => encodeQRCode('X'.repeat(900))).toThrow()
  })
})
