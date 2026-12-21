// One worker and audio clock per active player. Request more PCM only when
// less than two seconds are queued. Terminating the worker also cancels I/O.
export function createDSD(url, format, update, finish) {
  const context = new AudioContext()
  const volume = context.createGain()
  volume.connect(context.destination)
  let worker, timer, pending, done, cursor, end, paused

  function stop() {
    clearInterval(timer)
    worker?.terminate()
    worker = null
    context.close()
  }

  function tick() {
    if (!worker || paused) return
    const queued = Math.max(0, end - context.currentTime)
    update(cursor - queued)
    if (done && !queued) return finish(false)
    if (!done && !pending && queued < 2) {
      pending = true
      worker.postMessage(null)
    }
  }

  function start(position, level) {
    volume.gain.value = level
    end = context.currentTime
    cursor = position
    pending = true
    done = paused = false
    worker = new Worker(new URL('./dsd.worker.js', import.meta.url), { type: 'module' })
    worker.onerror = () => finish(true)
    worker.onmessage = ({ data }) => {
      if (data.error) return finish(true)
      pending = false
      done = data.done
      const count = data.pcm[0].length
      if (count) {
        const buffer = context.createBuffer(2, count, context.sampleRate)
        data.pcm.forEach((ch, i) => buffer.copyToChannel(ch, i))
        const source = context.createBufferSource()
        source.buffer = buffer
        source.connect(volume)
        end = Math.max(context.currentTime, end)
        source.start(end)
        end += buffer.duration
        cursor += buffer.duration
      }
      update(cursor - Math.max(0, end - context.currentTime), data.duration)
      tick()
    }
    worker.postMessage({ url, format, position, rate: context.sampleRate })
    timer = setInterval(tick, 100)
    return context.resume()
  }

  return {
    start, stop,
    setVolume(level) { volume.gain.setTargetAtTime(level, context.currentTime, 0.01) },
    pause(value) {
      paused = value
      return value ? context.suspend() : context.resume()
    },
  }
}
