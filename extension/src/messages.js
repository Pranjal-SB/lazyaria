// What to tell the user about a host reply.
import { whyText } from "./rows.js";

const BUTTONS = {
  started: { title: "Download in the browser instead", action: "undo" },
  asked: { title: "Start", action: "start" },
  duplicate: { title: "Download again", action: "again" },
};
const TITLES = {
  started: "Sent to lazyaria",
  asked: "Waiting for you in lazyaria",
  refreshed: "Link refreshed",
  duplicate: "Already in lazyaria",
};

// ctx.buttonsSupported is false on Firefox: the button becomes a line of text and the click does it.
export function feedback(reply, ctx) {
  const outcome = reply && reply.ok ? reply.outcome : undefined;
  if (!(outcome in TITLES)) {
    const why = reply && reply.error && reply.error.text
      ? reply.error.text
      : "lazyaria sent an answer this extension does not understand. Update lazyaria and restart the browser.";
    return {
      kind: "error",
      title: "lazyaria could not take this download",
      text: `${why} The browser downloads it instead.`,
      buttons: [],
      actions: [],
      fallback: true,
    };
  }
  const name = (reply.item && reply.item.name) || "";
  const b = BUTTONS[outcome];
  let text = name;
  let buttons = [];
  if (b && ctx.buttonsSupported) buttons = [b];
  else if (b) text = `${name}\nClick to ${b.title[0].toLowerCase()}${b.title.slice(1)}.`;
  // actions: what a click does, first one on the notification body; set even with no buttons.
  return { kind: outcome, title: TITLES[outcome], text, buttons, actions: b ? [b.action] : [], fallback: false };
}

// A page the host refused: the daemon's message is the whole story (the
// video-module error shows verbatim). An answer it took stays silent.
export function pageFeedback(reply) {
  if (reply && reply.ok) return null;
  return {
    kind: "page",
    title: "lazyaria could not take this page",
    text: reply && reply.error && reply.error.text
      ? reply.error.text
      : "lazyaria sent an answer this extension does not understand. Update lazyaria and restart the browser.",
    buttons: [],
    actions: [],
  };
}

// What the context menu says when the daemon took the page.
export const pageSent = {
  kind: "page-sent",
  title: "Sent to lazyaria",
  text: "The video appears in laria shortly.",
  buttons: [],
  actions: [],
};

// A download the browser kept: nothing to click, just the file and the reason.
export function leftFeedback(name, why) {
  const reason = whyText(why);
  return {
    kind: "left",
    title: "Left in the browser",
    text: name ? `${name}\n${reason}` : reason,
    buttons: [],
    actions: [],
    fallback: false,
  };
}
