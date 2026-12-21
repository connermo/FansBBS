// A block reader allows the demuxer to seek to tags or audio without keeping
// a copy of the whole album in either the worker or the main thread.
const blockSize = 512 * 1024
async function range(url, start, size) {
  const end = Math.min(start + blockSize, size) - 1
  const response = await fetch(url, {
    headers: { Range: `bytes=${start}-${end}` },
    signal: AbortSignal.timeout(30000),
  })
  const match = /^bytes (\d+)-(\d+)\/(\d+)$/.exec(response.headers.get('Content-Range'))
  if (response.status !== 206 || !match || +match[1] !== start || +match[2] > end ||
      !Number.isSafeInteger(+match[3]) || (size !== Infinity && +match[3] !== size)) {
    await response.body?.cancel()
    throw new Error('DSD requires byte ranges and an exposed Content-Range header')
  }
  const bytes = new Uint8Array(+match[2] - start + 1)
  const reader = response.body.getReader()
  let offset = 0
  while (offset < bytes.length) {
    const { value, done } = await reader.read()
    if (done) throw new Error('Short audio range')
    bytes.set(value, offset)
    offset += value.length
  }
  await reader.cancel()
  return { bytes, size: +match[3] }
}

async function open({ url, format, position, rate }) {
  const moduleURL = '/dsd/libav-6.11.9.0.2-dsd.mjs'
  const { default: LibAV } = await import(/* @vite-ignore */ moduleURL)
  const av = await LibAV.LibAV({ noworker: true })
  await av.av_log_set_level(av.AV_LOG_ERROR)
  const file = 'audio.' + format.toLowerCase()
  const first = await range(url, 0, Infinity)
  await av.mkblockreaderdev(file, first.size)
  av.onblockread = async (name, start) => {
    const block = start ? await range(url, start, first.size) : first
    await av.ff_block_reader_dev_send(name, start, block.bytes)
  }
  const [input, streams] = await av.ff_init_demuxer_file(file)
  const stream = streams.find((s) => s.codec_type === av.AVMEDIA_TYPE_AUDIO)
  const [, decoder, packet, frame] = await av.ff_init_decoder(stream.codec_id, stream.codecpar)
  if (position > 0) {
    const ts = Math.floor(position * stream.time_base_den / stream.time_base_num)
    if (await av.avformat_seek_file_approx(input, stream.index, ts >>> 0, Math.floor(ts / 2 ** 32), 0) < 0) {
      throw new Error('Cannot seek')
    }
  }
  const channels = await av.AVCodecContext_channels(decoder)
  const layout = await av.AVCodecContext_channel_layout(decoder)
  const [, src, sink] = await av.ff_init_filter_graph('anull', {
    sample_rate: await av.AVCodecContext_sample_rate(decoder),
    sample_fmt: await av.AVCodecContext_sample_fmt(decoder),
    channel_layout: layout || (channels === 1 ? 4 : 3),
  }, { sample_rate: rate, sample_fmt: av.AV_SAMPLE_FMT_FLTP, channel_layout: 3 })

  return async () => {
    const [status, packets] = await av.ff_read_frame_multi(input, packet, { limit: 256 * 1024 })
    const done = status === av.AVERROR_EOF
    if (!done && status !== -av.EAGAIN) throw new Error('Cannot read audio')
    const frames = await av.ff_decode_filter_multi(decoder, src, sink, packet, frame, packets[stream.index] || [], done)
    const samples = frames.reduce((n, f) => n + f.data[0].length, 0)
    const pcm = [new Float32Array(samples), new Float32Array(samples)]
    let offset = 0
    for (const { data } of frames) {
      pcm[0].set(data[0], offset)
      pcm[1].set(data[1], offset)
      offset += data[0].length
    }
    postMessage({ pcm, done, duration: stream.duration }, pcm.map((ch) => ch.buffer))
  }
}

let read
self.onmessage = async ({ data }) => {
  try {
    if (!read) read = await open(data)
    await read()
  } catch {
    postMessage({ error: true })
  }
}
