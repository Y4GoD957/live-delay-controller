"use strict";

// Plain-language names and advice for the log messages a user can act on.
// Anything not listed keeps its technical message.
const EVENTS = [
  { match: /^output disconnected/, key: "event.outputLost", category: "destinations" },
  { match: /^output connected/, key: "event.outputConnected", category: "destinations" },
  { match: /^output (failed|gave up)/, key: "event.outputFailed", category: "destinations" },
  { match: /^publisher connected/, key: "event.publisher", category: "obs" },
  { match: /^(publisher disconnected|ingest connection closed)/, key: "event.publisherGone", category: "obs" },
  { match: /^OBS WebSocket disconnected/, key: "event.websocketLost", category: "obs" },
  { match: /^OBS WebSocket connected/, key: "event.websocket", category: "obs" },
  { match: /^transition screen/, key: "event.transition", category: "delay" },
  { match: /^starting$/, key: "event.starting", category: "application" },
  { match: /^stopped$/, key: "event.stopped", category: "application" },
];

// ADVICE is matched against the whole record, errors included.
const ADVICE = [
  { match: /actively refused|connection refused|no such host|i\/o timeout|network is unreachable|connectex/i, key: "advice.unreachable" },
  { match: /\bauth|forbidden|unauthorized|publish.*(rejected|denied)|bad ?name/i, key: "advice.rejected" },
  { match: /certificate|x509|tls:/i, key: "advice.certificate" },
  { match: /\bEOF\b|reset by peer|broken pipe|forcibly closed|aborted/i, key: "advice.interrupted" },
  { match: /buffer memory/i, key: "advice.buffer" },
  { match: /transition screen/i, key: "advice.transition" },
  { match: /OBS WebSocket/i, key: "advice.websocket" },
  { match: /address already in use|only one usage/i, key: "advice.port" },
];

const eventOf = (entry) => EVENTS.find((e) => e.match.test(entry.message));
const categoryOf = (entry) => (eventOf(entry) || {}).category || "application";

// destinationOf extracts the platform name from a record's details.
const destinationOf = (entry) => (/destination=(.*?)(?= \w+=|$)/.exec(entry.details || "") || [])[1] || "";

function eventTitle(entry) {
  const known = eventOf(entry);
  return known ? fill(known.key, { name: destinationOf(entry) }) : entry.message;
}

function adviceFor(value) {
  const found = ADVICE.find((a) => a.match.test(value || ""));
  return found ? t(found.key) : "";
}
