// Synthetic stereo DSD64 silence. Bigger than a block so playback has to
// issue multiple byte ranges. No external media or encoder is required.
export function dsdFile(format) {
  const samples = Buffer.alloc(4096 * 2 * 450, 0x69)
  if (format === 'dsf') {
    const header = Buffer.alloc(92)
    header.write('DSD ')
    header.writeUInt32LE(28, 4)
    header.writeUInt32LE(samples.length + 92, 12)
    header.write('fmt ', 28)
    header.writeUInt32LE(52, 32)
    header.writeUInt32LE(1, 40)
    header.writeUInt32LE(2, 48)
    header.writeUInt32LE(2, 52)
    header.writeUInt32LE(2822400, 56)
    header.writeUInt32LE(1, 60)
    header.writeUInt32LE(samples.length * 4, 64)
    header.writeUInt32LE(4096, 72)
    header.write('data', 80)
    header.writeUInt32LE(samples.length + 12, 84)
    return Buffer.concat([header, samples])
  }
  function chunk(id, ...parts) {
    const bytes = Buffer.concat(parts)
    const header = Buffer.alloc(12)
    header.write(id)
    header.writeUInt32BE(bytes.length, 8)
    return Buffer.concat([header, bytes, Buffer.alloc(bytes.length % 2)])
  }
  const rate = Buffer.alloc(4)
  rate.writeUInt32BE(2822400)
  return chunk('FRM8', Buffer.from('DSD '), chunk('FVER', Buffer.from([1, 5, 0, 0])),
    chunk('PROP', Buffer.from('SND '), chunk('FS  ', rate),
      chunk('CHNL', Buffer.from('\x00\x02SLFTSRGT')),
      chunk('CMPR', Buffer.from('DSD \x0enot compressed'))),
    chunk('DSD ', samples),
    chunk('DIIN', chunk('DITI', Buffer.from('\x00\x00\x00\x08demo-dff'))))
}
