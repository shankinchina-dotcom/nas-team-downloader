export function createTaskPoller(
  refresh: () => Promise<boolean>,
  activeDelay = 1000,
  retryDelay = 3000
) {
  let timer: ReturnType<typeof setTimeout> | undefined
  let running = false
  let stopped = true

  function clearTimer() {
    if (timer !== undefined) {
      clearTimeout(timer)
      timer = undefined
    }
  }

  function schedule(delay: number) {
    if (stopped || running || timer !== undefined) return
    timer = setTimeout(run, delay)
  }

  async function run() {
    timer = undefined
    if (stopped || running) return
    running = true
    try {
      const active = await refresh()
      running = false
      if (!stopped && active) schedule(activeDelay)
    } catch {
      running = false
      if (!stopped) schedule(retryDelay)
    }
  }

  return {
    update(active: boolean) {
      if (!active) {
        stopped = true
        clearTimer()
        return
      }
      stopped = false
      schedule(activeDelay)
    },
    stop() {
      stopped = true
      clearTimer()
    }
  }
}
