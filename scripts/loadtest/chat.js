// k6 script for scripts/loadtest.py. One chat completion per iteration at a fixed arrival rate.
// Env: URL (full endpoint), KEY (bearer token, optional), MODEL, RATE (req/s), DURATION, PROMPT.
import http from "k6/http";
import { check } from "k6";

const rate = parseInt(__ENV.RATE || "500", 10);

export const options = {
  scenarios: {
    steady: {
      executor: "constant-arrival-rate",
      rate: rate,
      timeUnit: "1s",
      duration: __ENV.DURATION || "30s",
      preAllocatedVUs: Math.max(50, Math.ceil(rate / 5)),
      maxVUs: Math.max(400, rate),
    },
  },
  summaryTrendStats: ["avg", "med", "p(90)", "p(95)", "p(99)", "max"],
};

const body = JSON.stringify({
  model: __ENV.MODEL || "chat_default",
  messages: [{ role: "user", content: __ENV.PROMPT || "Summarize the quarterly planning notes in two sentences." }],
});

const params = { headers: { "Content-Type": "application/json" } };
if (__ENV.KEY) {
  params.headers["Authorization"] = "Bearer " + __ENV.KEY;
}

export default function () {
  const res = http.post(__ENV.URL, body, params);
  check(res, { "status 200": (r) => r.status === 200 });
}
