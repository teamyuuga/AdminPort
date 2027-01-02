const form = document.querySelector("#signin");
const list = document.querySelector("#sessions");
const base = "/api/v1/admin/sessions";

function request(path, method, body) {
  return fetch(path, {
    method,
    body,
    credentials: "same-origin",
    mode: "same-origin",
    referrerPolicy: "same-origin",
    redirect: "error",
    cache: "no-store",
    headers: { "Content-Type": "application/json", "X-AdminPort-Request": "1" },
  });
}

if (form) {
  const message = form.querySelector("[role=alert]");
  const submit = form.querySelector("button");
  form.addEventListener("submit", async event => {
    event.preventDefault();
    if (submit.disabled) return;
    submit.disabled = true;
    message.textContent = "";
    const payload = JSON.stringify(Object.fromEntries(new FormData(form)));
    form.elements.password.value = "";
    form.elements.code.value = "";
    try {
      const response = await request("/api/v1/auth/login", "POST", payload);
      if (response.status === 204) {
        location.replace("/dashboard");
        return;
      }
      if (response.status === 429) message.textContent = "Please wait before trying again.";
      else if (response.status === 401) {
        const error = (await response.json()).error;
        if (error === "factor_required") {
          document.querySelector("#challenge").hidden = false;
          form.elements.code.required = true;
          message.textContent = "Enter your password again with an authenticator or recovery code.";
          form.elements.password.focus();
        } else message.textContent = "Check your sign-in details and try again.";
      }
      else throw new Error();
    } catch {
      message.textContent = "Sign-in is unavailable. Try again later.";
    } finally {
      submit.disabled = false;
    }
  });
  submit.disabled = false;
}

if (list) {
  const all = document.querySelector("#signout-all");
  const status = document.querySelector(".devices > section > [role=status]");
  window.addEventListener("pageshow", event => {
    if (event.persisted) location.reload();
  });
  async function revoke(path, current, button) {
    button.disabled = true;
    try {
      const response = await request(path, "DELETE");
      if (response.status === 401 || (response.ok && current)) {
        location.replace("/login");
        return;
      }
      if (!response.ok) throw new Error();
      await render();
      status.textContent = "Device signed out.";
    } catch {
      status.textContent = "Could not confirm sign-out. Refresh and try again.";
      button.disabled = false;
    }
  }
  async function render() {
    const response = await request(base, "GET");
    if (response.status === 401) {
      location.replace("/login");
      return;
    }
    if (!response.ok) throw new Error();
    const devices = await response.json();
    list.replaceChildren();
    for (const session of devices) {
      const row = document.createElement("li");
      const label = document.createElement("span");
      const button = document.createElement("button");
      label.textContent = (session.current ? "This device" : "Signed in") +
        " · " + new Date(session.created_at).toLocaleString();
      button.textContent = "Sign out";
      button.setAttribute("aria-label", "Sign out · " + label.textContent);
      button.onclick = () => revoke(base + "/" + session.id, session.current, button);
      row.append(label, button);
      list.append(row);
    }
    status.textContent = "";
    all.disabled = false;
  }
  all.onclick = () => revoke(base, true, all);
  render().catch(() => { status.textContent = "Could not load devices. Refresh to try again."; });
  setupFactor().catch(() => { status.textContent = "Verification settings unavailable."; });
}

async function setupFactor() {
  const path = "/api/v1/admin/mfa";
  const response = await request(path, "GET");
  if (!response.ok) throw new Error();
  const { available, enabled } = await response.json();
  if (!available && !enabled) return;
  const message = document.querySelector("#factor-message");
  const start = document.querySelector("#enroll");
  const confirm = document.querySelector("#confirm");
  const key = document.querySelector("#setup-key");
  const qr = document.querySelector("#setup-qr");
  let ticket;
  document.querySelector("#factor").hidden = false;
  if (enabled || !available) {
    message.textContent = enabled ? "Authenticator enabled." : "The operator must configure an encryption key before setup.";
    return;
  }
  start.hidden = false;
  for (const step of [start, confirm]) {
    step.onsubmit = async event => {
      event.preventDefault();
      const button = step.querySelector("button");
      const input = step.querySelector("input");
      if (button.disabled) return;
      button.disabled = true;
      const beginning = step === start;
      const payload = beginning ? { password: input.value } : { code: input.value, ticket };
      input.value = "";
      try {
        const res = await request(path + (beginning ? "/begin" : "/confirm"), "POST", JSON.stringify(payload));
        if (!res.ok) throw new Error();
        const data = await res.json();
        if (beginning) {
          ticket = data.ticket;
          key.textContent = data.secret;
          qr.src = "data:image/png;base64," + data.qr_png;
          start.hidden = true;
          confirm.hidden = false;
          message.textContent = "Finish setup within five minutes.";
          confirm.querySelector("input").focus();
        } else {
          key.textContent = "";
          qr.removeAttribute("src");
          ticket = null;
          const codes = document.querySelector("#codes");
          codes.querySelector("pre").textContent = data.join("\n");
          document.querySelector(".devices > section").replaceChildren(codes);
          codes.hidden = false;
          codes.querySelector("a").focus({ preventScroll: true });
          window.scrollTo(0, 0);
        }
      } catch {
        message.textContent = "Could not confirm setup. Check your entry or reload to restart.";
      } finally {
        button.disabled = false;
      }
    };
  }
}
