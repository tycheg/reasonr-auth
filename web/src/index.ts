// The ReasonR authentication module's web part (plan 0035): the sign-in
// portal. The runtime renders it in place of a sign-in form when the
// engine offers the portal (GET /app/_login: portal).
export { Portal, type PortalChoice, type PortalProps } from "./Portal";
export type { PortalActor, PortalApp, PortalMode, PortalPage, Person, PeoplePage } from "./api";
