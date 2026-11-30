// Zero-dependency ISO/IEC 18004 QR Code encoder (Byte mode, ECC Level L, Versions 1-16).
// Produces an SVG path string representing dark modules with a 4-module quiet zone.

export interface QRCodeSVG {
  size: number
  viewBox: string
  path: string
  modules: boolean[][]
}

interface RSGroup {
  count: number
  dataCodewords: number
  ecCodewords: number
}

// ISO/IEC 18004 Table 9 — ECC Level L block definitions for versions 1..16.
const VERSION_L_BLOCKS: Record<number, RSGroup[]> = {
  1: [{ count: 1, dataCodewords: 19, ecCodewords: 7 }],
  2: [{ count: 1, dataCodewords: 34, ecCodewords: 10 }],
  3: [{ count: 1, dataCodewords: 55, ecCodewords: 15 }],
  4: [{ count: 1, dataCodewords: 80, ecCodewords: 20 }],
  5: [{ count: 1, dataCodewords: 108, ecCodewords: 26 }],
  6: [{ count: 2, dataCodewords: 68, ecCodewords: 18 }],
  7: [{ count: 2, dataCodewords: 78, ecCodewords: 20 }],
  8: [{ count: 2, dataCodewords: 97, ecCodewords: 24 }],
  9: [{ count: 2, dataCodewords: 116, ecCodewords: 30 }],
  10: [
    { count: 2, dataCodewords: 68, ecCodewords: 18 },
    { count: 2, dataCodewords: 69, ecCodewords: 18 },
  ],
  11: [{ count: 4, dataCodewords: 81, ecCodewords: 20 }],
  12: [
    { count: 2, dataCodewords: 92, ecCodewords: 24 },
    { count: 2, dataCodewords: 93, ecCodewords: 24 },
  ],
  13: [{ count: 4, dataCodewords: 107, ecCodewords: 26 }],
  14: [
    { count: 3, dataCodewords: 115, ecCodewords: 30 },
    { count: 1, dataCodewords: 116, ecCodewords: 30 },
  ],
  15: [
    { count: 5, dataCodewords: 87, ecCodewords: 22 },
    { count: 1, dataCodewords: 88, ecCodewords: 22 },
  ],
  16: [
    { count: 5, dataCodewords: 98, ecCodewords: 24 },
    { count: 1, dataCodewords: 99, ecCodewords: 24 },
  ],
}

const ALIGNMENT_CENTERS: Record<number, number[]> = {
  1: [],
  2: [6, 18],
  3: [6, 22],
  4: [6, 26],
  5: [6, 30],
  6: [6, 34],
  7: [6, 22, 38],
  8: [6, 24, 42],
  9: [6, 26, 46],
  10: [6, 28, 50],
  11: [6, 30, 54],
  12: [6, 32, 58],
  13: [6, 34, 62],
  14: [6, 26, 46, 66],
  15: [6, 26, 48, 70],
  16: [6, 26, 50, 74],
}

// GF(256) lookup tables with primitive polynomial 0x11D.
const GF_EXP = new Uint8Array(512)
const GF_LOG = new Uint8Array(256)
{
  let x = 1
  for (let i = 0; i < 255; i++) {
    GF_EXP[i] = x
    GF_LOG[x] = i
    x <<= 1
    if (x & 0x100) x ^= 0x11d
  }
  for (let i = 255; i < 512; i++) {
    GF_EXP[i] = GF_EXP[i - 255]
  }
}

function gfMul(a: number, b: number): number {
  if (a === 0 || b === 0) return 0
  return GF_EXP[GF_LOG[a] + GF_LOG[b]]
}

function rsGeneratorPoly(ecLen: number): Uint8Array {
  let poly = new Uint8Array([1])
  for (let i = 0; i < ecLen; i++) {
    const next = new Uint8Array(poly.length + 1)
    const factor = GF_EXP[i]
    for (let j = 0; j < poly.length; j++) {
      next[j] ^= poly[j]
      next[j + 1] ^= gfMul(poly[j], factor)
    }
    poly = next
  }
  return poly
}

