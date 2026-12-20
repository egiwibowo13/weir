/** The data plane listens on its own port, next to the dashboard. */
export const gatewayPort = 8080

/** The base URL an app uses to reach the gateway from this browser's host. */
export const gatewayUrl = () => `${window.location.protocol}//${window.location.hostname}:${gatewayPort}/v1`
