// Client of the Live Delay Controller local API: pairing, commands and the state
// long poll. It only ever talks to this computer.

export const DEFAULT_ADDRESS = "127.0.0.1:8750";
export const SCOPES = ["read", "delay", "protect", "window", "sensitive"];
// the version of the integration state this plugin understands
export const STATE_VERSION = 1;

// loopback refuses any address that is not this computer, so the credential can
// never be sent elsewhere by a mistyped or imported setting.
export function loopback(address) {
  const match = /^(127\.0\.0\.1|localhost|\[::1\]):(\d{1,5})$/.exec((address || "").trim());
  return match && Number(match[2]) < 65536 ? match[0] : DEFAULT_ADDRESS;
}

export class ApiError extends Error {
  constructor(status, message) {
    super(message);
    this.status = status;
  }
}

const sleep = (ms, signal) => new Promise((resolve) => {
  const timer = setTimeout(resolve, ms);
  signal?.addEventListener("abort", () => (clearTimeout(timer), resolve()), { once: true });
});

export class Client {
  address = DEFAULT_ADDRESS;
  token = "";
  // link is "online", "offline", "unpaired", "oldApp" or "oldPlugin"; state is
  // null unless online
  link = "unpaired";
  state = null;
  #listeners = new Set();
  #follower = null;
  #pairing = null;

  onChange(listener) {
    this.#listeners.add(listener);
  }

  #publish(link, state) {
    this.link = link;
    this.state = state;
    for (const listener of this.#listeners) listener();
  }

  // configure takes the stored connection and follows the engine with it.
  configure({ address, token } = {}) {
    this.address = loopback(address);
    this.token = typeof token === "string" ? token : "";
    this.#follower?.abort();
    this.#follower = new AbortController();
    this.#follow(this.#follower.signal);
  }

  async request(method, path, { body, headers, signal } = {}) {
    const response = await fetch(`http://${this.address}/api/${path}`, {
      method,
      headers: { ...(this.token && { Authorization: `Bearer ${this.token}` }), ...headers },
      body: body === undefined ? undefined : JSON.stringify(body),
      signal: signal ?? AbortSignal.timeout(8000),
    });
    const data = response.status === 204 ? null : await response.json().catch(() => null);
    if (!response.ok) throw new ApiError(response.status, data?.error || response.statusText);
    return { status: response.status, data };
  }

  command(id, args = {}) {
    return this.request("POST", `commands/${id}`, { body: args });
  }

  async #follow(signal) {
    if (!this.token) return this.#publish("unpaired", null);
    let revision = "";
    let backoff = 500;
    while (!signal.aborted) {
      try {
        const { data } = await this.request("GET", `integration/state?since=${revision}`, {
          signal: AbortSignal.any([signal, AbortSignal.timeout(20000)]),
        });
        backoff = 500;
        if (data.state.version !== STATE_VERSION) {
          const link = data.state.version > STATE_VERSION ? "oldPlugin" : "oldApp";
          if (this.link !== link) this.#publish(link, null);
          await sleep(5000, signal);
          continue;
        }
        if (data.revision !== revision || this.link !== "online") {
          revision = data.revision;
          this.#publish("online", data.state);
        }
      } catch (error) {
        if (signal.aborted) return;
        // a revoked credential is not retried; the engine being closed is
        if (error.status === 401) return this.#publish("unpaired", null);
        revision = "";
        // an application from before this route exists answers "not found"
        const link = error.status === 404 ? "oldApp" : "offline";
        if (this.link !== link) this.#publish(link, null);
        await sleep(backoff, signal);
        backoff = Math.min(backoff * 2, 5000);
      }
    }
  }

  // pair asks the engine for a credential. show receives the code the user
  // compares in the application window; the result is the new token.
  async pair(name, show) {
    this.#pairing?.abort();
    const controller = (this.#pairing = new AbortController());
    const anonymous = new Client();
    anonymous.address = this.address;
    const asked = await anonymous.request("POST", "pair", {
      body: { name, type: "streamdeck", scopes: SCOPES },
      headers: { "X-LDC-Pairing": "1" },
    });
    show(asked.data.code);
    const headers = { "X-LDC-Pairing-Secret": asked.data.secret };
    const deadline = Date.parse(asked.data.expires) + 1000;
    while (!controller.signal.aborted && Date.now() < deadline) {
      await sleep(1000, controller.signal);
      const answer = await anonymous.request("GET", `pair/${asked.data.id}`, { headers });
      if (answer.status === 200) return answer.data.token;
    }
    throw new ApiError(408, "pairing expired");
  }
}