function rsEncode(data: Uint8Array, ecLen: number): Uint8Array {
  const gen = rsGeneratorPoly(ecLen)
  const res = new Uint8Array(data.length + ecLen)
  res.set(data)
  for (let i = 0; i < data.length; i++) {
    const factor = res[i]
    if (factor !== 0) {
      for (let j = 0; j < gen.length; j++) {
        res[i + j] ^= gfMul(gen[j], factor)
      }
    }
  }
  return res.slice(data.length)
}

function totalDataCapacity(groups: RSGroup[]): number {
  return groups.reduce((acc, g) => acc + g.count * g.dataCodewords, 0)
}

function chooseVersion(byteLen: number): number {
  for (let v = 1; v <= 16; v++) {
    const cap = totalDataCapacity(VERSION_L_BLOCKS[v])
    const countBits = v <= 9 ? 8 : 16
    const overheadBytes = Math.ceil((4 + countBits) / 8)
    if (byteLen + overheadBytes <= cap) {
      return v
    }
  }
  throw new Error(`QR payload too large (${byteLen} bytes)`)
}

function buildCodewords(bytes: Uint8Array, version: number): Uint8Array {
  const groups = VERSION_L_BLOCKS[version]
  const totalData = totalDataCapacity(groups)
  const bitStream: number[] = []

  const pushBits = (val: number, len: number) => {
    for (let i = len - 1; i >= 0; i--) {
      bitStream.push((val >> i) & 1)
    }
  }

  // Byte mode indicator (0100) + character count.
  pushBits(0b0100, 4)
  pushBits(bytes.length, version <= 9 ? 8 : 16)
  for (const b of bytes) {
    pushBits(b, 8)
  }

  const maxBits = totalData * 8
  const terminatorLen = Math.min(4, maxBits - bitStream.length)
  pushBits(0, terminatorLen)

  while (bitStream.length % 8 !== 0) {
    bitStream.push(0)
  }

  const dataBytes = new Uint8Array(totalData)
  for (let i = 0; i < bitStream.length / 8; i++) {
    let val = 0
    for (let b = 0; b < 8; b++) {
      val = (val << 1) | bitStream[i * 8 + b]
    }
    dataBytes[i] = val
  }

  const pads = [0xec, 0x11]
  for (let i = bitStream.length / 8, p = 0; i < totalData; i++, p++) {
    dataBytes[i] = pads[p % 2]
  }

  // Split into RS blocks and interleave data + ECC codewords.
  const dataBlocks: Uint8Array[] = []
  const ecBlocks: Uint8Array[] = []
  let offset = 0
  for (const g of groups) {
    for (let b = 0; b < g.count; b++) {
      const slice = dataBytes.slice(offset, offset + g.dataCodewords)
      offset += g.dataCodewords
      dataBlocks.push(slice)
      ecBlocks.push(rsEncode(slice, g.ecCodewords))
    }
  }

  const maxDataLen = Math.max(...dataBlocks.map(b => b.length))
  const maxEcLen = Math.max(...ecBlocks.map(b => b.length))
  const out: number[] = []

  for (let i = 0; i < maxDataLen; i++) {
    for (const blk of dataBlocks) {
      if (i < blk.length) out.push(blk[i])
    }
  }
  for (let i = 0; i < maxEcLen; i++) {
    for (const blk of ecBlocks) {
      if (i < blk.length) out.push(blk[i])
    }
  }
  return new Uint8Array(out)
}

function createMatrix(size: number): { grid: boolean[][]; fixed: boolean[][] } {
  const grid = Array.from({ length: size }, () => Array<boolean>(size).fill(false))
  const fixed = Array.from({ length: size }, () => Array<boolean>(size).fill(false))
  return { grid, fixed }
}

