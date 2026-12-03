// At most n requests at once: the stream reads whole entries with it, so a
// page of cut entries never queues ahead of the page's own reads.
export function limiter(n: number) {
  let active = 0
  const waiting: (() => void)[] = []
  return function run<T>(fn: () => Promise<T>): Promise<T> {
    return new Promise<T>((resolve, reject) => {
      const go = () => {
        active++
        fn()
          .then(resolve, reject)
          .finally(() => {
            active--
            waiting.shift()?.()
          })
      }
      if (active < n) go()
      else waiting.push(go)
    })
  }
}
