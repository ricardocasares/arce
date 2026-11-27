// The JavaScript side of the demo's ports. As in Elm, this is the only way
// app code and JavaScript talk: plain strings, in both directions.
document.addEventListener("DOMContentLoaded", () => {
  const { ports } = window.Arce;

  // Outgoing: cmd.port("toast", message)
  ports.subscribe("toast", (message) => {
    const el = Object.assign(document.createElement("div"), { className: "toast", textContent: message });
    document.body.append(el);
    setTimeout(() => el.remove(), 2500);
  });

  // Incoming: sub.port("visibility", ...)
  document.addEventListener("visibilitychange", () => ports.send("visibility", document.visibilityState));
});