function placeFinder(grid: boolean[][], fixed: boolean[][], top: number, left: number) {
  const size = grid.length
  for (let r = -1; r <= 7; r++) {
    for (let c = -1; c <= 7; c++) {
      const rr = top + r
      const cc = left + c
      if (rr < 0 || rr >= size || cc < 0 || cc >= size) continue
      const inBox = r >= 0 && r <= 6 && c >= 0 && c <= 6
      const dark =
        inBox &&
        (r === 0 || r === 6 || c === 0 || c === 6 || (r >= 2 && r <= 4 && c >= 2 && c <= 4))
      grid[rr][cc] = dark
      fixed[rr][cc] = true
    }
  }
}

function placeAlignment(grid: boolean[][], fixed: boolean[][], row: number, col: number) {
  for (let r = -2; r <= 2; r++) {
    for (let c = -2; c <= 2; c++) {
      if (fixed[row + r][col + c]) return
    }
  }
  for (let r = -2; r <= 2; r++) {
    for (let c = -2; c <= 2; c++) {
      const dark = Math.abs(r) === 2 || Math.abs(c) === 2 || (r === 0 && c === 0)
      grid[row + r][col + c] = dark
      fixed[row + r][col + c] = true
    }
  }
}

function reserveFormatAndVersion(grid: boolean[][], fixed: boolean[][], version: number) {
  const size = grid.length
  // Format information areas
  for (let i = 0; i < 9; i++) {
    if (i !== 6) {
      fixed[8][i] = true
      fixed[i][8] = true
    }
  }
  for (let i = size - 8; i < size; i++) {
    fixed[8][i] = true
    fixed[i][8] = true
  }
  grid[size - 8][8] = true
  fixed[size - 8][8] = true

  // Version information (version >= 7)
  if (version >= 7) {
    let rem = version << 12
    for (let i = 17; i >= 12; i--) {
      if ((rem >> i) & 1) rem ^= 0x1f25 << (i - 12)
    }
    const verBits = (version << 12) | rem
    for (let i = 0; i < 18; i++) {
      const bit = Boolean((verBits >> i) & 1)
      const a = Math.floor(i / 3)
      const b = size - 11 + (i % 3)
      grid[a][b] = bit
      fixed[a][b] = true
      grid[b][a] = bit
      fixed[b][a] = true
    }
  }
}

function writeFormatInfo(grid: boolean[][], mask: number) {
  const size = grid.length
  // ECC Level L = 01
  const data = (0b01 << 3) | mask
  let rem = data << 10
  for (let i = 14; i >= 10; i--) {
    if ((rem >> i) & 1) rem ^= 0x537 << (i - 10)
  }
  const bits = ((data << 10) | rem) ^ 0x5412

  for (let i = 0; i < 15; i++) {
    const dark = Boolean((bits >> i) & 1)
    // Vertical strip
    if (i < 6) grid[i][8] = dark
    else if (i < 8) grid[i + 1][8] = dark
    else grid[size - 15 + i][8] = dark

    // Horizontal strip
    if (i < 8) grid[8][size - 1 - i] = dark
    else if (i < 9) grid[8][7] = dark
    else grid[8][14 - i] = dark
  }
}

function maskBit(mask: number, r: number, c: number): boolean {
  switch (mask) {
    case 0:
      return (r + c) % 2 === 0
    case 1:
      return r % 2 === 0
    case 2:
      return c % 3 === 0
    case 3:
      return (r + c) % 3 === 0
    case 4:
      return (Math.floor(r / 2) + Math.floor(c / 3)) % 2 === 0
    case 5:
      return ((r * c) % 2) + ((r * c) % 3) === 0
    case 6:
      return (((r * c) % 2) + ((r * c) % 3)) % 2 === 0
    default:
      return (((r + c) % 2) + ((r * c) % 3)) % 2 === 0
  }
}

