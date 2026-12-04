// FakeEventSource is a stand-in for the browser EventSource in tests. Every
// instance is kept in FakeEventSource.all; tests drive it with open, emit and fail.
export class FakeEventSource {
  static readonly CONNECTING = 0
  static readonly OPEN = 1
  static readonly CLOSED = 2
  static all: FakeEventSource[] = []

  readyState = FakeEventSource.CONNECTING
  onopen: ((e: Event) => void) | null = null
  onerror: ((e: Event) => void) | null = null
  closed = false
  private listeners: Record<string, ((e: MessageEvent) => void)[]> = {}

  constructor(public url: string) {
    FakeEventSource.all.push(this)
  }

  addEventListener(type: string, fn: (e: MessageEvent) => void) {
    ;(this.listeners[type] ??= []).push(fn)
  }

  close() {
    this.closed = true
    this.readyState = FakeEventSource.CLOSED
  }

  open() {
    this.readyState = FakeEventSource.OPEN
    this.onopen?.(new Event('open'))
  }

  emit(type: string, data: unknown) {
    const e = new MessageEvent(type, { data: JSON.stringify(data) })
    for (const fn of this.listeners[type] ?? []) fn(e)
  }

  // fail simulates a dropped connection; closed: true is a final failure (e.g. 404).
  fail(closed = false) {
    this.readyState = closed ? FakeEventSource.CLOSED : FakeEventSource.CONNECTING
    this.onerror?.(new Event('error'))
  }

  static last(): FakeEventSource {
    const es = FakeEventSource.all[FakeEventSource.all.length - 1]
    if (!es) throw new Error('no EventSource was opened')
    return es
  }
}
