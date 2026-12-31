const form = document.querySelector("#signin");
const list = document.querySelector("#sessions");
const base = "/api/v1/admin/sessions";

function request(path, method, body) {
  return fetch(path, {
    method,
    body,
    credentials: "same-origin",
    mode: "same-origin",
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
    try {
      const response = await request("/api/v1/auth/login", "POST", payload);
      if (response.status === 204) {
        location.replace("/dashboard");
        return;
      }
      if (response.status === 429) message.textContent = "Please wait before trying again.";
      else if (response.status === 401) message.textContent = "The email or password is incorrect.";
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
  const status = document.querySelector("[role=status]");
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
}