function placeData(grid: boolean[][], fixed: boolean[][], codewords: Uint8Array) {
  const size = grid.length
  let bitIdx = 0
  const totalBits = codewords.length * 8

  for (let right = size - 1; right >= 1; right -= 2) {
    if (right === 6) right = 5
    for (let vert = 0; vert < size; vert++) {
      const upward = ((right + 1) & 2) === 0
      const r = upward ? size - 1 - vert : vert
      for (let j = 0; j < 2; j++) {
        const c = right - j
        if (fixed[r][c]) continue
        let dark = false
        if (bitIdx < totalBits) {
          const byte = codewords[bitIdx >> 3]
          dark = Boolean((byte >> (7 - (bitIdx & 7))) & 1)
          bitIdx++
        }
        grid[r][c] = dark
      }
    }
  }
}

function penaltyScore(grid: boolean[][]): number {
  const size = grid.length
  let score = 0

  // Rule 1: 5+ consecutive same-color modules in row/col
  for (let r = 0; r < size; r++) {
    let runRow = 1
    let runCol = 1
    for (let c = 1; c < size; c++) {
      if (grid[r][c] === grid[r][c - 1]) {
        runRow++
        if (runRow === 5) score += 3
        else if (runRow > 5) score += 1
      } else {
        runRow = 1
      }
      if (grid[c][r] === grid[c - 1][r]) {
        runCol++
        if (runCol === 5) score += 3
        else if (runCol > 5) score += 1
      } else {
        runCol = 1
      }
    }
  }

  // Rule 2: 2x2 blocks
  let darkCount = 0
  for (let r = 0; r < size; r++) {
    for (let c = 0; c < size; c++) {
      if (grid[r][c]) darkCount++
      if (r < size - 1 && c < size - 1) {
        const v = grid[r][c]
        if (grid[r][c + 1] === v && grid[r + 1][c] === v && grid[r + 1][c + 1] === v) {
          score += 3
        }
      }
    }
  }

  // Rule 4: dark ratio balance
  const pct = (darkCount * 100) / (size * size)
  const k = Math.floor(Math.abs(pct - 50) / 5)
  score += k * 10
  return score
}

export function encodeQRCode(text: string): QRCodeSVG {
  const bytes = new TextEncoder().encode(text)
  const version = chooseVersion(bytes.length)
  const size = 17 + version * 4
  const codewords = buildCodewords(bytes, version)

  const { grid: baseGrid, fixed } = createMatrix(size)
  placeFinder(baseGrid, fixed, 0, 0)
  placeFinder(baseGrid, fixed, 0, size - 7)
  placeFinder(baseGrid, fixed, size - 7, 0)

  for (let i = 8; i < size - 8; i++) {
    const dark = i % 2 === 0
    if (!fixed[6][i]) {
      baseGrid[6][i] = dark
      fixed[6][i] = true
    }
    if (!fixed[i][6]) {
      baseGrid[i][6] = dark
      fixed[i][6] = true
    }
  }

  const centers = ALIGNMENT_CENTERS[version]
  for (const r of centers) {
    for (const c of centers) {
      placeAlignment(baseGrid, fixed, r, c)
    }
  }

  reserveFormatAndVersion(baseGrid, fixed, version)
  placeData(baseGrid, fixed, codewords)

  let bestGrid = baseGrid
  let bestScore = Infinity
  for (let mask = 0; mask < 8; mask++) {
    const candidate = baseGrid.map((row, r) =>
      row.map((val, c) => (fixed[r][c] ? val : val !== maskBit(mask, r, c))),
    )
    writeFormatInfo(candidate, mask)
    const s = penaltyScore(candidate)
    if (s < bestScore) {
      bestScore = s
      bestGrid = candidate
    }
  }

  const quiet = 4
  const total = size + quiet * 2
  const cmds: string[] = []
  for (let r = 0; r < size; r++) {
    for (let c = 0; c < size; c++) {
      if (bestGrid[r][c]) {
        cmds.push(`M${c + quiet},${r + quiet}h1v1h-1z`)
      }
    }
  }

  return {
    size,
    viewBox: `0 0 ${total} ${total}`,
    path: cmds.join(''),
    modules: bestGrid,
  }
}
